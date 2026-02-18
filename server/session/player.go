package session

import "git.sr.ht/~klahr/doing-it-right/protocol"

// Player represents the single diver in a session.
type Player struct {
	ID            string
	DisplayName   string
	DiverWeightKg float64
	SACRate       float64
	IsReady       bool
}

// Info returns the player information.
func (p *Player) Info() protocol.PlayerInfo {
	return protocol.PlayerInfo{
		ID:            p.ID,
		DisplayName:   p.DisplayName,
		DiverWeightKg: p.DiverWeightKg,
		SACRate:       p.SACRate,
		IsHost:        true,
		IsReady:       p.IsReady,
		IsConnected:   true,
	}
}
