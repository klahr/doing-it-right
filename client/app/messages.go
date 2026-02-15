package app

import "git.sr.ht/~klahr/doing-it-right/protocol"

// Internal tea.Msg types for routing server messages through Bubble Tea.

// ServerMsg wraps a received server envelope as a tea.Msg.
type ServerMsg struct {
	Envelope protocol.Envelope
}

// ConnectedMsg is sent when the WebSocket connection is established.
type ConnectedMsg struct{}

// ConnErrorMsg is sent when the connection fails or drops.
type ConnErrorMsg struct {
	Err error
}

// SessionInfoMsg carries session/player info after create or join.
type SessionInfoMsg struct {
	SessionCode    string
	ReconnectToken string
	PlayerID       string
	Players        []protocol.PlayerInfo
	Phase          protocol.Phase
}
