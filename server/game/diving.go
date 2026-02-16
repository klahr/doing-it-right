package game

import (
	"context"
	"sync"
	"time"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/sim"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// diveState tracks the simulation engine for a session.
type diveState struct {
	mu     sync.Mutex
	engine *sim.Engine
	cancel context.CancelFunc // stops the ticker goroutine
}

// initDive creates the engine and starts the autonomous ticker goroutine.
func (h *Handler) initDive(ctx context.Context, sess *session.Session) {
	players := sess.PlayerInfos()
	engine := sim.NewEngine(sess.Plan, sess.Scenario, players)

	tickCtx, cancel := context.WithCancel(ctx)

	state := &diveState{
		engine: engine,
		cancel: cancel,
	}

	h.mu.Lock()
	h.dives[sess.Code] = state
	h.mu.Unlock()

	go h.runTicker(tickCtx, sess, state)
}

// runTicker ticks the simulation every second and broadcasts state.
func (h *Handler) runTicker(ctx context.Context, sess *session.Session, state *diveState) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			state.mu.Lock()
			tickMsg := state.engine.ResolveTick()
			complete := state.engine.IsComplete()
			var reason string
			if complete {
				reason = state.engine.CompletionReason()
			}
			state.mu.Unlock()

			// Broadcast tick to all players
			sess.Broadcast(ctx, protocol.TypeTick, tickMsg)

			if complete {
				sess.Broadcast(ctx, protocol.TypeDiveComplete, protocol.DiveCompleteMsg{
					Reason: reason,
				})
				h.generateDebrief(ctx, sess, state)
				return
			}
		}
	}
}

func (h *Handler) handleDiving(ctx context.Context, sess *session.Session, player *session.Player, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeSetRate:
		return h.handleSetRate(ctx, sess, player, env)

	case protocol.TypeCommand:
		return h.handleCommand(ctx, sess, player, env)

	case protocol.TypeChat:
		return h.handleChat(ctx, sess, player, env)

	case protocol.TypeRequestState:
		state := sess.StateSync()
		h.mu.RLock()
		ds := h.dives[sess.Code]
		h.mu.RUnlock()
		if ds != nil {
			ds.mu.Lock()
			state.Divers = ds.engine.AllDiverViews()
			state.Tick = ds.engine.Tick
			ds.mu.Unlock()
		}
		return sendMsg(ctx, player, protocol.TypeStateSync, state)

	default:
		return sendError(ctx, player, "invalid_message", "not valid in diving phase")
	}
}

func (h *Handler) handleSetRate(ctx context.Context, sess *session.Session, player *session.Player, env protocol.Envelope) error {
	msg, err := transport.ParsePayload[protocol.SetRateMsg](env)
	if err != nil {
		return sendError(ctx, player, "invalid_payload", err.Error())
	}

	h.mu.RLock()
	state := h.dives[sess.Code]
	h.mu.RUnlock()

	if state == nil {
		return sendError(ctx, player, "no_dive", "dive not initialized")
	}

	state.engine.SetWingInput(player.ID, msg.Rate)
	return nil
}

func (h *Handler) handleCommand(ctx context.Context, sess *session.Session, player *session.Player, env protocol.Envelope) error {
	msg, err := transport.ParsePayload[protocol.CommandMsg](env)
	if err != nil {
		return sendError(ctx, player, "invalid_payload", err.Error())
	}

	h.mu.RLock()
	state := h.dives[sess.Code]
	h.mu.RUnlock()

	if state == nil {
		return sendError(ctx, player, "no_dive", "dive not initialized")
	}

	state.engine.QueueCommand(player.ID, msg.Action)
	return nil
}

func (h *Handler) generateDebrief(ctx context.Context, sess *session.Session, state *diveState) {
	state.mu.Lock()
	var divers []protocol.DiverDebrief
	for _, d := range state.engine.Divers {
		avgDepth := 0.0
		if d.DepthCount > 0 {
			avgDepth = d.DepthSum / float64(d.DepthCount)
		}

		divers = append(divers, protocol.DiverDebrief{
			PlayerID:         d.PlayerID,
			DisplayName:      d.DisplayName,
			MaxDepthM:        d.MaxDepthM,
			AvgDepthM:        avgDepth,
			RunTimeMin:       d.RunTimeMin,
			GasConsumedL:     d.GasConsumed,
			MaxPPO2:          d.MaxPPO2,
			MaxENDM:          d.MaxENDM,
			PeakCNSPct:       d.Physio.CNSPct,
			PeakStressPct:    d.Physio.StressPct,
			MaxAscentMMin:    d.MaxAscentMMin,
			MaxDescentMMin:   d.MaxDescentMMin,
			AscentViolations: d.AscentViolations,
			DepthProfile:     d.Profile,
			FinalStatus:      d.Status,
		})
	}
	state.mu.Unlock()

	outcome := "success"
	for _, d := range divers {
		if d.FinalStatus == protocol.StatusDead {
			outcome = "failure"
			break
		}
	}

	// Check mission completion and compute scores
	if sess.Scenario != nil && sess.Scenario.TargetDepthM > 0 {
		for i, d := range divers {
			completed := d.MaxDepthM >= sess.Scenario.TargetDepthM && d.FinalStatus == protocol.StatusSurfaced
			sess.Broadcast(ctx, protocol.TypeMissionComplete, protocol.MissionCompleteMsg{
				Result: protocol.MissionResult{
					MissionID:    sess.Scenario.ID,
					TargetDepthM: sess.Scenario.TargetDepthM,
					MaxDepthM:    d.MaxDepthM,
					Completed:    completed,
				},
			})

			// Compute score
			score := 0
			if d.FinalStatus != protocol.StatusDead && completed {
				score = 100
				score -= d.AscentViolations // -1 per fast ascent tick
				if d.MaxPPO2 > 1.6 {
					score -= 10
				}
				if d.PeakCNSPct > 80 {
					score -= 10
				}
				if d.PeakStressPct > 60 {
					score -= 5
				}
				if score < 0 {
					score = 0
				}
			}
			divers[i].Score = score
		}
	}

	// For single-player, set top-level score from first diver
	debriefScore := 0
	if len(divers) > 0 {
		debriefScore = divers[0].Score
	}

	sess.Broadcast(ctx, protocol.TypeDebrief, protocol.DebriefMsg{
		Divers:  divers,
		Outcome: outcome,
		Summary: "Dive complete.",
		Score:   debriefScore,
	})

	// Clean up and transition to debrief
	state.cancel()
	h.mu.Lock()
	delete(h.dives, sess.Code)
	h.mu.Unlock()

	sess.SetPhase(ctx, protocol.PhaseDebrief)
}
