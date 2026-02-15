package game

import (
	"context"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/session"
)

func (h *Handler) handleDebrief(ctx context.Context, sess *session.Session, player *session.Player, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeChat:
		return h.handleChat(ctx, sess, player, env)

	case protocol.TypeRequestState:
		state := sess.StateSync()
		return sendMsg(ctx, player, protocol.TypeStateSync, state)

	case protocol.TypeLeaveSession:
		return nil // handled at connection level

	default:
		return sendError(ctx, player, "invalid_message", "not valid in debrief phase")
	}
}
