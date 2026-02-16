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

// Playtest: proper 100m technical dive with trimix, deco gases, and expedition gear.
//
// Gas plan:
//   Cyl 0: Tx15/55  (bottom gas, MOD ~83m at PPO2 1.4 — PPO2 1.65 at 100m, brief exposure)
//   Cyl 1: EAN50    (deco gas, MOD 22m at PPO2 1.6)
//   Cyl 2: O2       (shallow deco, MOD 6m at PPO2 1.6)
//
// Profile:
//   Descend to 100m → 2 min bottom → ascend at 9 m/min → gas switches → deco stops → surface

const (
	targetDepth   = 100.0
	brakeDepth    = 65.0  // start braking here — wing inflation is slow, need early brake
	bottomTimeMin = 2.0
	ean50SwitchM  = 21.0  // switch to EAN50 at 21m (MOD=22m, need margin for PPO2 check)
	o2SwitchM     = 5.5   // switch to O2 at 5.5m (MOD=6m, need margin)
	printInterval = 1000  // print every N ticks (1 tick message per batch at 1000x)

	// Descent rate targets (m/min, positive = descending)
	descentMaxMMin = 18.0 // max descent rate during controlled braking

	// Ascent rate target (m/min, negative = ascending)
	ascentTargetMMin = -8.0 // target below 9 m/min safe rate to allow for proportional overshoot

	// Proportional control gains
	velGain           = 0.12 // wing rate per m/min velocity error
	depthGain         = 1.5  // target velocity (m/min) per meter depth error
	depthMaxRate      = 0.4  // max wing rate during depth holds (prevents oscillation with 60L wing)
	ceilingApproachM  = 6.0  // start slowing down this many meters before ceiling
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()

	addr := "ws://localhost:8080/ws"

	fmt.Println("=== Playtest: 100m Trimix Technical Dive (1000x speed) ===")
	fmt.Println("Gas: Tx15/55 → EAN50 @22m → O2 @6m | Gear: Expedition (60L wing, drysuit)")
	fmt.Println()

	ws, _, err := websocket.Dial(ctx, addr, &websocket.DialOptions{})
	if err != nil {
		die("dial", err)
	}
	ws.SetReadLimit(64 << 20)
	defer ws.Close(websocket.StatusNormalClosure, "done")

	// Create session
	send(ctx, ws, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "TrimixDiver",
		ScenarioID:  "dive_100m",
		TimeScale:   1000,
	})
	env := recv(ctx, ws)
	expect(env, protocol.TypeSessionCreated)
	var created protocol.SessionCreatedMsg
	json.Unmarshal(env.Payload, &created)
	playerID := created.PlayerID
	fmt.Printf("Session: %s | Player: %s\n", created.SessionCode, playerID[:8])

	recvUntil(ctx, ws, protocol.TypePhaseChanged)
	fmt.Println("Phase: PLANNING")

	// Build cylinders from presets
	tx1555 := protocol.MakeCylinder(protocol.GasPresets[6]) // Tx15/55
	tx1555.IsActive = true
	ean50 := protocol.MakeCylinder(protocol.GasPresets[2]) // EAN50
	o2 := protocol.MakeCylinder(protocol.GasPresets[3])    // O2

	plan := protocol.DivePlan{
		ScenarioID:  "dive_100m",
		MaxDepthM:   targetDepth,
		BottomTimeM: bottomTimeMin,
		GFLow:       30,
		GFHigh:      70,
		Gear:        protocol.FindGearPreset("expedition"),
		Cylinders:   []protocol.CylinderState{tx1555, ean50, o2},
	}
	plan.BuildSegments()

	send(ctx, ws, protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: plan})
	recvUntil(ctx, ws, protocol.TypePlanUpdated)

	send(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	recvUntil(ctx, ws, protocol.TypeReadyState)
	send(ctx, ws, protocol.TypeLockPlan, protocol.LockPlanMsg{})
	recvUntil(ctx, ws, protocol.TypePhaseChanged)
	fmt.Println("Phase: DIVING")
	fmt.Println()

	fmt.Printf("%-5s %-7s %-7s %-6s %-7s %-5s %-5s %-6s %-5s %-5s %-7s %-6s %-5s %-10s %-6s %s\n",
		"Tick", "Time", "Depth", "Vel", "Gas", "PPO2", "NDL", "Ceil", "TTS", "CNS%", "WingL", "Buoy", "Narc", "Status", "Rate", "Phase")
	fmt.Println(strings.Repeat("-", 140))

	phase := "freefall"   // freefall → braking → bottom → ascending → surfaced
	bottomStartMin := 0.0
	currentWing := 0.0
	lastPrint := 0
	activeGas := 0         // 0=Tx15/55, 1=EAN50, 2=O2
	switchedEAN50 := false
	switchedO2 := false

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
		runTime := state.RunTimeMin
		ceiling := state.CeilingM
		newWing := 0.0
		var cmd *protocol.Action

		switch phase {
		case "freefall":
			// Deflate to accelerate descent until brakeDepth
			if depth >= brakeDepth {
				phase = "braking"
				fmt.Printf("     >> Braking at %.1fm (vel=%.1f m/min, %.1f min)\n", depth, vel, runTime)
				newWing = velControl(vel, descentMaxMMin)
			} else {
				// Full deflate during freefall for fast descent
				newWing = -1
			}

		case "braking":
			// Proportional control: slow descent rate as we approach target
			if depth >= targetDepth-2.0 {
				phase = "bottom"
				bottomStartMin = runTime
				fmt.Printf("     >> Reached bottom at %.1fm after %.1f min (vel=%.1f m/min)\n", depth, runTime, vel)
				newWing = depthControl(depth, targetDepth, vel)
			} else {
				// Target rate proportional to remaining distance
				remaining := targetDepth - depth
				targetRate := math.Min(descentMaxMMin, remaining*0.5)
				targetRate = math.Max(targetRate, 2.0)
				newWing = velControl(vel, targetRate)
			}

		case "bottom":
			// Hold depth near target, then ascend after bottom time
			bottomTime := runTime - bottomStartMin
			if bottomTime >= bottomTimeMin || depth > targetDepth+10.0 {
				phase = "ascending"
				fmt.Printf("     >> Leaving bottom at %.1fm after %.1f min bottom (%.1f total, CNS=%.0f%%)\n",
					depth, bottomTime, runTime, state.CNSPct)
				newWing = velControl(vel, ascentTargetMMin)
			} else {
				newWing = depthControl(depth, targetDepth, vel)
			}

		case "ascending":
			// Gas switches — must be at or shallower than MOD (PPO2 limit is 1.6)
			if !switchedEAN50 && depth <= ean50SwitchM && activeGas == 0 {
				switchedEAN50 = true
				activeGas = 1
				cmd = &protocol.Action{Type: protocol.ActionSwitchGas, GasIndex: 1}
				fmt.Printf("     >> Gas switch to EAN50 at %.1fm (%.1f min)\n", depth, runTime)
			}
			if !switchedO2 && depth <= o2SwitchM && activeGas == 1 {
				switchedO2 = true
				activeGas = 2
				cmd = &protocol.Action{Type: protocol.ActionSwitchGas, GasIndex: 2}
				fmt.Printf("     >> Gas switch to O2 at %.1fm (%.1f min)\n", depth, runTime)
			}

			// Ceiling-based ascent with proportional control
			if depth <= 0.5 {
				phase = "surfaced"
				fmt.Printf("     >> Surfaced at %.1f min\n", runTime)
				newWing = 0
			} else if ceiling > 0 {
				clearance := depth - ceiling // positive = diver below ceiling (safe)
				if clearance <= 2.0 {
					// At or past ceiling — hold at ceiling+0.5
					newWing = depthControl(depth, ceiling+0.5, vel)
				} else if clearance <= ceilingApproachM {
					// Approaching ceiling — slow down proportionally
					targetRate := -(clearance - 0.5) * 1.5
					targetRate = clamp(targetRate, ascentTargetMMin, -1.5)
					newWing = velControl(vel, targetRate)
				} else {
					// Far from ceiling — ascend at 9 m/min
					newWing = velControl(vel, ascentTargetMMin)
				}
			} else {
				// No ceiling — ascend at 9 m/min
				newWing = velControl(vel, ascentTargetMMin)
			}

		case "surfaced":
			newWing = 0
		}

		// Print periodically
		shouldPrint := tick.Tick-lastPrint >= printInterval
		if shouldPrint {
			rateStr := fmt.Sprintf("%+.2f", newWing)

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

			gasStr := "?"
			if state.ActiveGas < len(state.Cylinders) {
				gasStr = state.Cylinders[state.ActiveGas].GasMix.Label
			}

			ceilStr := fmt.Sprintf("%.0f", ceiling)
			if ceiling <= 0 {
				ceilStr = "--"
			}

			fmt.Printf("%-5d %-7.1f %-7.1f %-6.1f %-7s %-5.2f %-5s %-6s %-5.0f %-5.0f %-7.1f %-6.1f %-5s %-10s %-6s %s\n",
				tick.Tick, runTime, depth, vel, gasStr, state.PPO2, ndlStr,
				ceilStr, state.TTSMin, state.CNSPct,
				state.WingGasL, state.BuoyancyKg, narcStr, state.Status, rateStr, phase)
			lastPrint = tick.Tick

			// Print events on the same tick
			for _, de := range tick.Events {
				for _, ev := range de.Events {
					if ev.Severity == protocol.SeverityDanger || ev.Severity == protocol.SeverityCritical {
						fmt.Printf("     !! [%s] %s\n", ev.Severity, ev.Description)
					}
				}
			}
		}

		// Send commands
		if cmd != nil {
			send(ctx, ws, protocol.TypeCommand, protocol.CommandMsg{Action: *cmd})
		}
		if math.Abs(newWing-currentWing) > 0.01 {
			send(ctx, ws, protocol.TypeSetRate, protocol.SetRateMsg{Rate: newWing})
			currentWing = newWing
		}
	}
}

// velControl returns a proportional wing rate in [-1, +1] to reach the target velocity.
// vel and targetMMin are in m/min (positive = descending, negative = ascending).
// When too fast: positive error → inflate → slow descent / slow ascent.
// When too slow: negative error → deflate → speed up descent / speed up ascent.
func velControl(vel, targetMMin float64) float64 {
	err := vel - targetMMin
	return clamp(err*velGain, -1, 1)
}

// depthControl returns a rate-limited proportional wing rate to hold the target depth.
// Uses cascaded control: outer loop maps depth error to target velocity,
// inner loop uses velControl to reach that velocity.
// Output is clamped to ±depthMaxRate to prevent wing gas dump oscillation.
func depthControl(depth, target, velMMin float64) float64 {
	depthErr := depth - target // positive = too deep, need to ascend
	targetVel := -depthErr * depthGain
	targetVel = clamp(targetVel, -10, 10)
	rate := velControl(velMMin, targetVel)
	return clamp(rate, -depthMaxRate, depthMaxRate)
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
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
