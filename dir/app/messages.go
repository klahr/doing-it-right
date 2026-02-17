package app

import "git.sr.ht/~klahr/doing-it-right/protocol"

// Internal tea.Msg types for routing server messages through Bubble Tea.

// ServerMsg wraps a received server envelope as a tea.Msg.
type ServerMsg struct {
	Envelope protocol.Envelope
}

// ConnErrorMsg is sent when the connection fails or drops.
type ConnErrorMsg struct {
	Err error
}
