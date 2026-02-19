package game

import (
	"context"
	"slices"
	"sync"
	"time"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/session"
	"git.sr.ht/~klahr/doing-it-right/server/sim"
	"git.sr.ht/~klahr/doing-it-right/server/transport"
)

// diveState tracks the simulation engine for the session.
type diveState struct {
	mu     sync.Mutex
	engine *sim.Engine
	cancel context.CancelFunc // stops the ticker goroutine
}

// initDive creates the engine and starts the autonomous ticker goroutine.
func (h *Handler) initDive(ctx context.Context, sess *session.Session) {
	players := sess.PlayerInfos()
	engine := sim.NewEngine(sess.Plan, sess.Scenario, sess.TimeScale, players)

	tickCtx, cancel := context.WithCancel(ctx)

	state := &diveState{
		engine: engine,
		cancel: cancel,
	}

	h.mu.Lock()
	h.dive = state
	h.mu.Unlock()

	go h.runTicker(tickCtx, sess, state)
}

// runTicker ticks the simulation and broadcasts state.
// With TimeScale > 1, multiple sim ticks run per real tick for faster-than-realtime.
func (h *Handler) runTicker(ctx context.Context, sess *session.Session, state *diveState) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	timeScale := state.engine.TimeScale

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Stop if all connections have dropped
			if sess.ConnectedCount() == 0 {
				h.mu.Lock()
				h.dive = nil
				h.mu.Unlock()
				return
			}

			state.mu.Lock()
			var tickMsg protocol.TickMsg
			complete := false
			var reason string
			for range timeScale {
				tickMsg = state.engine.ResolveTick()
				complete = state.engine.IsComplete()
				if complete {
					reason = state.engine.CompletionReason()
					break
				}
			}
			state.mu.Unlock()

			// Broadcast only the last tick to all connections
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

func (h *Handler) handleDiving(ctx context.Context, sess *session.Session, conn transport.Sender, env protocol.Envelope) error {
	switch env.Type {
	case protocol.TypeSetRate:
		return h.handleSetRate(ctx, sess, conn, env)

	case protocol.TypeSetLung:
		return h.handleSetLung(ctx, sess, conn, env)

	case protocol.TypeCommand:
		return h.handleCommand(ctx, sess, conn, env)

	case protocol.TypeChat:
		return h.handleChat(ctx, sess, conn, env)

	case protocol.TypeRequestState:
		state := sess.StateSync()
		if ds := h.getDiveState(); ds != nil {
			ds.mu.Lock()
			state.Divers = ds.engine.AllDiverViews()
			state.Tick = ds.engine.Tick
			ds.mu.Unlock()
		}
		return sendMsg(ctx, conn, protocol.TypeStateSync, state)

	default:
		return sendError(ctx, conn, "invalid_message", "not valid in diving phase")
	}
}

func (h *Handler) getDiveState() *diveState {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.dive
}

func (h *Handler) handleSetRate(ctx context.Context, sess *session.Session, conn transport.Sender, env protocol.Envelope) error {
	msg, err := transport.ParsePayload[protocol.SetRateMsg](env)
	if err != nil {
		return sendError(ctx, conn, "invalid_payload", err.Error())
	}
	state := h.getDiveState()
	if state == nil {
		return sendError(ctx, conn, "no_dive", "dive not initialized")
	}
	state.engine.SetWingInput(sess.Player.ID, msg.Rate)
	return nil
}

func (h *Handler) handleSetLung(ctx context.Context, sess *session.Session, conn transport.Sender, env protocol.Envelope) error {
	msg, err := transport.ParsePayload[protocol.SetLungMsg](env)
	if err != nil {
		return sendError(ctx, conn, "invalid_payload", err.Error())
	}
	state := h.getDiveState()
	if state == nil {
		return sendError(ctx, conn, "no_dive", "dive not initialized")
	}
	state.engine.SetLungInput(sess.Player.ID, msg.Input)
	return nil
}

func (h *Handler) handleCommand(ctx context.Context, sess *session.Session, conn transport.Sender, env protocol.Envelope) error {
	msg, err := transport.ParsePayload[protocol.CommandMsg](env)
	if err != nil {
		return sendError(ctx, conn, "invalid_payload", err.Error())
	}
	state := h.getDiveState()
	if state == nil {
		return sendError(ctx, conn, "no_dive", "dive not initialized")
	}
	state.engine.QueueCommand(sess.Player.ID, msg.Action)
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

		var violations []protocol.Violation
		for _, v := range d.ViolationCounts {
			violations = append(violations, v)
		}
		slices.SortFunc(violations, func(a, b protocol.Violation) int {
			return severityRank(b.Severity) - severityRank(a.Severity)
		})

		divers = append(divers, protocol.DiverDebrief{
			PlayerID:      d.PlayerID,
			DisplayName:   d.DisplayName,
			MaxDepthM:     d.MaxDepthM,
			AvgDepthM:     avgDepth,
			RunTimeMin:    d.RunTimeMin,
			GasConsumedL:  d.GasConsumed,
			MaxPPO2:       d.MaxPPO2,
			MaxENDM:       d.MaxENDM,
			PeakCNSPct:    d.Physio.CNSPct,
			PeakStressPct: d.Physio.StressPct,
			MaxAscentMMin:  d.MaxAscentMMin,
			MaxDescentMMin: d.MaxDescentMMin,
			Violations:     violations,
			DepthProfile:   downsampleProfile(d.Profile, 1000),
			FinalStatus:    d.Status,
		})
	}
	state.mu.Unlock()

	// Check mission completion
	if sess.Scenario != nil && sess.Scenario.TargetDepthM > 0 {
		for i, d := range divers {
			aborted := state.engine.Divers[i].Aborted
			completed := !aborted && d.MaxDepthM >= sess.Scenario.TargetDepthM && d.FinalStatus == protocol.StatusSurfaced
			sess.Broadcast(ctx, protocol.TypeMissionComplete, protocol.MissionCompleteMsg{
				Result: protocol.MissionResult{
					MissionID:    sess.Scenario.ID,
					TargetDepthM: sess.Scenario.TargetDepthM,
					MaxDepthM:    d.MaxDepthM,
					Completed:    completed,
				},
			})
		}
	}

	// Compute grades
	planMaxDepth := 0.0
	if sess.Plan != nil {
		planMaxDepth = sess.Plan.MaxDepthM
	}
	for i, d := range divers {
		ed := state.engine.Divers[i]
		divers[i].Grade = ComputeGrade(GradeInput{
			Violations:       d.Violations,
			MaxPPO2:          d.MaxPPO2,
			PeakCNSPct:       d.PeakCNSPct,
			PeakStressPct:    d.PeakStressPct,
			GasConsumedL:     d.GasConsumedL,
			AvgDepthM:        d.AvgDepthM,
			RunTimeMin:       d.RunTimeMin,
			MaxDepthM:        d.MaxDepthM,
			PlanMaxDepthM:    planMaxDepth,
			FinalStatus:      d.FinalStatus,
			MaxAscentMMin:    ed.MaxAscentMMin,
			SafetyStopNeeded: ed.SafetyStopNeeded,
			SafetyStopDone:   ed.SafetyStopTimeMin >= ed.SafetyStopDurMin,
		})
	}

	// Set top-level grade from the diver
	debriefGrade := "F"
	if len(divers) > 0 {
		debriefGrade = divers[0].Grade
	}

	sess.Broadcast(ctx, protocol.TypeDebrief, protocol.DebriefMsg{
		Divers:  divers,
		Summary: "Dive complete.",
		Grade:   debriefGrade,
	})

	// Transition to debrief, then clean up the ticker
	sess.SetPhase(ctx, protocol.PhaseDebrief)

	state.cancel()
	h.mu.Lock()
	h.dive = nil
	h.mu.Unlock()
}

// downsampleProfile reduces a depth profile to at most maxPoints entries
// by sampling evenly across the original. Always keeps first and last points.
func downsampleProfile(profile []protocol.DepthRecord, maxPoints int) []protocol.DepthRecord {
	n := len(profile)
	if n <= maxPoints {
		return profile
	}

	result := make([]protocol.DepthRecord, maxPoints)
	result[0] = profile[0]
	result[maxPoints-1] = profile[n-1]

	for i := 1; i < maxPoints-1; i++ {
		idx := i * (n - 1) / (maxPoints - 1)
		result[i] = profile[idx]
	}
	return result
}

func severityRank(s protocol.EventSeverity) int {
	switch s {
	case protocol.SeverityCritical:
		return 3
	case protocol.SeverityDanger:
		return 2
	case protocol.SeverityWarning:
		return 1
	}
	return 0
}
