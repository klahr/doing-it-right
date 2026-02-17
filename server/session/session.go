package session

import (
	"context"
	"log/slog"
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// Session represents the single game with one diver and multiple connections.
type Session struct {
	mu       sync.RWMutex
	Phase    protocol.Phase
	Player   Player
	conns    []*transport.Conn
	Plan     *protocol.DivePlan
	Scenario *protocol.Scenario
	TimeScale int // simulation speed multiplier (1 = normal)
	Tick      int

	log *slog.Logger
}

// NewSession creates a new session in the PLANNING phase.
func NewSession(log *slog.Logger) *Session {
	return &Session{
		Phase: protocol.PhasePlanning,
		log:   log,
	}
}

// AddConn adds a WebSocket connection to the session.
func (s *Session) AddConn(conn *transport.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.conns = append(s.conns, conn)
	s.log.Debug("connection added", "count", len(s.conns))
}

// RemoveConn removes a WebSocket connection from the session.
func (s *Session) RemoveConn(conn *transport.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.conns {
		if c == conn {
			s.conns = append(s.conns[:i], s.conns[i+1:]...)
			s.log.Debug("connection removed", "count", len(s.conns))
			return
		}
	}
}

// ConnectedCount returns the number of active WebSocket connections.
func (s *Session) ConnectedCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.conns)
}

// PlayerInfos returns player info as a single-element slice.
func (s *Session) PlayerInfos() []protocol.PlayerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return []protocol.PlayerInfo{s.Player.Info()}
}

// AllReady returns true if the player is ready.
func (s *Session) AllReady() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Player.IsReady
}

// Broadcast sends a message to all connected WebSocket connections.
func (s *Session) Broadcast(ctx context.Context, msgType string, payload any) {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		s.log.Error("failed to make envelope for broadcast", "type", msgType, "err", err)
		return
	}
	s.BroadcastEnvelope(ctx, env)
}

// BroadcastEnvelope sends a pre-built envelope to all connections.
func (s *Session) BroadcastEnvelope(ctx context.Context, env protocol.Envelope) {
	s.mu.RLock()
	conns := make([]*transport.Conn, len(s.conns))
	copy(conns, s.conns)
	s.mu.RUnlock()

	for _, conn := range conns {
		if err := conn.WriteEnvelope(ctx, env); err != nil {
			s.log.Warn("broadcast write failed", "err", err)
		}
	}
}

// SetPhase transitions the session to a new phase and broadcasts the change.
func (s *Session) SetPhase(ctx context.Context, phase protocol.Phase) {
	s.mu.Lock()
	s.Phase = phase
	s.Player.IsReady = false
	s.mu.Unlock()

	s.log.Debug("phase changed", "phase", phase)
	s.Broadcast(ctx, protocol.TypePhaseChanged, protocol.PhaseChangedMsg{
		Phase:    phase,
		Scenario: s.Scenario,
	})
}

// GetPhase returns the current phase.
func (s *Session) GetPhase() protocol.Phase {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.Phase
}

// SetPlan updates the session's dive plan.
func (s *Session) SetPlan(plan *protocol.DivePlan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Plan = plan
}

// StateSync builds a full state snapshot.
func (s *Session) StateSync() protocol.StateSyncMsg {
	s.mu.RLock()
	defer s.mu.RUnlock()
	msg := protocol.StateSyncMsg{
		Phase:   s.Phase,
		Players: []protocol.PlayerInfo{s.Player.Info()},
		Tick:    s.Tick,
	}
	if s.Plan != nil {
		plan := *s.Plan
		msg.Plan = &plan
	}
	if s.Scenario != nil {
		msg.Scenario = s.Scenario
	}
	return msg
}
