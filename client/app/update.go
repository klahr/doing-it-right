package app

import (
	"context"
	"encoding/json"

	tea "github.com/charmbracelet/bubbletea"

	"git.sr.ht/~klahr/doing-it-right/client/views/connect"
	"git.sr.ht/~klahr/doing-it-right/client/views/debrief"
	"git.sr.ht/~klahr/doing-it-right/client/views/diving"
	"git.sr.ht/~klahr/doing-it-right/client/views/lobby"
	"git.sr.ht/~klahr/doing-it-right/client/views/planning"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	// Handle global messages first
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.connect.SetSize(msg.Width, msg.Height)
		// Reserve 1 line for status bar in game views
		h := msg.Height - 1
		if h < 1 {
			h = 1
		}
		m.lobby.SetSize(msg.Width, h)
		m.planning.SetSize(msg.Width, h)
		m.diving.SetSize(msg.Width, h)
		m.debrief.SetSize(msg.Width, h)

	case connectedResult:
		m.client = msg.client
		m.playerID = msg.info.PlayerID
		m.isHost = msg.isHost
		m.sessionCode = msg.info.SessionCode
		m.reconnectToken = msg.info.ReconnectToken
		m.connected = true

		// Persist name and server for next session
		m.saveData.PlayerName = msg.displayName
		m.saveData.ServerAddr = msg.serverAddr
		m.saveData.Save()

		m.lobby = lobby.New(msg.info.SessionCode, msg.info.PlayerID, msg.isHost, msg.info.Players)
		h := m.height - 1
		if h < 1 {
			h = 1
		}
		m.lobby.SetSize(m.width, h)
		m.diving.SetPlayerID(msg.info.PlayerID)
		m.view = ViewLobby
		return m, tea.Batch(listenCmd(m.client), m.lobby.Init())

	case ConnErrorMsg:
		if m.view == ViewConnect {
			errStr := "connection failed"
			if msg.Err != nil {
				errStr = msg.Err.Error()
			}
			m.connect.SetError(errStr)
		}
		m.connected = false
		return m, nil

	case ServerMsg:
		m = m.handleServerMsg(msg.Envelope)
		// Auto-start solo lobby once server confirms ready
		var extra tea.Cmd
		if m.view == ViewLobby && m.isHost && len(m.lobby.Players) == 1 && m.lobby.AllReady() {
			extra = m.sendStartGame()
		}
		// Keep listening
		return m, tea.Batch(listenCmd(m.client), extra)
	}

	// Route to active view
	var cmd tea.Cmd
	switch m.view {
	case ViewConnect:
		var connectMsg tea.Msg = msg
		m.connect, cmd = m.connect.Update(connectMsg)
		// Check if connect view emitted a ConnectRequest
		if req, ok := msg.(connect.ConnectRequest); ok {
			return m, connectCmd(req)
		}
		return m, cmd

	case ViewLobby:
		m.lobby, cmd = m.lobby.Update(msg)
		// Handle lobby actions
		switch msg.(type) {
		case lobby.ToggleReadyMsg:
			return m, m.sendToggleReady()
		case lobby.StartGameMsg:
			return m, m.sendStartGame()
		}
		return m, cmd

	case ViewPlanning:
		m.planning, cmd = m.planning.Update(msg)
		// Handle planning actions
		switch msg := msg.(type) {
		case planning.SendPlanMsg:
			return m, m.sendUpdatePlan(msg.Plan)
		case planning.ToggleReadyMsg:
			return m, m.sendPlanningToggleReady()
		case planning.LockPlanMsg:
			return m, m.sendLockPlan()
		}
		return m, cmd

	case ViewDiving:
		m.diving, cmd = m.diving.Update(msg)
		// Handle diving actions
		switch msg := msg.(type) {
		case diving.SetRateMsg:
			return m, m.sendSetRate(msg.Rate)
		case diving.CommandMsg:
			return m, m.sendCommand(msg.Action)
		case diving.StopAllMsg:
			return m, m.sendSetRate(0)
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
	m.client = nil
	m.connected = false
	m.sessionCode = ""
	m.reconnectToken = ""

	c := connect.New()
	c.SetSaveData(m.saveData)
	c.SetMissions(buildMissionOptions(m.saveData))
	m.connect = c
	m.debrief.Reset()
	m.view = ViewConnect
	return m
}

func (m Model) handleServerMsg(env protocol.Envelope) Model {
	switch env.Type {
	case protocol.TypePlayerJoined:
		var msg protocol.PlayerJoinedMsg
		json.Unmarshal(env.Payload, &msg)
		m.lobby.UpdatePlayer(msg.Player)
		m.planning.UpdatePlayer(msg.Player)

	case protocol.TypePlayerLeft:
		var msg protocol.PlayerLeftMsg
		json.Unmarshal(env.Payload, &msg)
		m.lobby.RemovePlayer(msg.PlayerID)
		m.planning.RemovePlayer(msg.PlayerID)

	case protocol.TypePlayerReconnected:
		var msg protocol.PlayerReconnectedMsg
		json.Unmarshal(env.Payload, &msg)
		for i, p := range m.lobby.Players {
			if p.ID == msg.PlayerID {
				m.lobby.Players[i].IsConnected = true
				break
			}
		}
		for i, p := range m.planning.Players {
			if p.ID == msg.PlayerID {
				m.planning.Players[i].IsConnected = true
				break
			}
		}

	case protocol.TypeReadyState:
		var msg protocol.ReadyStateMsg
		json.Unmarshal(env.Payload, &msg)
		m.lobby.SetReady(msg.PlayerID, msg.Ready)
		m.planning.SetReady(msg.PlayerID, msg.Ready)

	case protocol.TypePhaseChanged:
		var msg protocol.PhaseChangedMsg
		json.Unmarshal(env.Payload, &msg)
		switch msg.Phase {
		case protocol.PhasePlanning:
			m.planning.Init(m.playerID, m.isHost, msg.Scenario, m.lobby.Players)
			h := m.height - 1
			if h < 1 {
				h = 1
			}
			m.planning.SetSize(m.width, h)
			m.view = ViewPlanning
		case protocol.PhaseDiving:
			plan := m.planning.Plan
			plan.BuildSegments()
			m.diving.SetPlan(plan)
			m.view = ViewDiving
		case protocol.PhaseDebrief:
			m.view = ViewDebrief
		}

	case protocol.TypePlanUpdated:
		var msg protocol.PlanUpdatedMsg
		json.Unmarshal(env.Payload, &msg)
		// Only update if it came from another player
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
		if msg.Result.Completed {
			m.saveData.AddCompleted(msg.Result.MissionID)
			m.saveData.Save()
		}

	case protocol.TypeDebrief:
		var msg protocol.DebriefMsg
		json.Unmarshal(env.Payload, &msg)
		m.debrief.HandleDebrief(msg)
		m.view = ViewDebrief

	case protocol.TypeStateSync:
		var msg protocol.StateSyncMsg
		json.Unmarshal(env.Payload, &msg)
		m.lobby.Players = msg.Players
		if msg.Scenario != nil {
			m.planning.Init(m.playerID, m.isHost, msg.Scenario, msg.Players)
		}
		if msg.Plan != nil {
			m.planning.SetPlan(*msg.Plan)
		}
		switch msg.Phase {
		case protocol.PhaseLobby:
			m.view = ViewLobby
		case protocol.PhasePlanning:
			m.view = ViewPlanning
		case protocol.PhaseDiving:
			plan := m.planning.Plan
			plan.BuildSegments()
			m.diving.SetPlan(plan)
			m.view = ViewDiving
		case protocol.PhaseDebrief:
			m.view = ViewDebrief
		}

	case protocol.TypeError:
		var msg protocol.ErrorMsg
		json.Unmarshal(env.Payload, &msg)
		errStr := msg.Code + ": " + msg.Message
		switch m.view {
		case ViewLobby:
			m.lobby.SetError(errStr)
		case ViewConnect:
			m.connect.SetError(errStr)
		case ViewPlanning:
			m.planning.SetError(errStr)
		}
	}

	return m
}

func (m Model) sendToggleReady() tea.Cmd {
	if m.client == nil {
		return nil
	}
	// Find current ready state and toggle
	ready := true
	for _, p := range m.lobby.Players {
		if p.ID == m.playerID {
			ready = !p.IsReady
			break
		}
	}
	return func() tea.Msg {
		m.client.Send(context.Background(), protocol.TypeSetReady, protocol.SetReadyMsg{
			Ready: ready,
		})
		return nil
	}
}

func (m Model) sendStartGame() tea.Cmd {
	if m.client == nil {
		return nil
	}
	return func() tea.Msg {
		m.client.Send(context.Background(), protocol.TypeStartGame, protocol.StartGameMsg{})
		return nil
	}
}

func (m Model) sendUpdatePlan(plan protocol.DivePlan) tea.Cmd {
	if m.client == nil {
		return nil
	}
	return func() tea.Msg {
		m.client.Send(context.Background(), protocol.TypeUpdatePlan, protocol.UpdatePlanMsg{
			Plan: plan,
		})
		return nil
	}
}

func (m Model) sendPlanningToggleReady() tea.Cmd {
	if m.client == nil {
		return nil
	}
	ready := true
	for _, p := range m.planning.Players {
		if p.ID == m.playerID {
			ready = !p.IsReady
			break
		}
	}
	return func() tea.Msg {
		m.client.Send(context.Background(), protocol.TypeSetReady, protocol.SetReadyMsg{
			Ready: ready,
		})
		return nil
	}
}

func (m Model) sendLockPlan() tea.Cmd {
	if m.client == nil {
		return nil
	}
	return func() tea.Msg {
		m.client.Send(context.Background(), protocol.TypeLockPlan, protocol.LockPlanMsg{})
		return nil
	}
}

func (m Model) sendSetRate(rate float64) tea.Cmd {
	if m.client == nil {
		return nil
	}
	return func() tea.Msg {
		m.client.Send(context.Background(), protocol.TypeSetRate, protocol.SetRateMsg{
			Rate: rate,
		})
		return nil
	}
}

func (m Model) sendCommand(action protocol.Action) tea.Cmd {
	if m.client == nil {
		return nil
	}
	return func() tea.Msg {
		m.client.Send(context.Background(), protocol.TypeCommand, protocol.CommandMsg{
			Action: action,
		})
		return nil
	}
}
