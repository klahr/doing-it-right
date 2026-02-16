//go:build playtest

package sim_test

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim"
)

// Proportional control constants — must match playtest/test_100m_trimix.go
const (
	velGain          = 0.12
	depthGain        = 1.5
	depthMaxRate     = 0.4
	ceilingApproachM = 6.0
	ascentTargetMMin = -8.0 // target below 9 m/min safe rate to allow for proportional overshoot
	descentMaxMMin   = 18.0
)

// TestTrimix100m runs a full 100m trimix dive directly against the engine.
// No WebSocket, no ticker — just raw engine ticks with autopilot logic.
// Runs in <1 second regardless of sim duration.
func TestTrimix100m(t *testing.T) {
	const (
		targetDepth   = 100.0
		brakeDepth    = 65.0
		bottomTimeMin = 2.0
		ean50SwitchM  = 21.0   // EAN50 MOD=22m
		o2SwitchM     = 5.5    // O2 MOD=6m
		printInterval = 6000   // ~5 min of sim time
		maxTicks      = 300000 // safety limit (~250 min)
	)

	// Build cylinders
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

	scenario := &protocol.Scenario{
		ID:           "dive_100m",
		Name:         "Deep Dive",
		TargetDepthM: 100,
		MaxDepthM:    120,
		BottomType:   "wall",
		VisibilityM:  15,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 24},
			{DepthM: 100, TemperatureC: 10},
		},
	}

	players := []protocol.PlayerInfo{
		{ID: "player1", DisplayName: "TrimixDiver"},
	}
	engine := sim.NewEngine(&plan, scenario, 1, players)

	// Autopilot state
	phase := "freefall"
	bottomStartMin := 0.0
	activeGas := 0
	switchedEAN50 := false
	switchedO2 := false

	fmt.Printf("%-6s %-7s %-7s %-6s %-7s %-5s %-5s %-6s %-5s %-5s %-7s %-6s  %s\n",
		"Tick", "Time", "Depth", "Vel", "Gas", "PPO2", "NDL", "Ceil", "TTS", "CNS%", "WingL", "Buoy", "Phase")
	fmt.Println(strings.Repeat("-", 110))

	for tick := 0; tick < maxTicks; tick++ {
		// Read raw diver state directly (cheap — no NDL/TTS calculations)
		d := engine.Divers[0]
		depth := d.DepthM
		vel := d.RateMMin
		runTime := d.RunTimeMin
		ceiling := 0.0
		if d.DecoModel != nil {
			ceiling = d.DecoModel.Ceiling()
		}

		newWing := 0.0
		var cmd *protocol.Action

		switch phase {
		case "freefall":
			if depth >= brakeDepth {
				phase = "braking"
				t.Logf("Braking at %.1fm (vel=%.1f m/min, %.1f min)", depth, vel, runTime)
				newWing = velControl(vel, descentMaxMMin)
			} else {
				newWing = -1
			}

		case "braking":
			if depth >= targetDepth-2.0 {
				phase = "bottom"
				bottomStartMin = runTime
				t.Logf("Reached bottom at %.1fm after %.1f min (vel=%.1f m/min)", depth, runTime, vel)
				newWing = depthControl(depth, targetDepth, vel)
			} else {
				remaining := targetDepth - depth
				targetRate := math.Min(descentMaxMMin, remaining*0.5)
				targetRate = math.Max(targetRate, 2.0)
				newWing = velControl(vel, targetRate)
			}

		case "bottom":
			bottomTime := runTime - bottomStartMin
			if bottomTime >= bottomTimeMin || depth > targetDepth+10.0 {
				phase = "ascending"
				t.Logf("Leaving bottom at %.1fm after %.1f min bottom (%.1f total, CNS=%.0f%%)",
					depth, bottomTime, runTime, d.Physio.CNSPct)
				newWing = velControl(vel, ascentTargetMMin)
			} else {
				newWing = depthControl(depth, targetDepth, vel)
			}

		case "ascending":
			if !switchedEAN50 && depth <= ean50SwitchM && activeGas == 0 {
				switchedEAN50 = true
				activeGas = 1
				cmd = &protocol.Action{Type: protocol.ActionSwitchGas, GasIndex: 1}
				t.Logf("Gas switch to EAN50 at %.1fm (%.1f min)", depth, runTime)
			}
			if !switchedO2 && depth <= o2SwitchM && activeGas == 1 {
				switchedO2 = true
				activeGas = 2
				cmd = &protocol.Action{Type: protocol.ActionSwitchGas, GasIndex: 2}
				t.Logf("Gas switch to O2 at %.1fm (%.1f min)", depth, runTime)
			}

			if depth <= 0.3 {
				phase = "surfaced"
				t.Logf("Surfaced at %.1f min", runTime)
				newWing = 0
			} else if ceiling > 0 {
				clearance := depth - ceiling
				if clearance <= 2.0 {
					newWing = depthControl(depth, ceiling+0.5, vel)
				} else if clearance <= ceilingApproachM {
					targetRate := -(clearance - 0.5) * 1.5
					targetRate = clamp(targetRate, ascentTargetMMin, -1.5)
					newWing = velControl(vel, targetRate)
				} else {
					newWing = velControl(vel, ascentTargetMMin)
				}
			} else {
				newWing = velControl(vel, ascentTargetMMin)
			}

		case "surfaced":
			newWing = 0
		}

		// Apply inputs
		engine.SetWingInput("player1", newWing)
		if cmd != nil {
			engine.QueueCommand("player1", *cmd)
		}

		// Tick the engine (Step = no view computation)
		engine.Step()

		// Print periodically (use full view only for display)
		if tick%printInterval == 0 && tick > 0 {
			views := engine.AllDiverViews()
			state := views[0]
			gasStr := "?"
			if state.ActiveGas < len(state.Cylinders) {
				gasStr = state.Cylinders[state.ActiveGas].GasMix.Label
			}
			ndlStr := fmt.Sprintf("%.0f", state.NDLMin)
			if state.NDLMin >= 999 {
				ndlStr = "---"
			}
			ceilStr := fmt.Sprintf("%.0f", ceiling)
			if ceiling <= 0 {
				ceilStr = "--"
			}
			fmt.Printf("%-6d %-7.1f %-7.1f %-6.1f %-7s %-5.2f %-5s %-6s %-5.0f %-5.0f %-7.1f %-6.1f  %s\n",
				tick, runTime, depth, vel, gasStr, state.PPO2, ndlStr,
				ceilStr, state.TTSMin, state.CNSPct,
				state.WingGasL, state.BuoyancyKg, phase)
		}

		if engine.IsComplete() {
			t.Logf("Dive complete: %s (tick %d, %.1f min)", engine.CompletionReason(), tick, runTime)
			break
		}
	}

	// Results
	d := engine.Divers[0]
	avgDepth := 0.0
	if d.DepthCount > 0 {
		avgDepth = d.DepthSum / float64(d.DepthCount)
	}

	fmt.Println()
	fmt.Println("=== RESULTS ===")
	fmt.Printf("Max depth: %.1fm | Avg depth: %.1fm | Run time: %.1f min\n",
		d.MaxDepthM, avgDepth, d.RunTimeMin)
	fmt.Printf("Gas consumed: %.0fL | Max PPO2: %.2f | Max END: %.0fm\n",
		d.GasConsumed, d.MaxPPO2, d.MaxENDM)
	fmt.Printf("Peak CNS: %.0f%% | Peak stress: %.0f%% | Ascent violations: %d\n",
		d.Physio.CNSPct, d.Physio.StressPct, d.AscentViolations)
	fmt.Printf("Max ascent: %.1f m/min | Max descent: %.1f m/min\n",
		d.MaxAscentMMin, d.MaxDescentMMin)
	fmt.Printf("Status: %s\n", d.Status)

	// Assertions
	if d.Status != protocol.StatusSurfaced {
		t.Errorf("diver status = %s, want surfaced", d.Status)
	}
	if d.MaxDepthM < 98.0 {
		t.Errorf("max depth = %.1f, want >= 98", d.MaxDepthM)
	}
	if d.AscentViolations > 500 {
		t.Errorf("ascent violations = %d, want <= 500", d.AscentViolations)
	}
}

func velControl(vel, targetMMin float64) float64 {
	err := vel - targetMMin
	return clamp(err*velGain, -1, 1)
}

func depthControl(depth, target, velMMin float64) float64 {
	depthErr := depth - target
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

var _ = math.Abs
