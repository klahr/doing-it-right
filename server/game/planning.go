package game

import (
	"context"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

func (h *Handler) handlePlanning(ctx context.Context, sess *session.Session, conn transport.Sender, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeUpdatePlan:
		msg, err := transport.ParsePayload[protocol.UpdatePlanMsg](env)
		if err != nil {
			return sendError(ctx, conn, "invalid_payload", err.Error())
		}
		plan := msg.Plan
		sess.SetPlan(&plan)

		sess.Broadcast(ctx, protocol.TypePlanUpdated, protocol.PlanUpdatedMsg{
			Plan:     msg.Plan,
			PlayerID: sess.Player.ID,
		})
		return nil

	case protocol.TypeSetReady:
		msg, err := transport.ParsePayload[protocol.SetReadyMsg](env)
		if err != nil {
			return sendError(ctx, conn, "invalid_payload", err.Error())
		}
		sess.Player.IsReady = msg.Ready

		sess.Broadcast(ctx, protocol.TypeReadyState, protocol.ReadyStateMsg{
			PlayerID: sess.Player.ID,
			Ready:    msg.Ready,
		})
		return nil

	case protocol.TypeLockPlan:
		if !sess.AllReady() {
			return sendError(ctx, conn, "not_all_ready", "all players must be ready")
		}
		sess.SetPhase(ctx, protocol.PhaseDiving)
		h.initDive(ctx, sess)
		return nil

	case protocol.TypeChat:
		return h.handleChat(ctx, sess, conn, env)

	case protocol.TypeRequestState:
		state := sess.StateSync()
		return sendMsg(ctx, conn, protocol.TypeStateSync, state)

	default:
		return sendError(ctx, conn, "invalid_message", "not valid in planning phase")
	}
}
