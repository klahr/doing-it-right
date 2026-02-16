//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Playtest: 100m dive on air at 10x speed — should trigger oxygen toxicity + narcosis.

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	addr := "ws://localhost:8080/ws"

	fmt.Println("=== Playtest: 100m Dive on Air (10x speed) ===")
	fmt.Println("Expected: PPO2 > 2.0, severe narcosis, CNS spike")

	ws, _, err := websocket.Dial(ctx, addr, &websocket.DialOptions{})
	if err != nil {
		die("dial", err)
	}
	ws.SetReadLimit(8 << 20)
	defer ws.Close(websocket.StatusNormalClosure, "done")

	// Create session with dive_100m scenario and 10x time scale
	send(ctx, ws, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "OxToxTester",
		ScenarioID:  "dive_100m",
		TimeScale:   25,
	})
	env := recv(ctx, ws)
	expect(env, protocol.TypeSessionCreated)
	var created protocol.SessionCreatedMsg
	json.Unmarshal(env.Payload, &created)
	playerID := created.PlayerID
	fmt.Printf("Session: %s | Player: %s\n", created.SessionCode, playerID[:8])

	recvUntil(ctx, ws, protocol.TypePhaseChanged)
	fmt.Println("Phase: PLANNING")

	// Submit plan: 100m on air (deliberately dangerous) with expedition gear
	plan := protocol.DivePlan{
		ScenarioID:  "dive_100m",
		MaxDepthM:   100,
		BottomTimeM: 5,
		GFLow:       30,
		GFHigh:      70,
		Gear:        protocol.FindGearPreset("expedition"),
		Cylinders: []protocol.CylinderState{{
			GasMix: protocol.GasMix{
				Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.6,
			},
			VolumeLiters: 11.1, StartPressure: 207, Pressure: 207, IsActive: true,
		}},
	}
	send(ctx, ws, protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: plan})
	recvUntil(ctx, ws, protocol.TypePlanUpdated)

	send(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recvUntil(ctx, ws, protocol.TypeReadyState)
	send(ctx, ws, protocol.TypeLockPlan, protocol.LockPlanMsg{})
	recvUntil(ctx, ws, protocol.TypePhaseChanged)
	fmt.Println("Phase: DIVING")
	fmt.Println()

	fmt.Printf("%-5s %-7s %-7s %-6s %-5s %-5s %-5s %-5s %-5s %-10s %-5s  %s\n",
		"Tick", "Time", "Depth", "Vel", "PPO2", "NDL", "CNS%", "Str%", "Narc", "Status", "Wing", "Phase")
	fmt.Println(strings.Repeat("-", 100))

	phase := "descending"
	targetDepth := 100.0
	bottomStartMin := 0.0
	currentWing := 0.0
	lastPrint := 0

	for {
		env = recv(ctx, ws)

		switch env.Type {
		case protocol.TypeDiveComplete:
			var dc protocol.DiveCompleteMsg
			json.Unmarshal(env.Payload, &dc)
			fmt.Printf("\n--- DIVE COMPLETE: %s ---\n", dc.Reason)
			continue

		case protocol.TypeMissionComplete:
			var mc protocol.MissionCompleteMsg
			json.Unmarshal(env.Payload, &mc)
			fmt.Printf("\n--- MISSION %s: completed=%v (target=%.0fm, reached=%.0fm) ---\n",
				mc.Result.MissionID, mc.Result.Completed, mc.Result.TargetDepthM, mc.Result.MaxDepthM)
			continue

		case protocol.TypeDebrief:
			var db protocol.DebriefMsg
			json.Unmarshal(env.Payload, &db)
			fmt.Println()
			fmt.Println("=== DEBRIEF ===")
			fmt.Printf("Outcome: %s | Grade: %s\n", db.Outcome, db.Grade)
			for _, d := range db.Divers {
				fmt.Printf("  %s: max=%.1fm avg=%.1fm time=%.1fmin gas=%.0fL\n",
					d.DisplayName, d.MaxDepthM, d.AvgDepthM, d.RunTimeMin, d.GasConsumedL)
				fmt.Printf("    PPO2=%.2f CNS=%.0f%% Stress=%.0f%% AscentViol=%d\n",
					d.MaxPPO2, d.PeakCNSPct, d.PeakStressPct, d.AscentViolations)
				fmt.Printf("    Grade: %s | Status: %s\n", d.Grade, d.FinalStatus)
			}
			continue

		case protocol.TypePhaseChanged:
			fmt.Println("\n--- Phase changed to DEBRIEF ---")
			fmt.Println("\n=== PLAYTEST COMPLETE ===")
			return

		case protocol.TypeTick:
			// Process below

		default:
			continue
		}

		var tick protocol.TickMsg
		json.Unmarshal(env.Payload, &tick)

		var state *protocol.DiverStateView
		for i := range tick.Divers {
			if tick.Divers[i].PlayerID == playerID {
				state = &tick.Divers[i]
				break
			}
		}
		if state == nil {
			continue
		}

		depth := state.DepthM
		vel := state.RateMMin
		velMS := vel / 60.0
		runTime := state.RunTimeMin

		newWing := 0.0

		switch phase {
		case "descending":
			if depth >= targetDepth-2.0 {
				phase = "bottom"
				bottomStartMin = runTime
				fmt.Printf("     >> Reached bottom at %.1fm after %.1f min\n", depth, runTime)
				newWing = holdDepthTarget(depth, targetDepth, velMS)
			} else {
				// Just keep sinking
				if velMS < 0.4 {
					newWing = -1
				} else {
					newWing = 0
				}
			}

		case "bottom":
			// Stay 2 minutes at bottom then ascend (if still alive)
			bottomTime := runTime - bottomStartMin
			if bottomTime > 2.0 || state.Status == "CRITICAL" {
				phase = "ascending"
				fmt.Printf("     >> Leaving bottom at %.1fm after %.1f min bottom (status=%s, CNS=%.0f%%)\n",
					depth, bottomTime, state.Status, state.CNSPct)
				newWing = 1
			} else {
				newWing = holdDepthTarget(depth, targetDepth, velMS)
			}

		case "ascending":
			if depth <= 0.5 {
				phase = "done"
				newWing = 0
			} else if velMS > -0.10 {
				newWing = 1
			} else if velMS < -0.20 {
				newWing = -1
			} else {
				newWing = 0
			}

		case "done":
			newWing = 0
		}

		// Print every 50 ticks
		if tick.Tick-lastPrint >= 50 {
			wingStr := "hold"
			if newWing > 0 {
				wingStr = "INF"
			} else if newWing < 0 {
				wingStr = "DEF"
			}

			ndlStr := fmt.Sprintf("%.0f", state.NDLMin)
			if state.NDLMin >= 999 {
				ndlStr = "---"
			}

			narcStr := "none"
			switch state.Narcosis {
			case protocol.NarcosisMild:
				narcStr = "MILD"
			case protocol.NarcosisModerate:
				narcStr = "MOD"
			case protocol.NarcosisSevere:
				narcStr = "SEV"
			}

			fmt.Printf("%-5d %-7.1f %-7.1f %-6.1f %-5.2f %-5s %-5.0f %-5.0f %-5s %-10s %-5s  %s\n",
				tick.Tick, runTime, depth, vel, state.PPO2, ndlStr,
				state.CNSPct, state.StressPct, narcStr, state.Status, wingStr, phase)
			lastPrint = tick.Tick
		}

		if newWing != currentWing {
			send(ctx, ws, protocol.TypeSetRate, protocol.SetRateMsg{Rate: newWing})
			currentWing = newWing
		}
	}
}

func holdDepthTarget(currentDepth, targetDepth, velMS float64) float64 {
	depthError := currentDepth - targetDepth
	if depthError < -0.5 && velMS < 0.05 {
		return -1
	}
	if depthError > 0.5 && velMS > -0.05 {
		return 1
	}
	if velMS > 0.03 {
		return 1
	}
	if velMS < -0.03 {
		return -1
	}
	return 0
}

var _ = math.Abs

func send(ctx context.Context, ws *websocket.Conn, msgType string, payload any) {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		die("make envelope", err)
	}
	if err := wsjson.Write(ctx, ws, env); err != nil {
		die("write "+msgType, err)
	}
}

func recv(ctx context.Context, ws *websocket.Conn) protocol.Envelope {
	var env protocol.Envelope
	if err := wsjson.Read(ctx, ws, &env); err != nil {
		die("read", err)
	}
	return env
}

func recvUntil(ctx context.Context, ws *websocket.Conn, targetType string) protocol.Envelope {
	for {
		env := recv(ctx, ws)
		if env.Type == targetType {
			return env
		}
		if env.Type == protocol.TypeError {
			var errMsg protocol.ErrorMsg
			json.Unmarshal(env.Payload, &errMsg)
			die("server error while waiting for "+targetType, fmt.Errorf("%s: %s", errMsg.Code, errMsg.Message))
		}
	}
}

func expect(env protocol.Envelope, expected string) {
	if env.Type != expected {
		die(fmt.Sprintf("expected %s", expected), fmt.Errorf("got %s: %s", env.Type, string(env.Payload)))
	}
}

func die(ctx string, err error) {
	fmt.Fprintf(os.Stderr, "FAIL [%s]: %v\n", ctx, err)
	os.Exit(1)
}
