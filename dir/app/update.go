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
		m.client = msg.client
		if msg.ownsSrv {
			m.embeddedServer = msg.server
			m.ownsSrv = true
		}
		m.playerID = msg.playerID
		m.connected = true

		// Persist name for next session
		m.saveData.PlayerName = msg.displayName
		m.saveData.Save()

		m.diving.SetPlayerID(msg.playerID)

		// Go directly to the phase the server reported
		switch msg.phase {
		case protocol.PhasePlanning:
			players := []protocol.PlayerInfo{{
				ID:          msg.playerID,
				DisplayName: msg.displayName,
				IsHost:      true,
				IsReady:     false,
				IsConnected: true,
			}}
			m.planning.Init(msg.playerID, true, msg.scenario, players)
			m.planning.SetSize(m.width, gameViewHeight(m.height))
			if msg.plan != nil {
				m.planning.SetPlan(*msg.plan)
			}
			m.view = ViewPlanning
			return m, tea.Batch(
				listenCmd(m.client),
				m.sendCmd(protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: m.planning.Plan}),
			)
		case protocol.PhaseDiving:
			if msg.plan != nil {
				m.planning.SetPlan(*msg.plan)
			}
			m.startDivingView()
			return m, listenCmd(m.client)
		case protocol.PhaseDebrief:
			m.view = ViewDebrief
			return m, listenCmd(m.client)
		}

		// Fallback: planning
		m.view = ViewPlanning
		return m, listenCmd(m.client)

	case ConnErrorMsg:
		if m.view == ViewConnect && m.connected {
			errStr := "connection failed"
			if msg.Err != nil {
				errStr = msg.Err.Error()
			}
			m.connect.SetError(errStr)
		}
		m.connected = false
		return m, nil

	case ServerMsg:
		var serverCmd tea.Cmd
		m, serverCmd = m.handleServerMsg(msg.Envelope)
		// Keep listening
		return m, tea.Batch(listenCmd(m.client), serverCmd)
	}

	// Route to active view
	var cmd tea.Cmd
	switch m.view {
	case ViewConnect:
		m.connect, cmd = m.connect.Update(msg)
		// Check if connect view emitted a ConnectRequest
		if req, ok := msg.(connect.ConnectRequest); ok {
			return m, connectCmd(m.embeddedServer, req)
		}
		return m, cmd

	case ViewPlanning:
		m.planning, cmd = m.planning.Update(msg)
		// Handle planning actions
		switch msg := msg.(type) {
		case planning.SendPlanMsg:
			return m, m.sendCmd(protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: msg.Plan})
		case planning.ToggleReadyMsg:
			return m, m.sendToggleReady(m.planning.Players)
		case planning.LockPlanMsg:
			return m, m.sendCmd(protocol.TypeLockPlan, protocol.LockPlanMsg{})
		}
		return m, cmd

	case ViewDiving:
		m.diving, cmd = m.diving.Update(msg)
		// Handle diving actions
		switch msg := msg.(type) {
		case diving.SetRateMsg:
			return m, m.sendCmd(protocol.TypeSetRate, protocol.SetRateMsg{Rate: msg.Rate})
		case diving.CommandMsg:
			return m, m.sendCmd(protocol.TypeCommand, protocol.CommandMsg{Action: msg.Action})
		case diving.StopAllMsg:
			return m, m.sendCmd(protocol.TypeSetRate, protocol.SetRateMsg{Rate: 0})
		}
		return m, cmd

	case ViewDebrief:
		m.debrief, cmd = m.debrief.Update(msg)
		// Handle continue → return to connect screen
		if _, ok := msg.(debrief.ContinueMsg); ok {
			return m.returnToConnect(), nil
		}
		return m, cmd
	}

	return m, nil
}

// returnToConnect resets state and returns to the connect screen.
func (m Model) returnToConnect() Model {
	if m.client != nil {
		m.client.Close()
	}
	if m.ownsSrv && m.embeddedServer != nil {
		m.embeddedServer.Stop()
		m.embeddedServer = nil
	}
	m.client = nil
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
	case protocol.TypeReadyState:
		var msg protocol.ReadyStateMsg
		json.Unmarshal(env.Payload, &msg)
		m.planning.SetReady(msg.PlayerID, msg.Ready)

	case protocol.TypePhaseChanged:
		var msg protocol.PhaseChangedMsg
		json.Unmarshal(env.Payload, &msg)
		switch msg.Phase {
		case protocol.PhasePlanning:
			m.planning.SetSize(m.width, gameViewHeight(m.height))
			m.view = ViewPlanning
			return m, m.sendCmd(protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{Plan: m.planning.Plan})
		case protocol.PhaseDiving:
			m.startDivingView()
		case protocol.PhaseDebrief:
			m.view = ViewDebrief
		}

	case protocol.TypePlanUpdated:
		var msg protocol.PlanUpdatedMsg
		json.Unmarshal(env.Payload, &msg)
		// Only update if it came from another connection
		if msg.PlayerID != m.playerID {
			m.planning.SetPlan(msg.Plan)
		}

	case protocol.TypeTick:
		var msg protocol.TickMsg
		json.Unmarshal(env.Payload, &msg)
		m.diving.HandleTick(msg)

	case protocol.TypeDiveComplete:
		// Dive ended — debrief will follow
		m.view = ViewDiving // stay on diving until debrief arrives

	case protocol.TypeMissionComplete:
		var msg protocol.MissionCompleteMsg
		json.Unmarshal(env.Payload, &msg)
		m.debrief.HandleMissionComplete(msg.Result)
		m.missionID = msg.Result.MissionID
		if msg.Result.Completed {
			m.saveData.AddCompleted(msg.Result.MissionID)
			m.saveData.Save()
		}

	case protocol.TypeDebrief:
		var msg protocol.DebriefMsg
		json.Unmarshal(env.Payload, &msg)
		m.debrief.HandleDebrief(msg)
		if m.missionID != "" && msg.Grade != "" {
			m.saveData.SetBestGrade(m.missionID, msg.Grade)
			m.saveData.Save()
		}
		m.view = ViewDebrief

	case protocol.TypeStateSync:
		var msg protocol.StateSyncMsg
		json.Unmarshal(env.Payload, &msg)
		if msg.Scenario != nil {
			m.planning.Init(m.playerID, true, msg.Scenario, msg.Players)
		}
		if msg.Plan != nil {
			m.planning.SetPlan(*msg.Plan)
		}
		switch msg.Phase {
		case protocol.PhasePlanning:
			m.view = ViewPlanning
		case protocol.PhaseDiving:
			m.startDivingView()
		case protocol.PhaseDebrief:
			m.view = ViewDebrief
		}

	case protocol.TypeError:
		var msg protocol.ErrorMsg
		json.Unmarshal(env.Payload, &msg)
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

func (m Model) sendToggleReady(players []protocol.PlayerInfo) tea.Cmd {
	ready := true
	for _, p := range players {
		if p.ID == m.playerID {
			ready = !p.IsReady
			break
		}
	}
	return m.sendCmd(protocol.TypeSetReady, protocol.SetReadyMsg{Ready: ready})
}

// sendCmd wraps a protocol message as a tea.Cmd that sends it to the server.
func (m Model) sendCmd(msgType string, payload any) tea.Cmd {
	if m.client == nil {
		return nil
	}
	return func() tea.Msg {
		m.client.Send(context.Background(), msgType, payload)
		return nil
	}
}
