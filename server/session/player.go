package session

import (
	"sync"
	"time"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// Player represents a connected player in a session.
type Player struct {
	mu             sync.Mutex
	ID             string
	DisplayName    string
	IsHost         bool
	IsReady        bool
	Conn           *transport.Conn
	ReconnectToken string
	DisconnectedAt *time.Time
}

// IsConnected returns true if the player has an active connection.
func (p *Player) IsConnected() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Conn != nil
}

// SetConn updates the player's connection (used for reconnect).
func (p *Player) SetConn(conn *transport.Conn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Conn = conn
	p.DisconnectedAt = nil
}

// Disconnect marks the player as disconnected.
func (p *Player) Disconnect() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.Conn = nil
	now := time.Now()
	p.DisconnectedAt = &now
	p.IsReady = false
}

// SetReady sets the player's readiness state.
func (p *Player) SetReady(ready bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.IsReady = ready
}

// GetConn returns the player's current connection, if any.
func (p *Player) GetConn() *transport.Conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.Conn
}

// Info returns the lobby-visible player information.
func (p *Player) Info() protocol.PlayerInfo {
	p.mu.Lock()
	defer p.mu.Unlock()
	return protocol.PlayerInfo{
		ID:          p.ID,
		DisplayName: p.DisplayName,
		IsHost:      p.IsHost,
		IsReady:     p.IsReady,
		IsConnected: p.Conn != nil,
	}
}
