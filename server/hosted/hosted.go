package hosted

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net"
	"net/http"

	"github.com/coder/websocket"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/game"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// Server is an embedded game server.
type Server struct {
	Addr string
	srv  *http.Server
}

// NewMux creates an http.ServeMux with the /ws handler wired up.
func NewMux(log *slog.Logger) *http.ServeMux {
	sessions := session.NewManager(log)
	gameHandler := game.NewHandler(sessions, log)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		handleWS(r.Context(), w, r, sessions, gameHandler, log)
	})
	return mux
}

// Start binds on 127.0.0.1:0 (random port) and begins serving.
func Start(log *slog.Logger) (*Server, error) {
	return StartOn("127.0.0.1:0", log)
}

// StartOn binds on the given address and begins serving.
func StartOn(addr string, log *slog.Logger) (*Server, error) {
	mux := NewMux(log)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}

	srv := &http.Server{Handler: mux}
	s := &Server{
		Addr: ln.Addr().String(),
		srv:  srv,
	}

	go srv.Serve(ln)

	return s, nil
}

// Stop shuts down the server.
func (s *Server) Stop() {
	if s != nil && s.srv != nil {
		s.srv.Close()
	}
}

func newPlayerID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func handleWS(ctx context.Context, w http.ResponseWriter, r *http.Request, sessions *session.Manager, gameHandler *game.Handler, log *slog.Logger) {
	conn, err := transport.Accept(w, r)
	if err != nil {
		log.Error("websocket accept failed", "err", err)
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "goodbye")

	log.Debug("new websocket connection", "remote", r.RemoteAddr)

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

	for {
		env, err := conn.ReadEnvelope(ctx)
		if err != nil {
			log.Debug("connection closed", "player", player.DisplayName, "err", err)
			player.Disconnect()
			sess.Broadcast(ctx, protocol.TypePlayerLeft, protocol.PlayerLeftMsg{
				PlayerID:    player.ID,
				DisplayName: player.DisplayName,
			})
			return
		}

		if env.Type == protocol.TypeLeaveSession {
			log.Debug("player leaving", "player", player.DisplayName)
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

	if msg.Scenario != nil {
		sess.Scenario = msg.Scenario
	} else if s, ok := Scenarios()[msg.ScenarioID]; ok {
		sess.Scenario = s
	} else {
		sess.Scenario = DefaultScenario()
	}

	if msg.TimeScale > 1 {
		sess.TimeScale = msg.TimeScale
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

	sess.SetPhase(ctx, protocol.PhasePlanning)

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

	conn.WriteMessage(ctx, protocol.TypeSessionJoined, protocol.SessionJoinedMsg{
		SessionCode:    sess.Code,
		ReconnectToken: token,
		PlayerID:       player.ID,
		Players:        sess.PlayerInfos(),
		Phase:          sess.GetPhase(),
	})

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

	state := sess.StateSync()
	conn.WriteMessage(ctx, protocol.TypeStateSync, state)

	sess.BroadcastExcept(ctx, protocol.TypePlayerReconnected, protocol.PlayerReconnectedMsg{
		PlayerID:    player.ID,
		DisplayName: player.DisplayName,
	}, player.ID)

	log.Debug("player reconnected", "player", player.DisplayName, "session", sess.Code)
	return sess, player, nil
}

// DefaultScenario returns the first mission, or a minimal fallback.
func DefaultScenario() *protocol.Scenario {
	missions := MissionList()
	if len(missions) > 0 {
		return missions[0]
	}
	return &protocol.Scenario{
		ID: "dive_6m", Name: "First Breath", Order: 1,
		Description:  "Your first dive.",
		TargetDepthM: 6, MaxDepthM: 10,
		BottomType: "reef", VisibilityM: 20,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: 26},
		},
	}
}
