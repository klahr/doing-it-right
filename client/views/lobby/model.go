package lobby

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/client/components"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Model is the lobby view.
type Model struct {
	SessionCode string
	PlayerID    string
	IsHost      bool
	Players     []protocol.PlayerInfo
	err         string
	width       int
	height      int
}

// New creates a new lobby view model.
func New(sessionCode, playerID string, isHost bool, players []protocol.PlayerInfo) Model {
	return Model{
		SessionCode: sessionCode,
		PlayerID:    playerID,
		IsHost:      isHost,
		Players:     players,
	}
}

func (m Model) Init() tea.Cmd {
	// Auto-ready for solo sessions; start happens after server confirms ready
	if m.IsHost && len(m.Players) == 1 {
		return func() tea.Msg { return ToggleReadyMsg{} }
	}
	return nil
}

// ToggleReadyMsg is emitted when the player wants to toggle readiness.
type ToggleReadyMsg struct{}

// StartGameMsg is emitted when the host wants to start the game.
type StartGameMsg struct{}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		m.err = ""
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "r":
			return m, func() tea.Msg { return ToggleReadyMsg{} }
		case "s":
			if m.IsHost {
				return m, func() tea.Msg { return StartGameMsg{} }
			}
		}
	}

	return m, nil
}

// UpdatePlayer updates or adds a player in the roster.
func (m *Model) UpdatePlayer(info protocol.PlayerInfo) {
	for i, p := range m.Players {
		if p.ID == info.ID {
			m.Players[i] = info
			return
		}
	}
	m.Players = append(m.Players, info)
}

// RemovePlayer removes a player from the roster.
func (m *Model) RemovePlayer(playerID string) {
	for i, p := range m.Players {
		if p.ID == playerID {
			m.Players = append(m.Players[:i], m.Players[i+1:]...)
			return
		}
	}
}

// SetReady updates a player's ready state.
func (m *Model) SetReady(playerID string, ready bool) {
	for i, p := range m.Players {
		if p.ID == playerID {
			m.Players[i].IsReady = ready
			return
		}
	}
}

// AllReady returns true if all connected players are ready.
func (m Model) AllReady() bool {
	for _, p := range m.Players {
		if !p.IsReady {
			return false
		}
	}
	return len(m.Players) > 0
}

// SetError sets an error to display.
func (m *Model) SetError(err string) {
	m.err = err
}

// SetSize updates terminal dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
}

func (m Model) View() string {
	var sb strings.Builder

	title := components.TitleStyle.Render("Lobby")
	code := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214")).Render(m.SessionCode)
	sb.WriteString(fmt.Sprintf("%s\n\n", title))
	sb.WriteString(fmt.Sprintf("  Session Code:  %s\n", code))
	sb.WriteString(fmt.Sprintf("  Share this code with other players to join.\n\n"))

	// Player list
	allReady := true
	for _, p := range m.Players {
		icon := "  "
		if p.ID == m.PlayerID {
			icon = lipgloss.NewStyle().Foreground(lipgloss.Color("86")).Render("> ")
		}

		name := p.DisplayName
		if p.IsHost {
			name += components.SubtleStyle.Render(" (host)")
		}

		ready := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render("[ ]")
		if p.IsReady {
			ready = lipgloss.NewStyle().Foreground(lipgloss.Color("82")).Render("[*]")
		} else {
			allReady = false
		}

		status := ""
		if !p.IsConnected {
			status = components.ErrorStyle.Render(" disconnected")
			allReady = false
		}

		sb.WriteString(fmt.Sprintf("  %s %s %s%s\n", ready, icon, name, status))
	}
	sb.WriteString("\n")

	// Ready count
	readyCount := 0
	for _, p := range m.Players {
		if p.IsReady {
			readyCount++
		}
	}
	sb.WriteString(fmt.Sprintf("  %d/%d ready\n\n", readyCount, len(m.Players)))

	// Controls
	var controls []string
	controls = append(controls, "r: toggle ready")
	if m.IsHost {
		if allReady {
			controls = append(controls, components.ActiveStyle.Render("s: start game"))
		} else {
			controls = append(controls, components.SubtleStyle.Render("s: start game (all must be ready)"))
		}
	}
	controls = append(controls, "ctrl+c: quit")
	sb.WriteString("  " + strings.Join(controls, "  "))

	if m.err != "" {
		sb.WriteString("\n\n  " + components.ErrorStyle.Render(m.err))
	}

	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		sb.String(),
	)
}
