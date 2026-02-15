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

// Three real dive profiles validated against published tables:
//
//   1. Recreational 30m on air, 20 min — NOAA NDL table
//   2. Moderate deco 40m on air, 20 min — DECO 2000 table
//   3. Deep trimix 60m Tx18/45, 20 min — MultiDeco ZHL-16C
//
// Now uses buoyancy physics with bang-bang wing controller.

func main() {
	addr := "ws://localhost:9876/ws"

	profiles := []diveProfile{
		recreational(),
		moderateDeco(),
		deepTrimix(),
	}

	for i, p := range profiles {
		fmt.Printf("\n%s\n", strings.Repeat("=", 72))
		fmt.Printf("  PROFILE %d: %s\n", i+1, p.name)
		fmt.Printf("  %s\n", p.description)
		fmt.Printf("%s\n\n", strings.Repeat("=", 72))

		runProfile(addr, p)

		fmt.Println()
	}

	fmt.Println("=== ALL PROFILES COMPLETE ===")
}

type diveProfile struct {
	name        string
	description string
	plan        protocol.DivePlan
	// AI diver behavior
	targetDepth  float64
	bottomTime   float64 // planned bottom time in minutes
	gasSwitchIdx int     // cylinder index to switch to during ascent (-1 = none)
	switchDepth  float64 // depth to switch gas at
}

func recreational() diveProfile {
	return diveProfile{
		name:        "Recreational — 30m Air / 20 min",
		description: "NOAA NDL dive. Single AL80, no deco obligation expected.",
		plan: protocol.DivePlan{
			ScenarioID:  "default",
			MaxDepthM:   30,
			BottomTimeM: 20,
			GFLow:       30,
			GFHigh:      70,
			Cylinders: []protocol.CylinderState{{
				GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7},
				VolumeLiters:  11.1,
				StartPressure: 207,
				Pressure:      207,
				IsActive:      true,
			}},
		},
		targetDepth:  30,
		bottomTime:   20,
		gasSwitchIdx: -1,
	}
}

func moderateDeco() diveProfile {
	return diveProfile{
		name:        "Moderate Deco — 40m Air / 20 min",
		description: "DECO 2000 table profile. Twinset 24L air. Expect ~16 min deco.",
		plan: protocol.DivePlan{
			ScenarioID:  "default",
			MaxDepthM:   40,
			BottomTimeM: 20,
			GFLow:       40,
			GFHigh:      85,
			Cylinders: []protocol.CylinderState{{
				GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7},
				VolumeLiters:  24,
				StartPressure: 200,
				Pressure:      200,
				IsActive:      true,
			}},
		},
		targetDepth:  40,
		bottomTime:   20,
		gasSwitchIdx: -1,
	}
}

func deepTrimix() diveProfile {
	return diveProfile{
		name:        "Deep Trimix — 60m Tx18/45 / 20 min",
		description: "MultiDeco ZHL-16C profile. Twinset Tx18/45 + EAN50 stage. GF 30/85.",
		plan: protocol.DivePlan{
			ScenarioID:  "default",
			MaxDepthM:   60,
			BottomTimeM: 20,
			GFLow:       30,
			GFHigh:      85,
			Cylinders: []protocol.CylinderState{
				{
					GasMix:        protocol.GasMix{Label: "Tx18/45", FO2: 0.18, FHe: 0.45, FN2: 0.37, MOD: 67.8},
					VolumeLiters:  24,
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
		},
		targetDepth:  60,
		bottomTime:   20,
		gasSwitchIdx: 1,
		switchDepth:  21,
	}
}

// diveState tracks the AI diver's decision state.
type diveState struct {
	phase          string  // descending, bottom, ascending, deco_stop, safety_stop, surfacing, done
	bottomTimeLeft float64
	safetyStopDone float64
	gasSwitched    bool
	decoStopDepth  float64
	currentWing    float64
}

func runProfile(addr string, p diveProfile) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()

	ws, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		die("dial", err)
	}
	defer ws.Close(websocket.StatusNormalClosure, "done")

	// Create session
	send(ctx, ws, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "Test Diver",
		ScenarioID:  "default",
	})
	env := recv(ctx, ws)
	expect(env, protocol.TypeSessionCreated)
	var created protocol.SessionCreatedMsg
	json.Unmarshal(env.Payload, &created)
	playerID := created.PlayerID

	// Ready + start
	send(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recv(ctx, ws) // ready_state
	send(ctx, ws, protocol.TypeStartGame, protocol.StartGameMsg{})
	recv(ctx, ws) // phase_changed → PLANNING

	// Submit plan
	send(ctx, ws, protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: p.plan})
	recv(ctx, ws) // plan_updated

	// Ready + lock → DIVING
	send(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recv(ctx, ws) // ready_state
	send(ctx, ws, protocol.TypeLockPlan, protocol.LockPlanMsg{})
	env = recv(ctx, ws) // phase_changed → DIVING
	expect(env, protocol.TypePhaseChanged)

	// Dive loop
	printHeader()
	ds := &diveState{
		phase:          "descending",
		bottomTimeLeft: p.bottomTime,
	}

	for {
		env = recv(ctx, ws)

		if env.Type == protocol.TypeDiveComplete {
			var dc protocol.DiveCompleteMsg
			json.Unmarshal(env.Payload, &dc)
			fmt.Printf("\n--- DIVE COMPLETE: %s ---\n", dc.Reason)

			env = recv(ctx, ws)
			if env.Type == protocol.TypeDebrief {
				var db protocol.DebriefMsg
				json.Unmarshal(env.Payload, &db)
				printDebrief(db)
			}
			// Read phase_changed to DEBRIEF
			recv(ctx, ws)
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

		newWing, cmd := decideAction(*state, ds, &p)
		printTick(tick.Tick, *state, ds.phase, newWing)

		// Send command if needed (gas switch)
		if cmd != nil {
			send(ctx, ws, protocol.TypeCommand, protocol.CommandMsg{Action: *cmd})
		}

		// Send wing input change if different
		if newWing != ds.currentWing {
			send(ctx, ws, protocol.TypeSetRate, protocol.SetRateMsg{Rate: newWing})
			ds.currentWing = newWing
		}
	}
}

func decideAction(state protocol.DiverStateView, ds *diveState, p *diveProfile) (float64, *protocol.Action) {
	depth := state.DepthM
	velocity := state.RateMMin / 60.0 // m/s, positive=descending

	switch ds.phase {
	case "descending":
		if depth >= p.targetDepth-1 {
			ds.phase = "bottom"
			return holdDepthWing(velocity), nil
		}
		// Want to sink
		distLeft := p.targetDepth - depth
		if distLeft < 5 && velocity > 0.2 {
			return 1, nil // brake
		}
		if velocity < 0.3 {
			return -1, nil // deflate to sink
		}
		return 0, nil

	case "bottom":
		ds.bottomTimeLeft -= 1.0

		shouldAscend := false
		reason := ""

		if ds.bottomTimeLeft <= 0 {
			shouldAscend = true
			reason = "bottom time complete"
		} else if state.NDLMin < 3 && state.NDLMin >= 0 {
			shouldAscend = true
			reason = fmt.Sprintf("NDL low (%.0f min)", state.NDLMin)
		} else if len(state.Cylinders) > 0 && state.Cylinders[state.ActiveGas].Pressure < 80 {
			shouldAscend = true
			reason = fmt.Sprintf("gas low (%.0f bar)", state.Cylinders[state.ActiveGas].Pressure)
		}

		if shouldAscend {
			ds.phase = "ascending"
			fmt.Printf("         >> Leaving bottom: %s\n", reason)
			return 1, nil // inflate to ascend
		}
		return holdDepthWing(velocity), nil

	case "ascending":
		// Gas switch check
		if p.gasSwitchIdx > 0 && !ds.gasSwitched && depth <= p.switchDepth {
			ds.gasSwitched = true
			fmt.Printf("         >> Gas switch to %s at %.0fm\n",
				p.plan.Cylinders[p.gasSwitchIdx].GasMix.Label, depth)
			cmd := protocol.Action{Type: protocol.ActionSwitchGas, GasIndex: p.gasSwitchIdx}
			// Continue ascending
			wing := ascentWing(velocity)
			return wing, &cmd
		}

		// If we have a ceiling, stop
		if state.CeilingM > 0 {
			stopDepth := ceilToStop(state.CeilingM)
			if depth <= stopDepth+1 {
				ds.phase = "deco_stop"
				ds.decoStopDepth = stopDepth
				return holdDepthWing(velocity), nil
			}
			return ascentWing(velocity), nil
		}

		// No ceiling — go to safety stop
		if depth <= 6 {
			ds.phase = "safety_stop"
			ds.safetyStopDone = 0
			return holdDepthWing(velocity), nil
		}
		return ascentWing(velocity), nil

	case "deco_stop":
		if state.CeilingM < ds.decoStopDepth-0.5 || state.CeilingM <= 0 {
			ds.phase = "ascending"
			if state.CeilingM <= 0 {
				if depth > 6 {
					return ascentWing(velocity), nil
				}
				ds.phase = "safety_stop"
				ds.safetyStopDone = 0
				return holdDepthWing(velocity), nil
			}
			return ascentWing(velocity), nil
		}
		return holdDepthWing(velocity), nil

	case "safety_stop":
		ds.safetyStopDone += 1.0
		if ds.safetyStopDone >= 3 {
			ds.phase = "surfacing"
			return 1, nil
		}
		return holdDepthWing(velocity), nil

	case "surfacing":
		if depth <= 0 {
			ds.phase = "done"
		}
		// Gentle ascent
		if velocity > -0.03 {
			return 1, nil
		}
		if velocity < -0.15 {
			return -1, nil
		}
		return 0, nil

	case "done":
		return 0, nil
	}

	return 0, nil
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

func ascentWing(velocity float64) float64 {
	if velocity > -0.05 {
		return 1 // inflate to go up
	}
	if velocity < -0.25 {
		return -1 // slow down
	}
	return 0
}

// ceilToStop rounds a ceiling up to the nearest 3m stop.
func ceilToStop(ceilingM float64) float64 {
	stop := float64(int((ceilingM+2.9)/3) * 3)
	if stop < 3 {
		stop = 3
	}
	return stop
}

func printHeader() {
	fmt.Printf("%-4s  %-6s  %-4s  %-7s  %-5s  %-5s  %-5s  %-5s  %-5s  %-4s  %-8s  %s\n",
		"Tick", "Depth", "Gas", "Press", "PPO2", "NDL", "Ceil", "TTS", "END", "CNS%", "Status", "Wing")
	fmt.Println(strings.Repeat("─", 90))
}

func printTick(tick int, s protocol.DiverStateView, phase string, wing float64) {
	pressure := 0.0
	gasLabel := "?"
	if s.ActiveGas < len(s.Cylinders) {
		pressure = s.Cylinders[s.ActiveGas].Pressure
		gasLabel = s.Cylinders[s.ActiveGas].GasMix.Label
	}
	if len(gasLabel) > 4 {
		gasLabel = gasLabel[:4]
	}

	ndlStr := fmt.Sprintf("%.0f", s.NDLMin)
	if s.NDLMin >= 999 {
		ndlStr = "---"
	}

	ceilStr := "---"
	if s.CeilingM > 0 {
		ceilStr = fmt.Sprintf("%.0f", s.CeilingM)
	}

	ttsStr := "---"
	if s.TTSMin > 0 {
		ttsStr = fmt.Sprintf("%.0f", s.TTSMin)
	}

	endStr := fmt.Sprintf("%.0f", s.ENDAM)

	wingStr := "hold"
	if wing > 0 {
		wingStr = "INF"
	} else if wing < 0 {
		wingStr = "DEF"
	}

	fmt.Printf("%-4d  %-6.1f  %-4s  %-7.0f  %-5.2f  %-5s  %-5s  %-5s  %-5s  %-4.0f  %-8s  %s\n",
		tick, s.DepthM, gasLabel, pressure, s.PPO2, ndlStr, ceilStr, ttsStr, endStr, s.CNSPct, s.Status, wingStr)
}

func printDebrief(db protocol.DebriefMsg) {
	fmt.Println()
	fmt.Printf("┌─ DEBRIEF ─ Outcome: %s ", db.Outcome)
	fmt.Println(strings.Repeat("─", 40))
	for _, d := range db.Divers {
		fmt.Printf("│  Max depth:    %6.1f m\n", d.MaxDepthM)
		fmt.Printf("│  Avg depth:    %6.1f m\n", d.AvgDepthM)
		fmt.Printf("│  Runtime:      %6.1f min\n", d.RunTimeMin)
		fmt.Printf("│  Gas consumed: %6.0f L\n", d.GasConsumedL)
		fmt.Printf("│  Max PPO2:     %6.2f\n", d.MaxPPO2)
		fmt.Printf("│  Max END:      %6.1f m\n", d.MaxENDM)
		fmt.Printf("│  Peak CNS:     %6.1f%%\n", d.PeakCNSPct)
		fmt.Printf("│  Peak stress:  %6.1f%%\n", d.PeakStressPct)
		fmt.Printf("│  Final status: %s\n", d.FinalStatus)

		if len(d.DepthProfile) > 0 {
			fmt.Println("│")
			fmt.Println("│  Depth profile:")
			printProfile(d.DepthProfile, d.MaxDepthM)
		}
	}
	fmt.Printf("└%s\n", strings.Repeat("─", 60))
}

func printProfile(profile []protocol.DepthRecord, maxDepth float64) {
	if maxDepth <= 0 {
		maxDepth = 1
	}
	width := 45
	for _, rec := range profile {
		barLen := int(rec.DepthM / maxDepth * float64(width))
		if barLen < 0 {
			barLen = 0
		}
		bar := strings.Repeat("█", barLen)
		fmt.Printf("│  %4.0f min │%-*s│ %.0fm\n", rec.TimeMin, width, bar, rec.DepthM)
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
