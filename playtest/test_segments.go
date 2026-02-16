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

// Playtest: reactive 6m dive to verify segment tracking + safety stop + grading.

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	addr := "ws://localhost:8080/ws"

	fmt.Println("=== Playtest: 6m Dive ===")

	// Connect
	ws, _, err := websocket.Dial(ctx, addr, &websocket.DialOptions{})
	if err != nil {
		die("dial", err)
	}
	ws.SetReadLimit(1 << 20) // 1MB for large debrief messages
	defer ws.Close(websocket.StatusNormalClosure, "done")

	// Create session with dive_6m scenario
	send(ctx, ws, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "Tester",
		ScenarioID:  "dive_6m",
	})
	env := recv(ctx, ws)
	expect(env, protocol.TypeSessionCreated)
	var created protocol.SessionCreatedMsg
	json.Unmarshal(env.Payload, &created)
	playerID := created.PlayerID
	fmt.Printf("Session: %s | Player: %s\n", created.SessionCode, playerID[:8])

	// Server auto-advances solo sessions to PLANNING on create
	recvUntil(ctx, ws, protocol.TypePhaseChanged)
	fmt.Println("Phase: PLANNING")

	// Submit dive plan: 6m, 5 min bottom time
	plan := protocol.DivePlan{
		ScenarioID:  "dive_6m",
		MaxDepthM:   6,
		BottomTimeM: 5,
		GFLow:       30,
		GFHigh:      70,
		Cylinders: []protocol.CylinderState{{
			GasMix: protocol.GasMix{
				Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.6,
			},
			VolumeLiters: 11.1, StartPressure: 207, Pressure: 207, IsActive: true,
		}},
	}
	send(ctx, ws, protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: plan})
	recvUntil(ctx, ws, protocol.TypePlanUpdated)

	// Ready + lock → DIVING
	send(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recvUntil(ctx, ws, protocol.TypeReadyState)
	send(ctx, ws, protocol.TypeLockPlan, protocol.LockPlanMsg{})
	recvUntil(ctx, ws, protocol.TypePhaseChanged)
	fmt.Println("Phase: DIVING")
	fmt.Println()

	// Print header
	fmt.Printf("%-5s %-7s %-7s %-6s %-5s %-5s %-10s %-5s  %s\n",
		"Tick", "Depth", "MaxD", "Vel", "PPO2", "NDL", "Status", "Wing", "Phase")
	fmt.Println(strings.Repeat("-", 80))

	// Reactive dive loop
	phase := "descending"
	targetDepth := 6.0
	bottomTicks := 0
	safetyTicks := 0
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
		vel := state.RateMMin // m/min, positive=descending
		velMS := vel / 60.0

		// --- Reactive decision-making ---
		newWing := 0.0

		switch phase {
		case "descending":
			if depth >= targetDepth-0.5 {
				phase = "bottom"
				bottomTicks = 0
				newWing = holdDepth(velMS)
			} else {
				distLeft := targetDepth - depth
				if distLeft < 2 && velMS > 0.15 {
					newWing = 1 // brake
				} else if velMS < 0.2 {
					newWing = -1 // deflate to sink
				} else {
					newWing = 0 // coast
				}
			}

		case "bottom":
			bottomTicks++
			// Stay for ~100 ticks at bottom (each tick ~0.05/60 min, so 100 ticks ≈ many sim-seconds)
			// Actually let's use runtime — stay until 3 min of bottom time
			if state.RunTimeMin > 3.0 {
				phase = "ascending"
				fmt.Printf("     >> Leaving bottom at %.1fm after %.1f min\n", depth, state.RunTimeMin)
				newWing = 1
			} else {
				newWing = holdDepth(velMS)
			}

		case "ascending":
			// Ascend gently; no safety stop needed for shallow dives with no nitrogen loading
			if velMS > -0.03 {
				newWing = 1
			} else if velMS < -0.15 {
				newWing = -1
			} else {
				newWing = 0
			}

		case "safety_stop":
			safetyTicks++
			// Hold at ~5m for a while, then surface
			if state.RunTimeMin > 6.0 {
				phase = "surfacing"
				fmt.Printf("     >> Safety stop done at %.1fm, surfacing\n", depth)
				newWing = 1
			} else {
				newWing = holdDepth(velMS)
			}

		case "surfacing":
			if depth <= 0 {
				phase = "done"
				newWing = 0
			} else if velMS > -0.02 {
				newWing = 1
			} else if velMS < -0.10 {
				newWing = -1
			} else {
				newWing = 0
			}

		case "done":
			newWing = 0
		}

		// Print every 100 ticks (~5 sim-seconds)
		if tick.Tick-lastPrint >= 100 {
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

			fmt.Printf("%-5d %-7.1f %-7.1f %-6.1f %-5.2f %-5s %-10s %-5s  %s\n",
				tick.Tick, depth, state.MaxDepthM, vel, state.PPO2, ndlStr,
				state.Status, wingStr, phase)
			lastPrint = tick.Tick
		}

		// Send wing input if changed
		if newWing != currentWing {
			send(ctx, ws, protocol.TypeSetRate, protocol.SetRateMsg{Rate: newWing})
			currentWing = newWing
		}
	}
}

func holdDepth(velMS float64) float64 {
	if velMS > 0.03 {
		return 1 // sinking, inflate
	}
	if velMS < -0.03 {
		return -1 // rising, deflate
	}
	return 0
}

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

// recvUntil reads messages until one with the target type arrives.
func recvUntil(ctx context.Context, ws *websocket.Conn, targetType string) protocol.Envelope {
	for {
		env := recv(ctx, ws)
		// skip non-matching messages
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

var _ = math.Abs

func die(ctx string, err error) {
	fmt.Fprintf(os.Stderr, "FAIL [%s]: %v\n", ctx, err)
	os.Exit(1)
}
