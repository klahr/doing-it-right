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

// Two divers: Alice (host) creates session, Bob joins. Both dive to 30m on air,
// Alice carries EAN50 deco bottle. Bob ascends first, Alice does a gas switch.
// Uses buoyancy physics with bang-bang wing controller.

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()

	addr := "ws://localhost:9876/ws"

	fmt.Println("=== Two-Diver Session — Buoyancy Physics ===")
	fmt.Println()

	// --- Alice creates session ---
	wsA, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		die("dial alice", err)
	}
	defer wsA.Close(websocket.StatusNormalClosure, "done")

	send(ctx, wsA, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "Alice",
		ScenarioID:  "default",
	})
	env := recv(ctx, wsA)
	expect(env, protocol.TypeSessionCreated)
	var created protocol.SessionCreatedMsg
	json.Unmarshal(env.Payload, &created)
	aliceID := created.PlayerID
	sessionCode := created.SessionCode
	fmt.Printf("Alice created session %s (ID: %s...)\n", sessionCode, aliceID[:8])

	// --- Bob joins ---
	wsB, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		die("dial bob", err)
	}
	defer wsB.Close(websocket.StatusNormalClosure, "done")

	send(ctx, wsB, protocol.TypeJoinSession, protocol.JoinSessionMsg{
		SessionCode: sessionCode,
		DisplayName: "Bob",
	})
	env = recv(ctx, wsB)
	expect(env, protocol.TypeSessionJoined)
	var joined protocol.SessionJoinedMsg
	json.Unmarshal(env.Payload, &joined)
	bobID := joined.PlayerID
	fmt.Printf("Bob joined session (ID: %s...)\n", bobID[:8])

	// Alice sees player_joined
	env = recv(ctx, wsA)
	expect(env, protocol.TypePlayerJoined)
	fmt.Println("Alice sees Bob joined")

	// --- Both ready in lobby ---
	send(ctx, wsA, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recv(ctx, wsA) // Alice ready_state
	recv(ctx, wsB) // Bob sees Alice ready

	send(ctx, wsB, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recv(ctx, wsA) // Alice sees Bob ready
	recv(ctx, wsB) // Bob ready_state

	// --- Alice starts game ---
	send(ctx, wsA, protocol.TypeStartGame, protocol.StartGameMsg{})
	recv(ctx, wsA) // phase_changed PLANNING
	recv(ctx, wsB) // phase_changed PLANNING
	fmt.Println("Phase: PLANNING")

	// --- Submit plan with 2 cylinders ---
	plan := protocol.DivePlan{
		ScenarioID:  "default",
		MaxDepthM:   30,
		BottomTimeM: 15,
		GFLow:       30,
		GFHigh:      70,
		Cylinders: []protocol.CylinderState{
			{
				GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7},
				VolumeLiters:  11.1,
				StartPressure: 200,
				Pressure:      200,
				IsActive:      true,
			},
			{
				GasMix:        protocol.GasMix{Label: "EAN50", FO2: 0.50, FHe: 0, FN2: 0.50, MOD: 22},
				VolumeLiters:  7,
				StartPressure: 200,
				Pressure:      200,
				IsActive:      false,
			},
		},
	}
	send(ctx, wsA, protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: plan})
	recv(ctx, wsA) // plan_updated (Alice)
	recv(ctx, wsB) // plan_updated (Bob)

	fmt.Println("Plan submitted with 2 cylinders (Air + EAN50)")

	// --- Both ready + lock → DIVING ---
	send(ctx, wsA, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recv(ctx, wsA)
	recv(ctx, wsB)

	send(ctx, wsB, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recv(ctx, wsA)
	recv(ctx, wsB)

	send(ctx, wsA, protocol.TypeLockPlan, protocol.LockPlanMsg{})
	env = recv(ctx, wsA)
	expect(env, protocol.TypePhaseChanged)
	recv(ctx, wsB) // phase_changed DIVING
	fmt.Println("Phase: DIVING")
	fmt.Println()

	// --- Dive loop ---
	printHeader()

	alice := &aiState{phase: "descending", bottomTimeLeft: 15}
	bob := &aiState{phase: "descending", bottomTimeLeft: 15}

	tickCount := 0

	for {
		// Read from Alice's connection (both get the same ticks)
		env = recv(ctx, wsA)
		// Also drain Bob's connection in background
		go func() { recv(ctx, wsB) }()

		if env.Type == protocol.TypeDiveComplete {
			var dc protocol.DiveCompleteMsg
			json.Unmarshal(env.Payload, &dc)
			fmt.Printf("\n--- DIVE COMPLETE: %s ---\n", dc.Reason)

			env = recv(ctx, wsA)
			go func() { recv(ctx, wsB) }()
			if env.Type == protocol.TypeDebrief {
				var db protocol.DebriefMsg
				json.Unmarshal(env.Payload, &db)
				printDebrief(db)
			}
			recv(ctx, wsA) // phase_changed DEBRIEF
			break
		}

		if env.Type != protocol.TypeTick {
			continue
		}

		var tick protocol.TickMsg
		json.Unmarshal(env.Payload, &tick)
		tickCount++

		// Find states
		var aliceState, bobState *protocol.DiverStateView
		for i := range tick.Divers {
			if tick.Divers[i].PlayerID == aliceID {
				aliceState = &tick.Divers[i]
			}
			if tick.Divers[i].PlayerID == bobID {
				bobState = &tick.Divers[i]
			}
		}

		if aliceState == nil || bobState == nil {
			continue
		}

		// Alice AI — dives deep, does gas switch on ascent at 21m
		aliceWing := decideWingInput(aliceState, alice)
		// Bob AI — simpler, no gas switch
		bobWing := decideWingInput(bobState, bob)

		// Print every 5 ticks to keep output manageable
		if tickCount%5 == 1 || tickCount <= 5 {
			printDualTick(tick.Tick, *aliceState, aliceWing, alice.phase, *bobState, bobWing, bob.phase)
		}

		// Send wing inputs
		if aliceWing != alice.currentWing {
			send(ctx, wsA, protocol.TypeSetRate, protocol.SetRateMsg{Rate: aliceWing})
			alice.currentWing = aliceWing
		}
		if bobWing != bob.currentWing {
			send(ctx, wsB, protocol.TypeSetRate, protocol.SetRateMsg{Rate: bobWing})
			bob.currentWing = bobWing
		}

		// Alice gas switch at 21m during ascent
		if alice.phase == "ascending" && !alice.gasSwitched && aliceState.DepthM <= 21 {
			alice.gasSwitched = true
			fmt.Printf("     >> Alice switches to EAN50 at %.0fm\n", aliceState.DepthM)
			send(ctx, wsA, protocol.TypeCommand, protocol.CommandMsg{
				Action: protocol.Action{Type: protocol.ActionSwitchGas, GasIndex: 1},
			})
		}
	}

	fmt.Println()
	fmt.Println("=== TWO-DIVER SESSION COMPLETE ===")
}

type aiState struct {
	phase          string
	bottomTimeLeft float64
	safetyStopDone float64
	currentWing    float64
	gasSwitched    bool
}

func decideWingInput(state *protocol.DiverStateView, ai *aiState) float64 {
	depth := state.DepthM
	velocity := state.RateMMin / 60.0 // m/s, positive=descending

	switch ai.phase {
	case "descending":
		if depth >= 29 {
			ai.phase = "bottom"
			return holdDepthWing(velocity)
		}
		// Want to sink
		if depth > 25 && velocity > 0.2 {
			return 1 // brake approaching target
		}
		if velocity < 0.3 {
			return -1 // deflate to sink
		}
		return 0

	case "bottom":
		ai.bottomTimeLeft -= 1.0
		if ai.bottomTimeLeft <= 0 {
			ai.phase = "ascending"
			fmt.Printf("     >> %s leaving bottom (time complete)\n", state.DisplayName)
			return 1 // inflate to start ascending
		}
		return holdDepthWing(velocity)

	case "ascending":
		if depth <= 6 {
			ai.phase = "safety_stop"
			ai.safetyStopDone = 0
			return holdDepthWing(velocity)
		}
		// Want to ascend at moderate rate
		if velocity > -0.05 {
			return 1 // inflate to go up
		}
		if velocity < -0.25 {
			return -1 // slow down
		}
		return 0

	case "safety_stop":
		ai.safetyStopDone += 1.0
		if ai.safetyStopDone >= 3 {
			ai.phase = "surfacing"
			return 1 // inflate to surface
		}
		return holdDepthWing(velocity)

	case "surfacing":
		if depth <= 0 {
			ai.phase = "done"
			return 0
		}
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

func holdDepthWing(velocity float64) float64 {
	if velocity > 0.05 {
		return 1 // sinking, inflate
	}
	if velocity < -0.05 {
		return -1 // rising, deflate
	}
	return 0
}

func printHeader() {
	fmt.Printf("%-4s │ %-26s │ %-26s\n", "Tick", "Alice", "Bob")
	fmt.Printf("     │ %-6s %-4s %-5s %-4s %-5s │ %-6s %-4s %-5s %-4s %-5s\n",
		"Depth", "Gas", "Press", "PPO2", "Phase", "Depth", "Gas", "Press", "PPO2", "Phase")
	fmt.Println(strings.Repeat("─", 65))
}

func printDualTick(tick int, a protocol.DiverStateView, aWing float64, aPhase string, b protocol.DiverStateView, bWing float64, bPhase string) {
	aGas, aPress := gasInfo(a)
	bGas, bPress := gasInfo(b)

	_ = aWing
	_ = bWing

	fmt.Printf("%-4d │ %5.1fm %-4s %5.0f %4.2f %-5s │ %5.1fm %-4s %5.0f %4.2f %-5s\n",
		tick, a.DepthM, aGas, aPress, a.PPO2, shortPhase(aPhase),
		b.DepthM, bGas, bPress, b.PPO2, shortPhase(bPhase))
}

func gasInfo(s protocol.DiverStateView) (string, float64) {
	if s.ActiveGas < len(s.Cylinders) {
		label := s.Cylinders[s.ActiveGas].GasMix.Label
		if len(label) > 4 {
			label = label[:4]
		}
		return label, s.Cylinders[s.ActiveGas].Pressure
	}
	return "?", 0
}

func shortPhase(phase string) string {
	switch phase {
	case "descending":
		return "DSC"
	case "bottom":
		return "BOT"
	case "ascending":
		return "ASC"
	case "safety_stop":
		return "SAF"
	case "surfacing":
		return "SFC"
	case "done":
		return "DONE"
	default:
		return phase[:3]
	}
}

func printDebrief(db protocol.DebriefMsg) {
	fmt.Println()
	fmt.Printf("┌─ DEBRIEF ─ Outcome: %s ", db.Outcome)
	fmt.Println(strings.Repeat("─", 40))
	for _, d := range db.Divers {
		fmt.Printf("│  %s\n", d.DisplayName)
		fmt.Printf("│    Max depth: %5.1f m   Runtime: %5.1f min\n", d.MaxDepthM, d.RunTimeMin)
		fmt.Printf("│    Gas used: %5.0f L   Max PPO2: %.2f\n", d.GasConsumedL, d.MaxPPO2)
		fmt.Printf("│    Peak CNS: %5.1f%%   Peak stress: %.1f%%\n", d.PeakCNSPct, d.PeakStressPct)
		fmt.Printf("│    Final: %s\n", d.FinalStatus)
	}
	fmt.Printf("└%s\n", strings.Repeat("─", 60))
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
