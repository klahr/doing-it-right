package app

import (
	"context"
	"encoding/json"

	tea "github.com/charmbracelet/bubbletea"

	"git.sr.ht/~klahr/doing-it-right/dir/views/connect"
	"git.sr.ht/~klahr/doing-it-right/dir/views/debrief"
	"git.sr.ht/~klahr/doing-it-right/dir/views/diving"
	"git.sr.ht/~klahr/doing-it-right/dir/views/planning"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// gameViewHeight returns the height available for game views (reserving 1 line for status bar).
func gameViewHeight(h int) int {
	if h <= 1 {
		return 1
	}
	return h - 1
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle global messages first
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.connect.SetSize(msg.Width, msg.Height)
		gh := gameViewHeight(msg.Height)
		m.planning.SetSize(msg.Width, gh)
		m.diving.SetSize(msg.Width, gh)
		m.debrief.SetSize(msg.Width, gh)

	case connectedResult:
		if m.connected {
			// Already connected (race between observeCmd and manual connect).
			// Discard the duplicate.
			if msg.game != nil {
				msg.game.Disconnect(msg.chanConn)
			}
			msg.chanConn.Close()
			return m, nil
		}

		m.game = msg.game
		m.chanConn = msg.chanConn
		m.ownsSrv = msg.ownsGame
		m.playerID = msg.playerID
		m.connected = true

		// Persist name for next session (skip for observe-mode auto-join)
		if msg.displayName != "" {
			m.saveData.PlayerName = msg.displayName
			m.saveData.Save()
		}

		m.diving.SetPlayerID(msg.playerID)

		// Go directly to the phase the server reported
		switch msg.phase {
		case protocol.PhasePlanning:
			m.planning.Init(msg.scenario)
			m.planning.SetSize(m.width, gameViewHeight(m.height))
			if msg.plan != nil {
				m.planning.SetPlan(*msg.plan)
			}
			scenarioID := m.planning.Plan.ScenarioID
			if scenarioID != "" && scenarioID != "free_dive" {
				if saved, ok := m.saveData.SavedPlan(scenarioID); ok {
					m.planning.SetPlan(saved)
				}
			}
			m.view = ViewPlanning
			return m, tea.Batch(
				listenCmd(m.chanConn),
				m.sendCmd(protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: m.planning.Plan}),
			)
		case protocol.PhaseDiving:
			if msg.plan != nil {
				m.planning.SetPlan(*msg.plan)
			}
			m.startDivingView()
			return m, listenCmd(m.chanConn)
		case protocol.PhaseDebrief:
			m.view = ViewDebrief
			return m, listenCmd(m.chanConn)
		}

		// Fallback: planning
		m.view = ViewPlanning
		return m, listenCmd(m.chanConn)

	case ConnErrorMsg:
		if !m.connected {
			// Not connected yet — this is from observeCmd or a failed connect.
			// Don't show on splash screen; just re-launch observe if available.
			if m.game != nil {
				return m, observeCmd(m.game)
			}
			return m, nil
		}
		errStr := "connection failed"
		if msg.Err != nil {
			errStr = msg.Err.Error()
		}
		if m.view == ViewConnect {
			m.connect.SetError(errStr)
		}
		m.connected = false
		return m, nil

	case ServerMsg:
		var serverCmd tea.Cmd
		m, serverCmd = m.handleServerMsg(msg.Envelope)
		// Keep listening
		return m, tea.Batch(listenCmd(m.chanConn), serverCmd)
	}

	// Route to active view
	var cmd tea.Cmd
	switch m.view {
	case ViewConnect:
		m.connect, cmd = m.connect.Update(msg)
		// Check if connect view emitted a ConnectRequest
		if req, ok := msg.(connect.ConnectRequest); ok {
			return m, connectCmd(m.game, req)
		}
		return m, cmd

	case ViewPlanning:
		m.planning, cmd = m.planning.Update(msg)
		// Handle planning actions
		switch msg := msg.(type) {
		case planning.SendPlanMsg:
			return m, m.sendCmd(protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: msg.Plan})
		case planning.StartDiveMsg:
			scenarioID := m.planning.Plan.ScenarioID
			if scenarioID != "" && scenarioID != "free_dive" {
				m.saveData.SetSavedPlan(scenarioID, m.planning.Plan)
				m.saveData.Save()
			}
			return m, m.startDiveCmd()
		}
		return m, cmd

	case ViewDiving:
		m.diving, cmd = m.diving.Update(msg)
		// Handle diving actions
		switch msg := msg.(type) {
		case diving.SetRateMsg:
			return m, m.sendCmd(protocol.TypeSetRate, protocol.SetRateMsg{Rate: msg.Rate})
		case diving.SetLungInputMsg:
			return m, m.sendCmd(protocol.TypeSetLung, protocol.SetLungMsg{Input: msg.Input})
		case diving.CommandMsg:
			return m, m.sendCmd(protocol.TypeCommand, protocol.CommandMsg{Action: msg.Action})
		case diving.StopAllMsg:
			return m, tea.Batch(
				m.sendCmd(protocol.TypeSetRate, protocol.SetRateMsg{Rate: 0}),
				m.sendCmd(protocol.TypeSetLung, protocol.SetLungMsg{Input: 0}),
			)
		}
		return m, cmd

	case ViewDebrief:
		m.debrief, cmd = m.debrief.Update(msg)
		// Handle continue → return to connect screen
		if _, ok := msg.(debrief.ContinueMsg); ok {
			m = m.returnToConnect()
			if m.game != nil {
				return m, observeCmd(m.game)
			}
			return m, nil
		}
		return m, cmd
	}

	return m, nil
}

// returnToConnect resets state and returns to the connect screen.
func (m Model) returnToConnect() Model {
	if m.chanConn != nil {
		if m.game != nil {
			m.game.Disconnect(m.chanConn)
		}
		m.chanConn.Close()
		m.chanConn = nil
	}
	if m.ownsSrv {
		// Game was created in-process without -addr; just drop the reference.
		m.game = nil
	}
	// If -addr was used, m.game stays set (shared with the Server).
	m.ownsSrv = false
	m.connected = false

	c := connect.New()
	c.SetSaveData(m.saveData)
	c.SetMissions(buildMissionOptions(m.saveData))
	c.SetSize(m.width, m.height)
	m.connect = c
	m.debrief.Reset()
	m.view = ViewConnect
	return m
}

// startDivingView transitions to the diving view with the current plan.
func (m *Model) startDivingView() {
	m.diving.SetPlan(m.planning.Plan)
	m.view = ViewDiving
}

func (m Model) handleServerMsg(env protocol.Envelope) (Model, tea.Cmd) {
	switch env.Type {
	case protocol.TypePhaseChanged:
		var msg protocol.PhaseChangedMsg
		if err := json.Unmarshal(env.Payload, &msg); err != nil {
			return m, nil
		}
		switch msg.Phase {
		case protocol.PhasePlanning:
			m.planning.SetSize(m.width, gameViewHeight(m.height))
			scenarioID := m.planning.Plan.ScenarioID
			if scenarioID != "" && scenarioID != "free_dive" {
				if saved, ok := m.saveData.SavedPlan(scenarioID); ok {
					m.planning.SetPlan(saved)
				}
			}
			m.view = ViewPlanning
			return m, m.sendCmd(protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: m.planning.Plan})
		case protocol.PhaseDiving:
			m.startDivingView()
		case protocol.PhaseDebrief:
			m.view = ViewDebrief
		}

	case protocol.TypePlanUpdated:
		var msg protocol.PlanUpdatedMsg
		if err := json.Unmarshal(env.Payload, &msg); err != nil {
			return m, nil
		}
		// Only update if it came from another connection
		if msg.PlayerID != m.playerID {
			m.planning.SetPlan(msg.Plan)
		}

	case protocol.TypeTick:
		var msg protocol.TickMsg
		if err := json.Unmarshal(env.Payload, &msg); err != nil {
			return m, nil
		}
		m.diving.HandleTick(msg)

	case protocol.TypeDiveComplete:
		// Dive ended — debrief will follow
		m.view = ViewDiving // stay on diving until debrief arrives

	case protocol.TypeMissionComplete:
		var msg protocol.MissionCompleteMsg
		if err := json.Unmarshal(env.Payload, &msg); err != nil {
			return m, nil
		}
		m.debrief.HandleMissionComplete(msg.Result)
		m.missionID = msg.Result.MissionID
		if msg.Result.Completed {
			m.saveData.AddCompleted(msg.Result.MissionID)
			m.saveData.Save()
		}

	case protocol.TypeDebrief:
		var msg protocol.DebriefMsg
		if err := json.Unmarshal(env.Payload, &msg); err != nil {
			return m, nil
		}
		m.debrief.HandleDebrief(msg)
		if m.missionID != "" && msg.Grade != "" {
			m.saveData.SetBestGrade(m.missionID, msg.Grade)
			m.saveData.Save()
		}
		m.view = ViewDebrief

	case protocol.TypeStateSync:
		var msg protocol.StateSyncMsg
		if err := json.Unmarshal(env.Payload, &msg); err != nil {
			return m, nil
		}
		if msg.Scenario != nil {
			m.planning.Init(msg.Scenario)
		}
		if msg.Plan != nil {
			m.planning.SetPlan(*msg.Plan)
		}
		switch msg.Phase {
		case protocol.PhasePlanning:
			scenarioID := m.planning.Plan.ScenarioID
			if scenarioID != "" && scenarioID != "free_dive" {
				if saved, ok := m.saveData.SavedPlan(scenarioID); ok {
					m.planning.SetPlan(saved)
				}
			}
			m.view = ViewPlanning
		case protocol.PhaseDiving:
			m.startDivingView()
		case protocol.PhaseDebrief:
			m.view = ViewDebrief
		}

	case protocol.TypeError:
		var msg protocol.ErrorMsg
		if err := json.Unmarshal(env.Payload, &msg); err != nil {
			return m, nil
		}
		errStr := msg.Code + ": " + msg.Message
		switch m.view {
		case ViewConnect:
			m.connect.SetError(errStr)
		case ViewPlanning:
			m.planning.SetError(errStr)
		}
	}

	return m, nil
}

// startDiveCmd sets ready then locks the plan, sequentially.
func (m Model) startDiveCmd() tea.Cmd {
	if m.game == nil || m.chanConn == nil {
		return nil
	}
	g := m.game
	ch := m.chanConn
	return func() tea.Msg {
		ctx := context.Background()
		readyEnv, err := protocol.MakeEnvelope(protocol.TypeSetReady, protocol.SetReadyMsg{Ready: true})
		if err != nil {
			return nil
		}
		g.HandleMessage(ctx, ch, readyEnv)

		lockEnv, err := protocol.MakeEnvelope(protocol.TypeLockPlan, protocol.LockPlanMsg{})
		if err != nil {
			return nil
		}
		g.HandleMessage(ctx, ch, lockEnv)
		return nil
	}
}

// sendCmd wraps a protocol message as a tea.Cmd that sends it to the game directly.
func (m Model) sendCmd(msgType string, payload any) tea.Cmd {
	if m.game == nil || m.chanConn == nil {
		return nil
	}
	g := m.game
	ch := m.chanConn
	return func() tea.Msg {
		env, err := protocol.MakeEnvelope(msgType, payload)
		if err != nil {
			return nil
		}
		g.HandleMessage(context.Background(), ch, env)
		return nil
	}
}
