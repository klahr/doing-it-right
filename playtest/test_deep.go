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

// Playtest: reactive 30m dive at 10x speed to verify safety stop + grading.

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	addr := "ws://localhost:8080/ws"

	fmt.Println("=== Playtest: 30m Deep Dive (10x speed) ===")

	// Connect
	ws, _, err := websocket.Dial(ctx, addr, &websocket.DialOptions{})
	if err != nil {
		die("dial", err)
	}
	ws.SetReadLimit(4 << 20) // 4MB for large debrief with depth profiles
	defer ws.Close(websocket.StatusNormalClosure, "done")

	// Create session with dive_30m scenario and 10x time scale
	send(ctx, ws, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "DeepTester",
		ScenarioID:  "dive_30m",
		TimeScale:   10,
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

	// Submit dive plan: 30m, 10 min bottom time, air
	plan := protocol.DivePlan{
		ScenarioID:  "dive_30m",
		MaxDepthM:   30,
		BottomTimeM: 10,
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
	fmt.Printf("%-5s %-7s %-7s %-7s %-6s %-5s %-5s %-5s %-10s %-5s  %s\n",
		"Tick", "Time", "Depth", "MaxD", "Vel", "PPO2", "NDL", "TTS", "Status", "Wing", "Phase")
	fmt.Println(strings.Repeat("-", 95))

	// Reactive dive loop
	phase := "descending"
	targetDepth := 30.0
	safetyDepth := 5.0
	safetyHoldMin := 0.0  // accumulated time at safety stop
	bottomStartMin := 0.0
	lastRunTimeMin := 0.0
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
		runTime := state.RunTimeMin

		// --- Reactive decision-making ---
		newWing := 0.0

		switch phase {
		case "descending":
			if depth >= targetDepth-1.0 {
				phase = "bottom"
				bottomStartMin = runTime
				fmt.Printf("     >> Reached bottom at %.1fm after %.1f min\n", depth, runTime)
				newWing = holdDepthTarget(depth, targetDepth, velMS)
			} else {
				distLeft := targetDepth - depth
				if distLeft < 5 && velMS > 0.25 {
					newWing = 1 // brake approaching target
				} else if velMS < 0.3 {
					newWing = -1 // deflate to sink faster
				} else {
					newWing = 0 // coast
				}
			}

		case "bottom":
			// Stay at bottom for 8 minutes of bottom time
			bottomTime := runTime - bottomStartMin
			if bottomTime > 8.0 {
				phase = "ascending"
				fmt.Printf("     >> Leaving bottom at %.1fm after %.1f min bottom (%.1f total)\n", depth, bottomTime, runTime)
				newWing = 1 // start inflating to ascend
			} else {
				newWing = holdDepthTarget(depth, targetDepth, velMS)
			}

		case "ascending":
			// Ascend at controlled rate (~9 m/min max)
			// Watch for nitrogen: if TTS > 0 and approaching 5m, do safety stop
			if state.TTSMin > 0 && depth <= safetyDepth+1.0 && depth > 1.0 {
				phase = "safety_stop"
				safetyHoldMin = 0
				fmt.Printf("     >> Starting safety stop at %.1fm (TTS=%.1f, NDL=%.0f) at %.1f min\n",
					depth, state.TTSMin, state.NDLMin, runTime)
				newWing = holdDepthTarget(depth, safetyDepth, velMS)
			} else if depth <= 0.5 {
				phase = "surfacing"
				newWing = 1
			} else {
				// Target ~8 m/min ascent (velMS ~ -0.13)
				if velMS > -0.08 {
					newWing = 1 // not ascending fast enough
				} else if velMS < -0.15 {
					newWing = -1 // ascending too fast, slow down
				} else {
					newWing = 0 // good rate
				}
			}

		case "safety_stop":
			// Hold at ~5m for 3 minutes
			inZone := math.Abs(depth-safetyDepth) < 1.5
			dt := runTime - lastRunTimeMin
			if inZone && dt > 0 {
				safetyHoldMin += dt
			}
			if safetyHoldMin >= 3.0 {
				phase = "surfacing"
				fmt.Printf("     >> Safety stop complete (%.1f min held) at %.1fm, surfacing at %.1f min\n",
					safetyHoldMin, depth, runTime)
				newWing = 1
			} else {
				newWing = holdDepthTarget(depth, safetyDepth, velMS)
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

		// Print every 100 ticks (at 10x, each tick covers 0.5s sim time, so 100 ticks ≈ 50 sim-seconds)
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
			ttsStr := fmt.Sprintf("%.1f", state.TTSMin)

			fmt.Printf("%-5d %-7.1f %-7.1f %-7.1f %-6.1f %-5.2f %-5s %-5s %-10s %-5s  %s\n",
				tick.Tick, runTime, depth, state.MaxDepthM, vel, state.PPO2, ndlStr, ttsStr,
				state.Status, wingStr, phase)
			lastPrint = tick.Tick
		}

		lastRunTimeMin = runTime

		// Send wing input if changed
		if newWing != currentWing {
			send(ctx, ws, protocol.TypeSetRate, protocol.SetRateMsg{Rate: newWing})
			currentWing = newWing
		}
	}
}

// holdDepthTarget tries to maintain a target depth using PD-like control.
func holdDepthTarget(currentDepth, targetDepth, velMS float64) float64 {
	depthError := currentDepth - targetDepth // positive = too deep, negative = too shallow
	// If too shallow and sinking slowly or rising, deflate
	if depthError < -0.5 && velMS < 0.05 {
		return -1
	}
	// If too deep and rising slowly or sinking, inflate
	if depthError > 0.5 && velMS > -0.05 {
		return 1
	}
	// Near target: damp velocity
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
