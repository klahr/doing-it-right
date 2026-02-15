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

// Solo dive: one player dives to 30m on air using buoyancy physics.
// AI uses bang-bang controller: inflate/deflate/hold to manage wing and reach target depth.

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	addr := "ws://localhost:9876/ws"

	fmt.Println("=== Solo Dive — Buoyancy Physics ===")
	fmt.Println()

	// --- Connect ---
	ws, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		die("dial", err)
	}
	defer ws.Close(websocket.StatusNormalClosure, "done")

	// --- Create session ---
	send(ctx, ws, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "Solo Diver",
		ScenarioID:  "default",
	})
	env := recv(ctx, ws)
	expect(env, protocol.TypeSessionCreated)
	var created protocol.SessionCreatedMsg
	json.Unmarshal(env.Payload, &created)
	playerID := created.PlayerID
	fmt.Printf("Session: %s | Diver: %s\n", created.SessionCode, playerID[:8]+"...")

	// --- Ready + start game ---
	send(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recv(ctx, ws) // ready_state
	send(ctx, ws, protocol.TypeStartGame, protocol.StartGameMsg{})
	recv(ctx, ws) // phase_changed → PLANNING

	// --- Submit dive plan ---
	plan := protocol.DivePlan{
		ScenarioID:  "default",
		MaxDepthM:   30,
		BottomTimeM: 20,
		GFLow:       30,
		GFHigh:      70,
		Cylinders: []protocol.CylinderState{{
			GasMix: protocol.GasMix{
				Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.6,
			},
			VolumeLiters: 12, StartPressure: 200, Pressure: 200, IsActive: true,
		}},
	}
	send(ctx, ws, protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: plan})
	recv(ctx, ws) // plan_updated

	// --- Ready + lock plan → DIVING ---
	send(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recv(ctx, ws) // ready_state
	send(ctx, ws, protocol.TypeLockPlan, protocol.LockPlanMsg{})

	// Expect phase_changed → DIVING
	env = recv(ctx, ws)
	expect(env, protocol.TypePhaseChanged)
	fmt.Println("Phase: DIVING")
	fmt.Println()

	// --- Dive loop: real-time ---
	printHeader()

	targetDepth := 30.0
	bottomTimeLeft := 20.0
	phase := "descending"
	safetyStopDone := 0.0
	currentWing := 0.0

	for {
		env = recv(ctx, ws)

		if env.Type == protocol.TypeDiveComplete {
			var dc protocol.DiveCompleteMsg
			json.Unmarshal(env.Payload, &dc)
			fmt.Printf("\n--- DIVE COMPLETE: %s ---\n", dc.Reason)

			// Read debrief
			env = recv(ctx, ws)
			if env.Type == protocol.TypeDebrief {
				var db protocol.DebriefMsg
				json.Unmarshal(env.Payload, &db)
				printDebrief(db)
			}
			// Read phase_changed to DEBRIEF
			env = recv(ctx, ws)
			break
		}

		if env.Type != protocol.TypeTick {
			continue
		}

		var tick protocol.TickMsg
		json.Unmarshal(env.Payload, &tick)

		// Find our state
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

		// --- Decision making ---
		newWing := decideWingInput(state, &phase, &targetDepth, &bottomTimeLeft, &safetyStopDone)

		printTick(tick.Tick, *state, phase, newWing)

		// Send wing input change if different
		if newWing != currentWing {
			send(ctx, ws, protocol.TypeSetRate, protocol.SetRateMsg{Rate: newWing})
			currentWing = newWing
		}
	}

	fmt.Println()
	fmt.Println("=== DIVE SESSION COMPLETE ===")
}

func decideWingInput(state *protocol.DiverStateView, phase *string, targetDepth *float64, bottomTimeLeft *float64, safetyStopDone *float64) float64 {
	depth := state.DepthM
	velocity := state.RateMMin / 60.0 // m/s, positive=descending

	switch *phase {
	case "descending":
		if depth >= *targetDepth-1 {
			*phase = "bottom"
			return decideBottomWing(velocity)
		}
		// Want to sink: if too slow, deflate; if approaching target fast, inflate to brake
		distLeft := *targetDepth - depth
		if distLeft < 5 && velocity > 0.2 {
			return 1 // inflate to slow down approaching target
		}
		if velocity < 0.3 {
			return -1 // deflate to sink faster
		}
		return 0 // coasting at good speed

	case "bottom":
		*bottomTimeLeft -= 1.0

		shouldAscend := false
		reason := ""

		if *bottomTimeLeft <= 0 {
			shouldAscend = true
			reason = "bottom time complete"
		} else if state.NDLMin < 3 && state.NDLMin >= 0 {
			shouldAscend = true
			reason = fmt.Sprintf("NDL low (%.0f min)", state.NDLMin)
		} else if len(state.Cylinders) > 0 && state.Cylinders[state.ActiveGas].Pressure < 80 {
			shouldAscend = true
			reason = fmt.Sprintf("gas low (%.0f bar)", state.Cylinders[state.ActiveGas].Pressure)
		} else if state.CeilingM > 0 {
			shouldAscend = true
			reason = fmt.Sprintf("ceiling forming (%.0fm)", state.CeilingM)
		}

		if shouldAscend {
			*phase = "ascending"
			fmt.Printf("     >> Leaving bottom: %s\n", reason)
			return 1 // inflate to start ascending
		}
		return decideBottomWing(velocity)

	case "ascending":
		if state.CeilingM > 0 && depth <= state.CeilingM+3 {
			*phase = "deco_stop"
			return decideBottomWing(velocity) // hold depth
		}
		if depth <= 6 {
			*phase = "safety_stop"
			*safetyStopDone = 0
			return decideBottomWing(velocity) // hold depth
		}
		// Want to ascend: inflate to go up, but not too fast
		if velocity > -0.05 {
			return 1 // inflate more to ascend
		}
		if velocity < -0.25 {
			return -1 // deflate to slow ascent rate
		}
		return 0 // good ascent rate

	case "deco_stop":
		if state.CeilingM <= depth-3 || state.CeilingM <= 0 {
			if depth <= 6 {
				*phase = "safety_stop"
				*safetyStopDone = 0
			} else {
				*phase = "ascending"
			}
			return 1 // inflate to resume ascent
		}
		return decideBottomWing(velocity) // hold depth

	case "safety_stop":
		*safetyStopDone += 1.0
		if *safetyStopDone >= 3 {
			*phase = "surfacing"
			return 1 // inflate to surface
		}
		return decideBottomWing(velocity) // hold depth

	case "surfacing":
		if depth <= 0 {
			*phase = "done"
			return 0
		}
		// Gentle ascent to surface
		if velocity > -0.03 {
			return 1
		}
		if velocity < -0.15 {
			return -1
		}
		return 0

	case "done":
		return 0
	}

	return 0
}

// decideBottomWing holds depth: oppose any velocity
func decideBottomWing(velocity float64) float64 {
	if velocity > 0.05 {
		return 1 // sinking, inflate
	}
	if velocity < -0.05 {
		return -1 // rising, deflate
	}
	return 0
}

func printHeader() {
	fmt.Printf("%-4s %-6s %-7s %-5s %-5s %-6s %-6s %-4s %-8s %-6s %-5s\n",
		"Tick", "Depth", "Presbar", "PPO2", "NDL", "Ceil", "TTS", "CNS%", "Status", "Vel", "Wing")
	fmt.Println(strings.Repeat("-", 80))
}

func printTick(tick int, s protocol.DiverStateView, phase string, wing float64) {
	pressure := 0.0
	if len(s.Cylinders) > 0 && s.ActiveGas < len(s.Cylinders) {
		pressure = s.Cylinders[s.ActiveGas].Pressure
	}

	ndlStr := fmt.Sprintf("%.0f", s.NDLMin)
	if s.NDLMin >= 999 {
		ndlStr = "---"
	}

	ceilStr := "---"
	if s.CeilingM > 0 {
		ceilStr = fmt.Sprintf("%.0fm", s.CeilingM)
	}

	ttsStr := fmt.Sprintf("%.0f", s.TTSMin)
	if s.TTSMin <= 0 {
		ttsStr = "---"
	}

	velStr := fmt.Sprintf("%.1f", s.RateMMin)

	wingStr := "hold"
	if wing > 0 {
		wingStr = "INF"
	} else if wing < 0 {
		wingStr = "DEF"
	}

	fmt.Printf("%-4d %-6.1f %-7.0f %-5.2f %-5s %-6s %-6s %-4.0f %-8s %-6s %s\n",
		tick, s.DepthM, pressure, s.PPO2, ndlStr, ceilStr, ttsStr, s.CNSPct, s.Status, velStr, wingStr)
}

func printDebrief(db protocol.DebriefMsg) {
	fmt.Println()
	fmt.Println("=== DEBRIEF ===")
	fmt.Printf("Outcome: %s\n", db.Outcome)
	for _, d := range db.Divers {
		fmt.Printf("\nDiver: %s\n", d.DisplayName)
		fmt.Printf("  Max Depth:    %.1f m\n", d.MaxDepthM)
		fmt.Printf("  Avg Depth:    %.1f m\n", d.AvgDepthM)
		fmt.Printf("  Run Time:     %.1f min\n", d.RunTimeMin)
		fmt.Printf("  Gas Used:     %.0f L\n", d.GasConsumedL)
		fmt.Printf("  Max PPO2:     %.2f\n", d.MaxPPO2)
		fmt.Printf("  Max END:      %.1f m\n", d.MaxENDM)
		fmt.Printf("  Peak CNS:     %.1f%%\n", d.PeakCNSPct)
		fmt.Printf("  Peak Stress:  %.1f%%\n", d.PeakStressPct)
		fmt.Printf("  Final Status: %s\n", d.FinalStatus)

		if len(d.DepthProfile) > 0 {
			fmt.Println()
			fmt.Println("  Depth Profile:")
			printProfile(d.DepthProfile, d.MaxDepthM)
		}
	}
}

func printProfile(profile []protocol.DepthRecord, maxDepth float64) {
	if maxDepth <= 0 {
		maxDepth = 1
	}
	width := 50
	for _, rec := range profile {
		barLen := int(rec.DepthM / maxDepth * float64(width))
		if barLen < 0 {
			barLen = 0
		}
		bar := strings.Repeat("#", barLen)
		fmt.Printf("  %5.0f min |%-*s| %.1fm\n", rec.TimeMin, width, bar, rec.DepthM)
	}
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

func expect(env protocol.Envelope, expected string) {
	if env.Type != expected {
		die(fmt.Sprintf("expected %s", expected), fmt.Errorf("got %s: %s", env.Type, string(env.Payload)))
	}
}

// suppress unused import
var _ = math.Abs

func die(context string, err error) {
	fmt.Fprintf(os.Stderr, "FAIL [%s]: %v\n", context, err)
	os.Exit(1)
}
