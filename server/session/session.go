package session

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

const MaxPlayers = 4

// Session represents a game session with its players and state.
type Session struct {
	mu      sync.RWMutex
	Code    string
	Phase   protocol.Phase
	Players []*Player
	Plan      *protocol.DivePlan
	Scenario  *protocol.Scenario
	TimeScale int // simulation speed multiplier (1 = normal)
	Tick      int

	log *slog.Logger
}

// NewSession creates a new session in the LOBBY phase.
func NewSession(code string, log *slog.Logger) *Session {
	return &Session{
		Code:  code,
		Phase: protocol.PhaseLobby,
		log:   log.With("session", code),
	}
}

// AddPlayer adds a player to the session. Returns an error if full.
func (s *Session) AddPlayer(p *Player) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.Players) >= MaxPlayers {
		return fmt.Errorf("session is full")
	}
	s.Players = append(s.Players, p)
	s.log.Debug("player added", "player", p.DisplayName, "count", len(s.Players))
	return nil
}

// RemovePlayer removes a player by ID.
func (s *Session) RemovePlayer(playerID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.Players {
		if p.ID == playerID {
			s.Players = append(s.Players[:i], s.Players[i+1:]...)
			s.log.Debug("player removed", "player", p.DisplayName)
			return
		}
	}
}

// FindPlayer returns a player by ID, or nil if not found.
func (s *Session) FindPlayer(playerID string) *Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.Players {
		if p.ID == playerID {
			return p
		}
	}
	return nil
}

// FindPlayerByToken returns a player by reconnect token.
func (s *Session) FindPlayerByToken(token string) *Player {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.Players {
		if p.ReconnectToken == token {
			return p
		}
	}
	return nil
}

// PlayerInfos returns lobby info for all players.
func (s *Session) PlayerInfos() []protocol.PlayerInfo {
	s.mu.RLock()
	defer s.mu.RUnlock()
	infos := make([]protocol.PlayerInfo, len(s.Players))
	for i, p := range s.Players {
		infos[i] = p.Info()
	}
	return infos
}

// AllReady returns true if all connected players are ready.
func (s *Session) AllReady() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if len(s.Players) == 0 {
		return false
	}
	for _, p := range s.Players {
		if p.IsConnected() && !p.IsReady {
			return false
		}
	}
	return true
}

// ConnectedCount returns the number of connected players.
func (s *Session) ConnectedCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	n := 0
	for _, p := range s.Players {
		if p.IsConnected() {
			n++
		}
	}
	return n
}

// Broadcast sends a message to all connected players.
func (s *Session) Broadcast(ctx context.Context, msgType string, payload any) {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		s.log.Error("failed to make envelope for broadcast", "type", msgType, "err", err)
		return
	}
	s.BroadcastEnvelope(ctx, env)
}

// BroadcastEnvelope sends a pre-built envelope to all connected players.
func (s *Session) BroadcastEnvelope(ctx context.Context, env protocol.Envelope) {
	s.broadcastEnvelope(ctx, env, "")
}

// BroadcastExcept sends a message to all connected players except the given player ID.
func (s *Session) BroadcastExcept(ctx context.Context, msgType string, payload any, excludeID string) {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		s.log.Error("failed to make envelope for broadcast", "type", msgType, "err", err)
		return
	}
	s.broadcastEnvelope(ctx, env, excludeID)
}

func (s *Session) broadcastEnvelope(ctx context.Context, env protocol.Envelope, excludeID string) {
	s.mu.RLock()
	players := make([]*Player, len(s.Players))
	copy(players, s.Players)
	s.mu.RUnlock()

	for _, p := range players {
		if excludeID != "" && p.ID == excludeID {
			continue
		}
		conn := p.GetConn()
		if conn == nil {
			continue
		}
		if err := conn.WriteEnvelope(ctx, env); err != nil {
			s.log.Warn("broadcast write failed", "player", p.DisplayName, "err", err)
		}
	}
}

// SetPhase transitions the session to a new phase and broadcasts the change.
func (s *Session) SetPhase(ctx context.Context, phase protocol.Phase) {
	s.mu.Lock()
	s.Phase = phase
	players := make([]*Player, len(s.Players))
	copy(players, s.Players)
	s.mu.Unlock()
	// Reset readiness on phase change
	for _, p := range players {
		p.SetReady(false)
	}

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
		Players: make([]protocol.PlayerInfo, len(s.Players)),
		Tick:    s.Tick,
	}
	for i, p := range s.Players {
		msg.Players[i] = p.Info()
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
