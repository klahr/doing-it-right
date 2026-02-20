package game

import (
	"context"
	"log/slog"
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// Handler processes game messages based on the current phase.
type Handler struct {
	log  *slog.Logger
	mu   sync.RWMutex
	dive *diveState
}

// NewHandler creates a new game handler.
func NewHandler(log *slog.Logger) *Handler {
	return &Handler{
		log: log,
	}
}

// Reset clears the handler's dive state (called when all connections drop).
func (h *Handler) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.dive != nil {
		h.dive.cancel()
		h.dive = nil
	}
}

// HandleMessage processes a message from a connection.
func (h *Handler) HandleMessage(ctx context.Context, sess *session.Session, conn transport.Sender, env protocol.Envelope) error {
	switch sess.GetPhase() {
	case protocol.PhasePlanning:
		return h.handlePlanning(ctx, sess, conn, env)
	case protocol.PhaseDiving:
		return h.handleDiving(ctx, sess, conn, env)
	case protocol.PhaseDebrief:
		return h.handleDebrief(ctx, sess, conn, env)
	default:
		return sendError(ctx, conn, "invalid_phase", "unknown game phase")
	}
}

// sendError sends an error message to a single connection.
func sendError(ctx context.Context, conn transport.Sender, code, message string) error {
	return conn.WriteError(ctx, code, message)
}
