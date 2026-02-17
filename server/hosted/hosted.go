package hosted

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net"
	"net/http"
	"sync"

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

// state holds the single-game server state.
type state struct {
	mu      sync.Mutex
	session *session.Session
	handler *game.Handler
	log     *slog.Logger
}

// NewMux creates an http.ServeMux with the /ws handler wired up.
func NewMux(log *slog.Logger) *http.ServeMux {
	s := &state{
		handler: game.NewHandler(log),
		log:     log,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		s.handleWS(r.Context(), w, r)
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

func (s *state) handleWS(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	conn, err := transport.Accept(w, r)
	if err != nil {
		s.log.Error("websocket accept failed", "err", err)
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "goodbye")

	s.log.Debug("new websocket connection", "remote", r.RemoteAddr)

	// Read first message — must be "connect"
	env, err := conn.ReadEnvelope(ctx)
	if err != nil {
		s.log.Warn("failed to read initial message", "err", err)
		return
	}

	if env.Type != protocol.TypeConnect {
		conn.WriteError(ctx, "invalid_message", "first message must be connect")
		return
	}

	msg, err := transport.ParsePayload[protocol.ConnectMsg](env)
	if err != nil {
		conn.WriteError(ctx, "invalid_payload", err.Error())
		return
	}

	sess := s.getOrCreateSession(ctx, conn, msg)
	sess.AddConn(conn)

	// Send connected response with current state
	connected := protocol.ConnectedMsg{
		PlayerID: sess.Player.ID,
		Phase:    sess.GetPhase(),
		Scenario: sess.Scenario,
	}
	if sess.Plan != nil {
		plan := *sess.Plan
		connected.Plan = &plan
	}
	conn.WriteMessage(ctx, protocol.TypeConnected, connected)

	// Message loop
	for {
		env, err := conn.ReadEnvelope(ctx)
		if err != nil {
			s.log.Debug("connection closed", "err", err)
			sess.RemoveConn(conn)
			if sess.ConnectedCount() == 0 {
				s.mu.Lock()
				s.session = nil
				s.handler.Reset()
				s.mu.Unlock()
				s.log.Debug("all connections dropped, session cleared")
			}
			return
		}

		if err := s.handler.HandleMessage(ctx, sess, conn, env); err != nil {
			s.log.Warn("message handling error", "type", env.Type, "err", err)
		}
	}
}

// getOrCreateSession returns the existing session or creates a new one.
func (s *state) getOrCreateSession(ctx context.Context, conn *transport.Conn, msg protocol.ConnectMsg) *session.Session {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.session != nil {
		return s.session
	}

	sess := session.NewSession(s.log)

	// Set scenario
	if msg.Scenario != nil {
		sess.Scenario = msg.Scenario
	} else if sc, ok := Scenarios()[msg.ScenarioID]; ok {
		sess.Scenario = sc
	} else {
		sess.Scenario = DefaultScenario()
	}

	if msg.TimeScale > 1 {
		sess.TimeScale = msg.TimeScale
	}

	sess.Player = session.Player{
		ID:          newPlayerID(),
		DisplayName: msg.DisplayName,
	}

	s.session = sess
	return sess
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
