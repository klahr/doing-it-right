package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"

	"github.com/coder/websocket"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/game"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

func newPlayerID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func main() {
	addr := flag.String("addr", ":8080", "listen address")
	flag.Parse()

	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))

	sessions := session.NewManager(log)
	gameHandler := game.NewHandler(sessions, log)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		handleWS(r.Context(), w, r, sessions, gameHandler, log)
	})
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		fmt.Fprintln(w, "ok")
	})

	srv := &http.Server{
		Addr:    *addr,
		Handler: mux,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	go func() {
		<-ctx.Done()
		log.Info("shutting down...")
		srv.Close()
	}()

	log.Info("server starting", "addr", *addr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Error("server error", "err", err)
		os.Exit(1)
	}
}

func handleWS(ctx context.Context, w http.ResponseWriter, r *http.Request, sessions *session.Manager, gameHandler *game.Handler, log *slog.Logger) {
	conn, err := transport.Accept(w, r)
	if err != nil {
		log.Error("websocket accept failed", "err", err)
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "goodbye")

	log.Info("new websocket connection", "remote", r.RemoteAddr)

	// First message must be create_session, join_session, or reconnect
	env, err := conn.ReadEnvelope(ctx)
	if err != nil {
		log.Warn("failed to read initial message", "err", err)
		return
	}

	var sess *session.Session
	var player *session.Player

	switch env.Type {
	case protocol.TypeCreateSession:
		sess, player, err = handleCreate(ctx, conn, env, sessions, log)
	case protocol.TypeJoinSession:
		sess, player, err = handleJoin(ctx, conn, env, sessions, log)
	case protocol.TypeReconnect:
		sess, player, err = handleReconnect(ctx, conn, env, sessions, log)
	default:
		conn.WriteError(ctx, "invalid_message", "first message must be create_session, join_session, or reconnect")
		return
	}

	if err != nil {
		log.Warn("session setup failed", "type", env.Type, "err", err)
		return
	}

	// Main message loop
	for {
		env, err := conn.ReadEnvelope(ctx)
		if err != nil {
			log.Info("connection closed", "player", player.DisplayName, "err", err)
			player.Disconnect()
			sess.Broadcast(ctx, protocol.TypePlayerLeft, protocol.PlayerLeftMsg{
				PlayerID:    player.ID,
				DisplayName: player.DisplayName,
			})
			return
		}

		if env.Type == protocol.TypeLeaveSession {
			log.Info("player leaving", "player", player.DisplayName)
			player.Disconnect()
			sess.Broadcast(ctx, protocol.TypePlayerLeft, protocol.PlayerLeftMsg{
				PlayerID:    player.ID,
				DisplayName: player.DisplayName,
			})
			return
		}

		if err := gameHandler.HandleMessage(ctx, sess, player, env); err != nil {
			log.Warn("message handling error", "player", player.DisplayName, "type", env.Type, "err", err)
		}
	}
}

func handleCreate(ctx context.Context, conn *transport.Conn, env protocol.Envelope, sessions *session.Manager, log *slog.Logger) (*session.Session, *session.Player, error) {
	msg, err := transport.ParsePayload[protocol.CreateSessionMsg](env)
	if err != nil {
		conn.WriteError(ctx, "invalid_payload", err.Error())
		return nil, nil, err
	}

	sess, err := sessions.Create()
	if err != nil {
		conn.WriteError(ctx, "server_error", err.Error())
		return nil, nil, err
	}

	// Use requested scenario or default
	scenarios := Scenarios()
	if s, ok := scenarios[msg.ScenarioID]; ok {
		sess.Scenario = s
	} else {
		sess.Scenario = defaultScenario()
	}

	token, err := session.GenerateReconnectToken()
	if err != nil {
		conn.WriteError(ctx, "server_error", err.Error())
		return nil, nil, err
	}

	player := &session.Player{
		ID:             newPlayerID(),
		DisplayName:    msg.DisplayName,
		IsHost:         true,
		Conn:           conn,
		ReconnectToken: token,
	}

	if err := sess.AddPlayer(player); err != nil {
		conn.WriteError(ctx, "session_full", err.Error())
		return nil, nil, err
	}

	conn.WriteMessage(ctx, protocol.TypeSessionCreated, protocol.SessionCreatedMsg{
		SessionCode:    sess.Code,
		ReconnectToken: token,
		PlayerID:       player.ID,
	})

	return sess, player, nil
}

func handleJoin(ctx context.Context, conn *transport.Conn, env protocol.Envelope, sessions *session.Manager, log *slog.Logger) (*session.Session, *session.Player, error) {
	msg, err := transport.ParsePayload[protocol.JoinSessionMsg](env)
	if err != nil {
		conn.WriteError(ctx, "invalid_payload", err.Error())
		return nil, nil, err
	}

	sess := sessions.Get(msg.SessionCode)
	if sess == nil {
		conn.WriteError(ctx, "session_not_found", "no session with that code")
		return nil, nil, fmt.Errorf("session not found: %s", msg.SessionCode)
	}

	token, err := session.GenerateReconnectToken()
	if err != nil {
		conn.WriteError(ctx, "server_error", err.Error())
		return nil, nil, err
	}

	player := &session.Player{
		ID:             newPlayerID(),
		DisplayName:    msg.DisplayName,
		Conn:           conn,
		ReconnectToken: token,
	}

	if err := sess.AddPlayer(player); err != nil {
		conn.WriteError(ctx, "session_full", err.Error())
		return nil, nil, err
	}

	// Send joined response to the new player first (before broadcast)
	conn.WriteMessage(ctx, protocol.TypeSessionJoined, protocol.SessionJoinedMsg{
		SessionCode:    sess.Code,
		ReconnectToken: token,
		PlayerID:       player.ID,
		Players:        sess.PlayerInfos(),
		Phase:          sess.GetPhase(),
	})

	// Then notify existing players (exclude the joiner — they have session_joined)
	sess.BroadcastExcept(ctx, protocol.TypePlayerJoined, protocol.PlayerJoinedMsg{
		Player: player.Info(),
	}, player.ID)

	return sess, player, nil
}

func handleReconnect(ctx context.Context, conn *transport.Conn, env protocol.Envelope, sessions *session.Manager, log *slog.Logger) (*session.Session, *session.Player, error) {
	msg, err := transport.ParsePayload[protocol.ReconnectMsg](env)
	if err != nil {
		conn.WriteError(ctx, "invalid_payload", err.Error())
		return nil, nil, err
	}

	sess := sessions.Get(msg.SessionCode)
	if sess == nil {
		conn.WriteError(ctx, "session_not_found", "no session with that code")
		return nil, nil, fmt.Errorf("session not found: %s", msg.SessionCode)
	}

	player := sess.FindPlayerByToken(msg.ReconnectToken)
	if player == nil {
		conn.WriteError(ctx, "invalid_token", "reconnect token not recognized")
		return nil, nil, fmt.Errorf("invalid reconnect token")
	}

	if session.IsReconnectExpired(player.DisconnectedAt) {
		conn.WriteError(ctx, "reconnect_expired", "reconnect grace period has expired")
		return nil, nil, fmt.Errorf("reconnect expired")
	}

	player.SetConn(conn)

	// Send full state sync to reconnecting player first
	state := sess.StateSync()
	conn.WriteMessage(ctx, protocol.TypeStateSync, state)

	// Then notify others (exclude the reconnecting player)
	sess.BroadcastExcept(ctx, protocol.TypePlayerReconnected, protocol.PlayerReconnectedMsg{
		PlayerID:    player.ID,
		DisplayName: player.DisplayName,
	}, player.ID)

	log.Info("player reconnected", "player", player.DisplayName, "session", sess.Code)
	return sess, player, nil
}

func defaultScenario() *protocol.Scenario {
	return &protocol.Scenario{
		ID:           "default",
		Name:         "Coral Wall",
		Description:  "A coral wall descending to 40m with mild current and good visibility.",
		MaxDepthM:    40,
		BottomType:   "wall",
		VisibilityM:  15,
		CurrentKnots: 0.5,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 26},
			{DepthM: 20, TemperatureC: 23},
			{DepthM: 40, TemperatureC: 20},
		},
		AvailableCylinders: []protocol.CylinderState{
			{
				GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7},
				VolumeLiters:  11.1,
				StartPressure: 207,
				Pressure:      207,
				IsActive:      true,
			},
		},
		DefaultPlan: protocol.DivePlan{
			ScenarioID:  "default",
			MaxDepthM:   30,
			BottomTimeM: 20,
			GFLow:       30,
			GFHigh:      70,
			Cylinders: []protocol.CylinderState{
				{
					GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7},
					VolumeLiters:  11.1,
					StartPressure: 207,
					Pressure:      207,
					IsActive:      true,
				},
			},
		},
	}
}
