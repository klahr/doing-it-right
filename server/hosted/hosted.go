package hosted

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/game"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// Game holds the single-game server state.
type Game struct {
	mu      sync.Mutex
	session *session.Session
	handler *game.Handler
	log     *slog.Logger
}

// NewGame creates a Game.
func NewGame(log *slog.Logger) *Game {
	return &Game{
		handler: game.NewHandler(log),
		log:     log,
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
		g.mu.Unlock()
		g.log.Debug("all connections dropped, session cleared")
	}
}

func newPlayerID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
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
