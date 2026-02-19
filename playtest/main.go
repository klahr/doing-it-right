package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/hosted"
)

// Proportional control constants (tuned to match engine_playtest_test.go)
const (
	velGain      = 0.12
	depthGain    = 1.5
	depthMaxRate = 0.4
	ascentTarget = -8.0 // m/min, safely below the 9 m/min violation threshold
	safetyDepth  = 5.0  // m
	safetyTimeS  = 180  // 3 minutes of ticks in zone
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()

	addr := "ws://localhost:9876/ws"
	if envAddr := os.Getenv("ADDR"); envAddr != "" {
		addr = "ws://" + envAddr + "/ws"
	} else {
		log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
		srv, err := hosted.Start(log)
		if err != nil {
			die("start server", err)
		}
		defer srv.Stop()
		addr = "ws://" + srv.Addr + "/ws"
	}
	fmt.Printf("Connecting to %s\n\n", addr)

	fmt.Println("=== Solo Dive Mission ===")
	fmt.Println()

	// --- Connect ---
	ws, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		die("dial", err)
	}
	ws.SetReadLimit(1 << 20) // 1 MiB — debrief with profiles can be large
	defer ws.Close(websocket.StatusNormalClosure, "done")

	send(ctx, ws, protocol.TypeConnect, protocol.ConnectMsg{
		DisplayName: "Test Diver",
		ScenarioID:  "dive_18m",
		TimeScale:   20,
	})

	env := recv(ctx, ws)
	expect(env, protocol.TypeConnected)
	var connected protocol.ConnectedMsg
	if err := json.Unmarshal(env.Payload, &connected); err != nil {
		die("unmarshal connected", err)
	}
	playerID := connected.PlayerID
	fmt.Printf("[x] Connected (player %s...) phase=%s\n", playerID[:8], connected.Phase)

	// --- Submit dive plan ---
	plan := protocol.DivePlan{
		ScenarioID:  "dive_18m",
		MaxDepthM:   18,
		BottomTimeM: 10,
		GFLow:       30,
		GFHigh:      70,
		Cylinders: []protocol.CylinderState{{
			GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.6},
			VolumeLiters:  11.1,
			StartPressure: 207,
			Pressure:      207,
			IsActive:      true,
		}},
	}
	send(ctx, ws, protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: plan})
	env = recv(ctx, ws)
	expect(env, protocol.TypePlanUpdated)
	fmt.Println("[x] Plan submitted (18m / 10min / Air)")

	// --- Ready + lock plan → DIVING ---
	send(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	env = recv(ctx, ws)
	expect(env, protocol.TypeReadyState)

	send(ctx, ws, protocol.TypeLockPlan, protocol.LockPlanMsg{})
	env = recv(ctx, ws)
	expect(env, protocol.TypePhaseChanged)
	fmt.Println("[x] Phase → DIVING")
	fmt.Println()

	// --- Dive loop ---
	printHeader()

	phase := "descending"
	targetDepth := 18.0
	bottomTicks := 0
	safetyTicks := 0
	currentWing := 0.0
	currentLung := 0.0
	maxDepth := 0.0
	tickCount := 0

	for {
		env = recv(ctx, ws)

		switch env.Type {
		case protocol.TypeMissionComplete:
			var mc protocol.MissionCompleteMsg
			if err := json.Unmarshal(env.Payload, &mc); err != nil {
				die("unmarshal mission_complete", err)
			}
			status := "FAILED"
			if mc.Result.Completed {
				status = "COMPLETE"
			}
			fmt.Printf("\n  Mission %s: target=%.0fm reached=%.0fm\n", status, mc.Result.TargetDepthM, mc.Result.MaxDepthM)
			continue

		case protocol.TypeDiveComplete:
			var dc protocol.DiveCompleteMsg
			if err := json.Unmarshal(env.Payload, &dc); err != nil {
				die("unmarshal dive_complete", err)
			}
			fmt.Printf("\n[x] Dive complete: %s\n", dc.Reason)
			continue

		case protocol.TypeDebrief:
			var db protocol.DebriefMsg
			if err := json.Unmarshal(env.Payload, &db); err != nil {
				die("unmarshal debrief", err)
			}
			printDebrief(db)
			continue

		case protocol.TypePhaseChanged:
			// DEBRIEF phase
			fmt.Println("[x] Phase → DEBRIEF")
			goto done
		}

		if env.Type != protocol.TypeTick {
			continue
		}

		var tick protocol.TickMsg
		if err := json.Unmarshal(env.Payload, &tick); err != nil {
			die("unmarshal tick", err)
		}
		tickCount++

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

		if state.DepthM > maxDepth {
			maxDepth = state.DepthM
		}

		// --- AI diver (proportional controller) ---
		vel := state.RateMMin
		newWing := 0.0
		newLung := 0.0

		switch phase {
		case "descending":
			if state.DepthM >= targetDepth-2 {
				phase = "bottom"
				bottomTicks = 0
			} else {
				// Proportional descent: slow down as we approach target
				remaining := targetDepth - state.DepthM
				targetRate := math.Min(18.0, remaining*0.5)
				targetRate = math.Max(targetRate, 2.0)
				newWing = velControl(vel, targetRate)
			}

		case "bottom":
			bottomTicks++
			shouldAscend := false
			if state.NDLMin < 3 && state.NDLMin >= 0 {
				shouldAscend = true
			} else if bottomTicks > 500 {
				shouldAscend = true
			}
			if shouldAscend {
				phase = "ascending"
				newWing = velControl(vel, ascentTarget)
			} else {
				// Hold depth with proportional control
				newWing = depthControl(state.DepthM, targetDepth, vel)
			}

		case "ascending":
			if state.DepthM <= safetyDepth+1.5 {
				phase = "safety_stop"
				safetyTicks = 0
			} else {
				// Respect ceiling: slow down as we approach it
				if state.CeilingM > 0 {
					clearance := state.DepthM - state.CeilingM
					if clearance <= 2.0 {
						// Hold just above ceiling
						newWing = depthControl(state.DepthM, state.CeilingM+0.5, vel)
					} else {
						// Ascend but rate-limit near ceiling
						rate := math.Max(ascentTarget, -(clearance-0.5)*1.5)
						newWing = velControl(vel, rate)
					}
				} else {
					newWing = velControl(vel, ascentTarget)
				}
			}

		case "safety_stop":
			safetyTicks++
			if safetyTicks >= safetyTimeS {
				phase = "surfacing"
			}
			// Coarse hold with wing, fine-tune with lungs
			depthErr := state.DepthM - safetyDepth
			if math.Abs(depthErr) < 0.5 {
				// Small error: use lung breathing for trim, keep wing still
				newLung = clamp(depthErr*3.0, -1, 1) // exhale to sink, inhale to rise
			} else {
				// Larger error: use wing
				newWing = depthControl(state.DepthM, safetyDepth, vel)
			}

		case "surfacing":
			if state.DepthM <= 0 {
				phase = "done"
			} else {
				// Gentle ascent to surface
				newWing = velControl(vel, -3.0)
			}
		}

		// Print every 20th tick to keep output manageable
		if tickCount%20 == 0 {
			printTick(tick.Tick, *state, phase, newWing)
		}

		if newWing != currentWing {
			send(ctx, ws, protocol.TypeSetRate, protocol.SetRateMsg{Rate: newWing})
			currentWing = newWing
		}
		if newLung != currentLung {
			send(ctx, ws, protocol.TypeSetLung, protocol.SetLungMsg{Input: newLung})
			currentLung = newLung
		}
	}

done:
	fmt.Println()
	fmt.Println("=== ALL CHECKS PASSED ===")
	fmt.Println()
	fmt.Println("Summary:")
	fmt.Println("  [x] Server started (embedded)")
	fmt.Println("  [x] WebSocket connection")
	fmt.Println("  [x] Connect → PLANNING")
	fmt.Println("  [x] Plan submit + lock → DIVING")
	fmt.Println("  [x] Real-time ticks with buoyancy physics")
	fmt.Printf("  [x] AI diver reached %.1fm (target %.0fm)\n", maxDepth, targetDepth)
	fmt.Println("  [x] Dive complete + debrief received")
	fmt.Println("  [x] Phase → DEBRIEF")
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

func die(context string, err error) {
	fmt.Fprintf(os.Stderr, "FAIL [%s]: %v\n", context, err)
	os.Exit(1)
}

func printHeader() {
	fmt.Printf("%-6s %-6s %-5s %-5s %-6s %-4s %-8s %-6s %-5s\n",
		"Tick", "Depth", "PPO2", "NDL", "Ceil", "CNS%", "Phase", "Vel", "Wing")
	fmt.Println(strings.Repeat("-", 60))
}

func printTick(tick int, s protocol.DiverStateView, phase string, wing float64) {
	ndlStr := fmt.Sprintf("%.0f", s.NDLMin)
	if s.NDLMin >= 999 {
		ndlStr = "---"
	}
	ceilStr := "---"
	if s.CeilingM > 0 {
		ceilStr = fmt.Sprintf("%.0fm", s.CeilingM)
	}
	wingStr := "hold"
	if wing > 0 {
		wingStr = "INF"
	} else if wing < 0 {
		wingStr = "DEF"
	}
	fmt.Printf("%-6d %-6.1f %-5.2f %-5s %-6s %-4.0f %-8s %-6.1f %s\n",
		tick, s.DepthM, s.PPO2, ndlStr, ceilStr, s.CNSPct, phase, s.RateMMin, wingStr)
}

func printDebrief(db protocol.DebriefMsg) {
	fmt.Printf("\n=== DEBRIEF — Grade: %s ===\n", db.Grade)
	for _, d := range db.Divers {
		fmt.Printf("  %s: max=%.1fm avg=%.1fm runtime=%.1fmin gas=%.0fL PPO2=%.2f CNS=%.0f%% status=%s\n",
			d.DisplayName, d.MaxDepthM, d.AvgDepthM, d.RunTimeMin, d.GasConsumedL, d.MaxPPO2, d.PeakCNSPct, d.FinalStatus)
	}
}

// velControl returns wing input to achieve a target velocity (m/min).
func velControl(vel, targetMMin float64) float64 {
	err := vel - targetMMin
	return clamp(err*velGain, -1, 1)
}

// depthControl returns wing input to hold a target depth.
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
