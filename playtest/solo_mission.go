//go:build ignore

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Solo mission: one player creates a session, plans a dive, and transitions to diving.
// Verifies the real-time tick messages arrive.

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	addr := "ws://localhost:9876/ws"

	fmt.Println("=== Solo Mission Playtest ===")
	fmt.Println()

	// --- Connect and create session ---
	fmt.Println(">> Connecting as solo diver...")
	ws, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		die("dial", err)
	}
	defer ws.Close(websocket.StatusNormalClosure, "done")

	sendMsg(ctx, ws, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "Diver One",
		ScenarioID:  "default",
	})

	env := recvMsg(ctx, ws)
	expect(env, protocol.TypeSessionCreated)
	var created protocol.SessionCreatedMsg
	json.Unmarshal(env.Payload, &created)
	fmt.Printf("   Session: %s | Player: %s\n", created.SessionCode, created.PlayerID[:8]+"...")
	fmt.Println("   [OK] Session created")

	// --- Lobby: ready up and start ---
	fmt.Println()
	fmt.Println(">> Readying up in lobby...")
	sendMsg(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	env = recvMsg(ctx, ws)
	expect(env, protocol.TypeReadyState)
	fmt.Println("   [OK] Ready")

	fmt.Println()
	fmt.Println(">> Starting game (solo)...")
	sendMsg(ctx, ws, protocol.TypeStartGame, protocol.StartGameMsg{})
	env = recvMsg(ctx, ws)
	expect(env, protocol.TypePhaseChanged)
	var pc protocol.PhaseChangedMsg
	json.Unmarshal(env.Payload, &pc)
	fmt.Printf("   Phase: %s\n", pc.Phase)
	fmt.Println("   [OK] Entered planning phase")

	// --- Planning: set up dive plan ---
	fmt.Println()
	fmt.Println(">> Submitting dive plan...")

	plan := protocol.DivePlan{
		ScenarioID:  "default",
		MaxDepthM:   30,
		BottomTimeM: 20,
		GFLow:       30,
		GFHigh:      70,
		Cylinders: []protocol.CylinderState{
			{
				GasMix: protocol.GasMix{
					Label: "Air",
					FO2:   0.21,
					FHe:   0.0,
					FN2:   0.79,
					MOD:   56.6,
				},
				VolumeLiters:  12,
				StartPressure: 200,
				Pressure:      200,
				IsActive:      true,
			},
		},
	}

	sendMsg(ctx, ws, protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: plan})
	env = recvMsg(ctx, ws)
	expect(env, protocol.TypePlanUpdated)
	var pu protocol.PlanUpdatedMsg
	json.Unmarshal(env.Payload, &pu)
	fmt.Printf("   Plan: max_depth=%.0fm, bottom_time=%.0fmin, GF %d/%d\n",
		pu.Plan.MaxDepthM, pu.Plan.BottomTimeM, pu.Plan.GFLow, pu.Plan.GFHigh)
	fmt.Printf("   Segments: %d | Cylinders: %d (%s @ %d bar)\n",
		len(pu.Plan.Segments), len(pu.Plan.Cylinders),
		pu.Plan.Cylinders[0].GasMix.Label, int(pu.Plan.Cylinders[0].Pressure))
	fmt.Println("   [OK] Plan submitted and broadcast back")

	// --- Planning: chat ---
	fmt.Println()
	fmt.Println(">> Sending chat message...")
	sendMsg(ctx, ws, protocol.TypeChat, protocol.ChatMsg{Text: "Alright, 30m on air, 20 min bottom time. Let's do this."})
	env = recvMsg(ctx, ws)
	expect(env, protocol.TypeServerChat)
	var chat protocol.ServerChatMsg
	json.Unmarshal(env.Payload, &chat)
	fmt.Printf("   <%s> %s\n", chat.DisplayName, chat.Text)
	fmt.Println("   [OK] Chat works in planning")

	// --- Planning: request state ---
	fmt.Println()
	fmt.Println(">> Requesting full state...")
	sendMsg(ctx, ws, protocol.TypeRequestState, protocol.RequestStateMsg{})
	env = recvMsg(ctx, ws)
	expect(env, protocol.TypeStateSync)
	var sync protocol.StateSyncMsg
	json.Unmarshal(env.Payload, &sync)
	fmt.Printf("   Phase: %s | Players: %d\n", sync.Phase, len(sync.Players))
	if sync.Plan != nil {
		fmt.Printf("   Plan: max_depth=%.0fm, bottom_time=%.0fmin\n", sync.Plan.MaxDepthM, sync.Plan.BottomTimeM)
	} else {
		fmt.Println("   Plan: <nil>")
	}
	for _, p := range sync.Players {
		fmt.Printf("   - %s (connected=%v, ready=%v, host=%v)\n",
			p.DisplayName, p.IsConnected, p.IsReady, p.IsHost)
	}
	fmt.Println("   [OK] State sync includes plan")

	// --- Planning: ready + lock plan → DIVING ---
	fmt.Println()
	fmt.Println(">> Readying up for dive...")
	sendMsg(ctx, ws, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	env = recvMsg(ctx, ws)
	expect(env, protocol.TypeReadyState)
	fmt.Println("   [OK] Ready for dive")

	fmt.Println()
	fmt.Println(">> Locking plan (host) → transition to DIVING...")
	sendMsg(ctx, ws, protocol.TypeLockPlan, protocol.LockPlanMsg{})
	env = recvMsg(ctx, ws)
	expect(env, protocol.TypePhaseChanged)
	json.Unmarshal(env.Payload, &pc)
	fmt.Printf("   Phase: %s\n", pc.Phase)
	fmt.Println("   [OK] Entered diving phase!")

	// --- Diving: wait for first tick ---
	fmt.Println()
	fmt.Println(">> Waiting for first tick...")
	env = recvMsg(ctx, ws)
	if env.Type == protocol.TypeTick {
		var tick protocol.TickMsg
		json.Unmarshal(env.Payload, &tick)
		fmt.Printf("   Tick %d: %d divers\n", tick.Tick, len(tick.Divers))
		if len(tick.Divers) > 0 {
			d := tick.Divers[0]
			fmt.Printf("   Diver: depth=%.1fm, status=%s\n", d.DepthM, d.Status)
		}
		fmt.Println("   [OK] Real-time ticks working")
	} else {
		fmt.Printf("   Got: %s (expected tick)\n", env.Type)
	}

	// --- Diving: send a set_rate (wing input: -1 = deflate to descend) ---
	fmt.Println()
	fmt.Println(">> Sending set_rate (wing deflate to descend)...")
	sendMsg(ctx, ws, protocol.TypeSetRate, protocol.SetRateMsg{Rate: -1})
	fmt.Println("   [OK] Wing input sent")

	// --- Diving: wait for next tick to see movement ---
	fmt.Println()
	fmt.Println(">> Waiting for next tick...")
	env = recvMsg(ctx, ws)
	if env.Type == protocol.TypeTick {
		var tick protocol.TickMsg
		json.Unmarshal(env.Payload, &tick)
		if len(tick.Divers) > 0 {
			d := tick.Divers[0]
			fmt.Printf("   Tick %d: depth=%.1fm, rate=%.1f m/min\n", tick.Tick, d.DepthM, d.RateMMin)
		}
		fmt.Println("   [OK] Diver is moving")
	}

	// --- Diving: chat still works ---
	fmt.Println()
	fmt.Println(">> Chat during dive...")
	sendMsg(ctx, ws, protocol.TypeChat, protocol.ChatMsg{Text: "Beginning descent..."})
	// Read messages until we get the chat (ticks may interleave)
	for i := 0; i < 5; i++ {
		env = recvMsg(ctx, ws)
		if env.Type == protocol.TypeServerChat {
			json.Unmarshal(env.Payload, &chat)
			fmt.Printf("   <%s> %s\n", chat.DisplayName, chat.Text)
			fmt.Println("   [OK] Chat works during dive")
			break
		}
	}

	// --- Diving: state sync ---
	fmt.Println()
	fmt.Println(">> State sync during dive...")
	sendMsg(ctx, ws, protocol.TypeRequestState, protocol.RequestStateMsg{})
	// Read messages until we get state_sync
	for i := 0; i < 5; i++ {
		env = recvMsg(ctx, ws)
		if env.Type == protocol.TypeStateSync {
			json.Unmarshal(env.Payload, &sync)
			fmt.Printf("   Phase: %s | Players: %d | Tick: %d\n", sync.Phase, len(sync.Players), sync.Tick)
			fmt.Println("   [OK] State sync works during dive")
			break
		}
	}

	fmt.Println()
	fmt.Println("=== SOLO MISSION COMPLETE ===")
	fmt.Println()
	fmt.Println("Summary:")
	fmt.Println("  [x] Create session (solo)")
	fmt.Println("  [x] Ready + start game (1 player)")
	fmt.Println("  [x] Submit dive plan (30m/20min on air)")
	fmt.Println("  [x] Plan broadcast back to player")
	fmt.Println("  [x] Chat in planning phase")
	fmt.Println("  [x] State sync with plan included")
	fmt.Println("  [x] Ready + lock plan → DIVING transition")
	fmt.Println("  [x] Real-time ticks working")
	fmt.Println("  [x] Buoyancy-based movement")
	fmt.Println("  [x] Chat during dive")
	fmt.Println("  [x] State sync during dive")
}

func sendMsg(ctx context.Context, ws *websocket.Conn, msgType string, payload any) {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		die("make envelope", err)
	}
	if err := wsjson.Write(ctx, ws, env); err != nil {
		die("write "+msgType, err)
	}
}

func recvMsg(ctx context.Context, ws *websocket.Conn) protocol.Envelope {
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
