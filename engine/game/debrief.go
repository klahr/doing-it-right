package game

import (
	"context"

	"git.sr.ht/~klahr/doing-it-right/engine"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

func (h *Handler) handleDebrief(ctx context.Context, sess *engine.Session, conn engine.Sender, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeRequestState:
		state := sess.StateSync()
		return conn.WriteMessage(ctx, protocol.TypeStateSync, state)

	default:
		return sendError(ctx, conn, "invalid_message", "not valid in debrief phase")
	}
}
