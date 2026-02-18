package hosted

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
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

// Server is an embedded game server that exposes a WebSocket endpoint.
type Server struct {
	Addr string
	Game *Game
	srv  *http.Server
}

// Game holds the single-game server state.
// The TUI and WebSocket clients both interact with it.
type Game struct {
	mu           sync.Mutex
	session      *session.Session
	handler      *game.Handler
	log          *slog.Logger
	sessionStart chan struct{} // closed when a session is created
}

// NewGame creates a Game with no HTTP server (for TUI-only mode).
func NewGame(log *slog.Logger) *Game {
	return &Game{
		handler:      game.NewHandler(log),
		log:          log,
		sessionStart: make(chan struct{}),
	}
}

// Connect processes a connect message from a sender. It creates or joins the
// session, registers the sender, and returns the ConnectedMsg.
func (g *Game) Connect(ctx context.Context, sender transport.Sender, msg protocol.ConnectMsg) (protocol.ConnectedMsg, error) {
	sess := g.getOrCreateSession(msg)
	sess.AddConn(sender)

	connected := protocol.ConnectedMsg{
		PlayerID: sess.Player.ID,
		Phase:    sess.GetPhase(),
		Scenario: sess.Scenario,
	}
	if sess.Plan != nil {
		plan := *sess.Plan
		connected.Plan = &plan
	}
	return connected, nil
}

// HandleMessage routes an envelope from a sender to the game handler.
func (g *Game) HandleMessage(ctx context.Context, sender transport.Sender, env protocol.Envelope) error {
	g.mu.Lock()
	sess := g.session
	g.mu.Unlock()

	if sess == nil {
		return sender.WriteError(ctx, "no_session", "not connected")
	}
	return g.handler.HandleMessage(ctx, sess, sender, env)
}

// Observe blocks until a session is created (by a WS client or Connect call),
// then joins that session and returns the current state.
// Used by the TUI to auto-join games started by external clients.
func (g *Game) Observe(ctx context.Context, sender transport.Sender) (protocol.ConnectedMsg, error) {
	g.mu.Lock()
	ch := g.sessionStart
	g.mu.Unlock()

	select {
	case <-ch:
	case <-ctx.Done():
		return protocol.ConnectedMsg{}, ctx.Err()
	}

	g.mu.Lock()
	sess := g.session
	g.mu.Unlock()

	if sess == nil {
		return protocol.ConnectedMsg{}, fmt.Errorf("session was cleared")
	}

	sess.AddConn(sender)

	connected := protocol.ConnectedMsg{
		PlayerID: sess.Player.ID,
		Phase:    sess.GetPhase(),
		Scenario: sess.Scenario,
	}
	if sess.Plan != nil {
		plan := *sess.Plan
		connected.Plan = &plan
	}
	return connected, nil
}

// Disconnect removes a sender from the session and resets if no connections remain.
func (g *Game) Disconnect(sender transport.Sender) {
	g.mu.Lock()
	sess := g.session
	g.mu.Unlock()

	if sess == nil {
		return
	}

	sess.RemoveConn(sender)
	if sess.ConnectedCount() == 0 {
		g.mu.Lock()
		g.session = nil
		g.handler.Reset()
		g.sessionStart = make(chan struct{})
		g.mu.Unlock()
		g.log.Debug("all connections dropped, session cleared")
	}
}

// NewMux creates an http.ServeMux with the /ws handler wired up.
func NewMux(log *slog.Logger) (*http.ServeMux, *Game) {
	g := NewGame(log)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		g.handleWS(r.Context(), w, r)
	})
	return mux, g
}

// Start binds on 127.0.0.1:0 (random port) and begins serving.
func Start(log *slog.Logger) (*Server, error) {
	return StartOn("127.0.0.1:0", log)
}

// StartOn binds on the given address and begins serving.
func StartOn(addr string, log *slog.Logger) (*Server, error) {
	mux, g := NewMux(log)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, err
	}

	srv := &http.Server{Handler: mux}
	s := &Server{
		Addr: ln.Addr().String(),
		Game: g,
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

func (g *Game) handleWS(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	conn, err := transport.Accept(w, r)
	if err != nil {
		g.log.Error("websocket accept failed", "err", err)
		return
	}
	defer conn.Close(websocket.StatusNormalClosure, "goodbye")

	g.log.Debug("new websocket connection", "remote", r.RemoteAddr)

	// Read first message — must be "connect"
	env, err := conn.ReadEnvelope(ctx)
	if err != nil {
		g.log.Warn("failed to read initial message", "err", err)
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

	connected, connErr := g.Connect(ctx, conn, msg)
	if connErr != nil {
		conn.WriteError(ctx, "connect_failed", connErr.Error())
		return
	}
	conn.WriteMessage(ctx, protocol.TypeConnected, connected)

	// Message loop
	for {
		env, err := conn.ReadEnvelope(ctx)
		if err != nil {
			g.log.Debug("connection closed", "err", err)
			g.Disconnect(conn)
			return
		}

		if err := g.HandleMessage(ctx, conn, env); err != nil {
			g.log.Warn("message handling error", "type", env.Type, "err", err)
		}
	}
}

// getOrCreateSession returns the existing session or creates a new one.
func (g *Game) getOrCreateSession(msg protocol.ConnectMsg) *session.Session {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.session != nil {
		return g.session
	}

	sess := session.NewSession(g.log)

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

	diverWeight := msg.DiverWeightKg
	if diverWeight <= 0 {
		diverWeight = protocol.DefaultDiverWeightKg
	}
	sacRate := msg.SACRate
	if sacRate <= 0 {
		sacRate = protocol.DefaultSACRate
	}
	sess.Player = session.Player{
		ID:            newPlayerID(),
		DisplayName:   msg.DisplayName,
		DiverWeightKg: diverWeight,
		SACRate:       sacRate,
	}

	g.session = sess
	close(g.sessionStart) // notify observers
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
