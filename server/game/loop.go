package game

import (
	"context"
	"log/slog"
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// Handler processes in-session game messages based on the current phase.
type Handler struct {
	Sessions *session.Manager
	log      *slog.Logger
	mu       sync.RWMutex
	dives    map[string]*diveState // keyed by session code
}

// NewHandler creates a new game handler.
func NewHandler(sessions *session.Manager, log *slog.Logger) *Handler {
	return &Handler{
		Sessions: sessions,
		log:      log,
		dives:    make(map[string]*diveState),
	}
}

// HandleMessage processes an in-session message from a player.
func (h *Handler) HandleMessage(ctx context.Context, sess *session.Session, player *session.Player, env protocol.Envelope) error {
	switch sess.GetPhase() {
	case protocol.PhaseLobby:
		return h.handleLobby(ctx, sess, player, env)
	case protocol.PhasePlanning:
		return h.handlePlanning(ctx, sess, player, env)
	case protocol.PhaseDiving:
		return h.handleDiving(ctx, sess, player, env)
	case protocol.PhaseDebrief:
		return h.handleDebrief(ctx, sess, player, env)
	default:
		return sendError(ctx, player, "invalid_phase", "unknown game phase")
	}
}

func (h *Handler) handleLobby(ctx context.Context, sess *session.Session, player *session.Player, env protocol.Envelope) error {
	switch env.Type {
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

	case protocol.TypeStartGame:
		if !player.IsHost {
			return sendError(ctx, player, "not_host", "only the host can start the game")
		}
		if !sess.AllReady() {
			return sendError(ctx, player, "not_all_ready", "all players must be ready")
		}
		sess.SetPhase(ctx, protocol.PhasePlanning)
		return nil

	case protocol.TypeChat:
		return h.handleChat(ctx, sess, player, env)

	case protocol.TypeRequestState:
		state := sess.StateSync()
		return sendMsg(ctx, player, protocol.TypeStateSync, state)

	default:
		return sendError(ctx, player, "invalid_message", "not valid in lobby phase")
	}
}

func (h *Handler) handleChat(ctx context.Context, sess *session.Session, player *session.Player, env protocol.Envelope) error {
	msg, err := transport.ParsePayload[protocol.ChatMsg](env)
	if err != nil {
		return sendError(ctx, player, "invalid_payload", err.Error())
	}
	sess.Broadcast(ctx, protocol.TypeServerChat, protocol.ServerChatMsg{
		PlayerID:    player.ID,
		DisplayName: player.DisplayName,
		Text:        msg.Text,
	})
	return nil
}

// sendMsg sends a typed message to a single player.
func sendMsg(ctx context.Context, player *session.Player, msgType string, payload any) error {
	conn := player.GetConn()
	if conn == nil {
		return nil
	}
	return conn.WriteMessage(ctx, msgType, payload)
}

// sendError sends an error message to a single player.
func sendError(ctx context.Context, player *session.Player, code, message string) error {
	conn := player.GetConn()
	if conn == nil {
		return nil
	}
	return conn.WriteError(ctx, code, message)
}
