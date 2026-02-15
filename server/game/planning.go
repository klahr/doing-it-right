package game

import (
	"context"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

func (h *Handler) handlePlanning(ctx context.Context, sess *session.Session, player *session.Player, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeUpdatePlan:
		msg, err := transport.ParsePayload[protocol.UpdatePlanMsg](env)
		if err != nil {
			return sendError(ctx, player, "invalid_payload", err.Error())
		}
		plan := msg.Plan
		sess.SetPlan(&plan)

		sess.Broadcast(ctx, protocol.TypePlanUpdated, protocol.PlanUpdatedMsg{
			Plan:     msg.Plan,
			PlayerID: player.ID,
		})
		return nil

	case protocol.TypeSetReady:
		msg, err := transport.ParsePayload[protocol.SetReadyMsg](env)
		if err != nil {
			return sendError(ctx, player, "invalid_payload", err.Error())
		}
		player.SetReady(msg.Ready)

		sess.Broadcast(ctx, protocol.TypeReadyState, protocol.ReadyStateMsg{
			PlayerID: player.ID,
			Ready:    msg.Ready,
		})
		return nil

	case protocol.TypeLockPlan:
		if !player.IsHost {
			return sendError(ctx, player, "not_host", "only the host can lock the plan")
		}
		if !sess.AllReady() {
			return sendError(ctx, player, "not_all_ready", "all players must be ready")
		}
		sess.SetPhase(ctx, protocol.PhaseDiving)
		h.initDive(ctx, sess)
		return nil

	case protocol.TypeChat:
		return h.handleChat(ctx, sess, player, env)

	case protocol.TypeRequestState:
		state := sess.StateSync()
		return sendMsg(ctx, player, protocol.TypeStateSync, state)

	default:
		return sendError(ctx, player, "invalid_message", "not valid in planning phase")
	}
}
