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

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	addr := "ws://localhost:9876/ws"

	fmt.Println("=== Doing It Right — Playtest ===")
	fmt.Println()

	// ========== Single-player test ==========
	fmt.Println("--- Single Player Test ---")
	fmt.Println()

	fmt.Println(">> Solo player creating session...")
	wsSolo, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		fatal("dial solo", err)
	}
	defer wsSolo.Close(websocket.StatusNormalClosure, "done")

	send(ctx, wsSolo, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "Solo",
		ScenarioID:  "default",
	})

	envSolo := recv(ctx, wsSolo)
	if envSolo.Type != protocol.TypeSessionCreated {
		fatal("solo: expected session_created", fmt.Errorf("got %s", envSolo.Type))
	}
	var soloCreated protocol.SessionCreatedMsg
	json.Unmarshal(envSolo.Payload, &soloCreated)
	fmt.Printf("   Session created! Code: %s\n", soloCreated.SessionCode)

	fmt.Println(">> Solo toggles ready...")
	send(ctx, wsSolo, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	envSolo = recv(ctx, wsSolo)
	checkReady(envSolo, "Solo ready")

	fmt.Println(">> Solo starts game...")
	send(ctx, wsSolo, protocol.TypeStartGame, protocol.StartGameMsg{})
	envSolo = recv(ctx, wsSolo)
	if envSolo.Type != protocol.TypePhaseChanged {
		fatal("solo: expected phase_changed", fmt.Errorf("got %s: %s", envSolo.Type, string(envSolo.Payload)))
	}
	var soloPC protocol.PhaseChangedMsg
	json.Unmarshal(envSolo.Payload, &soloPC)
	fmt.Printf("   Phase changed to: %s\n", soloPC.Phase)

	fmt.Println(">> Solo requests state...")
	send(ctx, wsSolo, protocol.TypeRequestState, protocol.RequestStateMsg{})
	envSolo = recv(ctx, wsSolo)
	if envSolo.Type != protocol.TypeStateSync {
		fatal("solo: expected state_sync", fmt.Errorf("got %s", envSolo.Type))
	}
	var soloSync protocol.StateSyncMsg
	json.Unmarshal(envSolo.Payload, &soloSync)
	fmt.Printf("   State: phase=%s, players=%d\n", soloSync.Phase, len(soloSync.Players))

	wsSolo.Close(websocket.StatusNormalClosure, "done")
	fmt.Println("   [x] Single player: create, ready, start game — OK")
	fmt.Println()

	// ========== Two-player test ==========
	fmt.Println("--- Two Player Test ---")
	fmt.Println()

	// --- Player 1: Host creates session ---
	fmt.Println(">> Player 1 (Alice) connecting...")
	ws1, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		fatal("dial p1", err)
	}
	defer ws1.Close(websocket.StatusNormalClosure, "done")

	send(ctx, ws1, protocol.TypeCreateSession, protocol.CreateSessionMsg{
		DisplayName: "Alice",
		ScenarioID:  "default",
	})

	env1 := recv(ctx, ws1)
	if env1.Type != protocol.TypeSessionCreated {
		fatal("expected session_created", fmt.Errorf("got %s", env1.Type))
	}
	var created protocol.SessionCreatedMsg
	json.Unmarshal(env1.Payload, &created)
	fmt.Printf("   Session created! Code: %s, PlayerID: %s\n", created.SessionCode, created.PlayerID[:8]+"...")
	fmt.Printf("   Reconnect token: %s...\n", created.ReconnectToken[:16])

	// --- Player 2: Joins session ---
	fmt.Println()
	fmt.Println(">> Player 2 (Bob) connecting...")
	ws2, _, err := websocket.Dial(ctx, addr, nil)
	if err != nil {
		fatal("dial p2", err)
	}
	defer ws2.Close(websocket.StatusNormalClosure, "done")

	send(ctx, ws2, protocol.TypeJoinSession, protocol.JoinSessionMsg{
		SessionCode: created.SessionCode,
		DisplayName: "Bob",
	})

	env2 := recv(ctx, ws2)
	if env2.Type != protocol.TypeSessionJoined {
		fatal("expected session_joined", fmt.Errorf("got %s: %s", env2.Type, string(env2.Payload)))
	}
	var joined protocol.SessionJoinedMsg
	json.Unmarshal(env2.Payload, &joined)
	fmt.Printf("   Joined session %s! Phase: %s\n", joined.SessionCode, joined.Phase)
	fmt.Printf("   Players in session: %d\n", len(joined.Players))
	for _, p := range joined.Players {
		ready := "not ready"
		if p.IsReady {
			ready = "ready"
		}
		host := ""
		if p.IsHost {
			host = " (host)"
		}
		fmt.Printf("     - %s%s [%s]\n", p.DisplayName, host, ready)
	}

	// Player 1 should receive player_joined notification
	env1 = recv(ctx, ws1)
	if env1.Type != protocol.TypePlayerJoined {
		fatal("expected player_joined for p1", fmt.Errorf("got %s", env1.Type))
	}
	var pj protocol.PlayerJoinedMsg
	json.Unmarshal(env1.Payload, &pj)
	fmt.Printf("\n   Alice sees: %s joined!\n", pj.Player.DisplayName)

	// --- Both players toggle ready ---
	fmt.Println()
	fmt.Println(">> Alice toggles ready...")
	send(ctx, ws1, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	// Alice gets her own ready broadcast
	env1 = recv(ctx, ws1)
	checkReady(env1, "Alice's view")
	// Bob gets Alice's ready broadcast
	env2 = recv(ctx, ws2)
	checkReady(env2, "Bob's view of Alice")

	fmt.Println(">> Bob toggles ready...")
	send(ctx, ws2, protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
	// Alice gets Bob's ready broadcast
	env1 = recv(ctx, ws1)
	checkReady(env1, "Alice's view of Bob")
	// Bob gets his own ready broadcast
	env2 = recv(ctx, ws2)
	checkReady(env2, "Bob's view")

	// --- Host starts game ---
	fmt.Println()
	fmt.Println(">> Alice (host) starts game...")
	send(ctx, ws1, protocol.TypeStartGame, protocol.StartGameMsg{})

	// Both should get phase_changed → PLANNING
	env1 = recv(ctx, ws1)
	if env1.Type != protocol.TypePhaseChanged {
		fatal("expected phase_changed for p1", fmt.Errorf("got %s: %s", env1.Type, string(env1.Payload)))
	}
	var pc protocol.PhaseChangedMsg
	json.Unmarshal(env1.Payload, &pc)
	fmt.Printf("   Alice sees phase change: %s\n", pc.Phase)

	env2 = recv(ctx, ws2)
	if env2.Type != protocol.TypePhaseChanged {
		fatal("expected phase_changed for p2", fmt.Errorf("got %s", env2.Type))
	}
	json.Unmarshal(env2.Payload, &pc)
	fmt.Printf("   Bob sees phase change: %s\n", pc.Phase)

	// --- Test chat in planning phase ---
	fmt.Println()
	fmt.Println(">> Alice sends chat...")
	send(ctx, ws1, protocol.TypeChat, protocol.ChatMsg{Text: "Ready to plan the dive?"})

	env1 = recv(ctx, ws1)
	env2 = recv(ctx, ws2)
	if env1.Type != protocol.TypeServerChat {
		fatal("expected server_chat", fmt.Errorf("got %s", env1.Type))
	}
	var chat protocol.ServerChatMsg
	json.Unmarshal(env2.Payload, &chat)
	fmt.Printf("   Bob sees: <%s> %s\n", chat.DisplayName, chat.Text)

	// --- Test state request ---
	fmt.Println()
	fmt.Println(">> Bob requests full state...")
	send(ctx, ws2, protocol.TypeRequestState, protocol.RequestStateMsg{})
	env2 = recv(ctx, ws2)
	if env2.Type != protocol.TypeStateSync {
		fatal("expected state_sync", fmt.Errorf("got %s", env2.Type))
	}
	var sync protocol.StateSyncMsg
	json.Unmarshal(env2.Payload, &sync)
	fmt.Printf("   State sync: phase=%s, players=%d\n", sync.Phase, len(sync.Players))
	for _, p := range sync.Players {
		fmt.Printf("     - %s (connected=%v, ready=%v)\n", p.DisplayName, p.IsConnected, p.IsReady)
	}

	// --- Test error: non-host tries to lock plan ---
	fmt.Println()
	fmt.Println(">> Bob (non-host) tries to lock plan...")
	send(ctx, ws2, protocol.TypeLockPlan, protocol.LockPlanMsg{})
	env2 = recv(ctx, ws2)
	if env2.Type != protocol.TypeError {
		fatal("expected error", fmt.Errorf("got %s", env2.Type))
	}
	var errMsg protocol.ErrorMsg
	json.Unmarshal(env2.Payload, &errMsg)
	fmt.Printf("   Error (expected): %s — %s\n", errMsg.Code, errMsg.Message)

	// --- Reconnect test ---
	fmt.Println()
	fmt.Println(">> Bob disconnects...")
	ws2.Close(websocket.StatusNormalClosure, "disconnect")

	// Alice should see player_left
	env1 = recv(ctx, ws1)
	if env1.Type != protocol.TypePlayerLeft {
		fatal("expected player_left", fmt.Errorf("got %s", env1.Type))
	}
	var pl protocol.PlayerLeftMsg
	json.Unmarshal(env1.Payload, &pl)
	fmt.Printf("   Alice sees: %s left\n", pl.DisplayName)

	// Bob reconnects
	fmt.Println(">> Bob reconnects with token...")
	ws2, _, err = websocket.Dial(ctx, addr, nil)
	if err != nil {
		fatal("dial p2 reconnect", err)
	}
	defer ws2.Close(websocket.StatusNormalClosure, "done")

	send(ctx, ws2, protocol.TypeReconnect, protocol.ReconnectMsg{
		SessionCode:    created.SessionCode,
		ReconnectToken: joined.ReconnectToken,
	})

	env2 = recv(ctx, ws2)
	if env2.Type != protocol.TypeStateSync {
		fatal("expected state_sync on reconnect", fmt.Errorf("got %s: %s", env2.Type, string(env2.Payload)))
	}
	json.Unmarshal(env2.Payload, &sync)
	fmt.Printf("   Reconnected! Phase: %s, Players: %d\n", sync.Phase, len(sync.Players))

	// Alice should see player_reconnected
	env1 = recv(ctx, ws1)
	if env1.Type != protocol.TypePlayerReconnected {
		fatal("expected player_reconnected", fmt.Errorf("got %s", env1.Type))
	}
	var pr protocol.PlayerReconnectedMsg
	json.Unmarshal(env1.Payload, &pr)
	fmt.Printf("   Alice sees: %s reconnected!\n", pr.DisplayName)

	fmt.Println()
	fmt.Println("=== ALL TESTS PASSED ===")
	fmt.Println()
	fmt.Println("Summary:")
	fmt.Println("  [x] Single player: create, ready, start game")
	fmt.Println("  [x] Create session (host)")
	fmt.Println("  [x] Join session (second player)")
	fmt.Println("  [x] Player joined notification")
	fmt.Println("  [x] Ready toggle + broadcast")
	fmt.Println("  [x] Host starts game → PLANNING phase")
	fmt.Println("  [x] Chat messages relay")
	fmt.Println("  [x] State sync on request")
	fmt.Println("  [x] Permission check (non-host lock rejected)")
	fmt.Println("  [x] Disconnect + player_left notification")
	fmt.Println("  [x] Reconnect with token + full state restore")
}

func send(ctx context.Context, ws *websocket.Conn, msgType string, payload any) {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		fatal("make envelope", err)
	}
	if err := wsjson.Write(ctx, ws, env); err != nil {
		fatal("write "+msgType, err)
	}
}

func recv(ctx context.Context, ws *websocket.Conn) protocol.Envelope {
	var env protocol.Envelope
	if err := wsjson.Read(ctx, ws, &env); err != nil {
		fatal("read", err)
	}
	return env
}

func checkReady(env protocol.Envelope, label string) {
	if env.Type != protocol.TypeReadyState {
		fatal("expected ready_state for "+label, fmt.Errorf("got %s", env.Type))
	}
	var rs protocol.ReadyStateMsg
	json.Unmarshal(env.Payload, &rs)
	fmt.Printf("   %s: player %s... ready=%v\n", label, rs.PlayerID[:8], rs.Ready)
}

func fatal(context string, err error) {
	fmt.Fprintf(os.Stderr, "FAIL [%s]: %v\n", context, err)
	os.Exit(1)
}
