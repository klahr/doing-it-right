package connect

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/client/components"
	"git.sr.ht/~klahr/doing-it-right/client/save"
)

// Mode tracks whether user is creating or joining.
type Mode int

const (
	ModeMenu Mode = iota
	ModeCreate
	ModeJoin
)

// MissionOption describes a selectable mission in the list.
type MissionOption struct {
	ID       string
	Name     string
	DepthM   float64
	Order    int
	Unlocked bool
	Done     bool
}

// ConnectRequest is sent as a tea.Msg when the user confirms.
type ConnectRequest struct {
	ServerAddr  string
	DisplayName string
	Mode        Mode
	SessionCode string // only for ModeJoin
	ScenarioID  string // only for ModeCreate
}

// Model is the connect screen model.
type Model struct {
	serverInput  textinput.Model
	nameInput    textinput.Model
	codeInput    textinput.Model
	mode         Mode
	focusIndex   int
	missions     []MissionOption
	missionCursor int
	err          string
	connecting   bool
	width        int
	height       int
}

// New creates a new connect view model.
func New() Model {
	si := textinput.New()
	si.Placeholder = "ws://localhost:8080/ws"
	si.CharLimit = 256
	si.Width = 40

	ni := textinput.New()
	ni.Placeholder = "Your Name"
	ni.CharLimit = 32
	ni.Width = 40

	ci := textinput.New()
	ci.Placeholder = "ABC123"
	ci.CharLimit = 6
	ci.Width = 10

	return Model{
		serverInput: si,
		nameInput:   ni,
		codeInput:   ci,
		mode:        ModeMenu,
		focusIndex:  0,
	}
}

// SetMissions populates the mission list with lock/unlock status from save data.
func (m *Model) SetMissions(missions []MissionOption) {
	m.missions = missions
	// Position cursor at first unlocked, incomplete mission
	for i, mi := range m.missions {
		if mi.Unlocked && !mi.Done {
			m.missionCursor = i
			return
		}
	}
}

// SetSaveData pre-fills name and server from save data.
func (m *Model) SetSaveData(s save.SaveData) {
	if s.PlayerName != "" {
		m.nameInput.SetValue(s.PlayerName)
	}
	if s.ServerAddr != "" {
		m.serverInput.SetValue(s.ServerAddr)
	}
}

func (m Model) Init() tea.Cmd {
	return textinput.Blink
}

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		if m.connecting {
			if msg.String() == "ctrl+c" {
				return m, tea.Quit
			}
			return m, nil
		}

		m.err = ""
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "esc":
			if m.mode != ModeMenu {
				m.mode = ModeMenu
				m.focusIndex = 0
				return m, nil
			}
		case "tab", "shift+tab":
			if m.mode != ModeMenu {
				return m.cycleFocus(msg.String() == "shift+tab"), nil
			}
		case "up", "k":
			if m.mode == ModeCreate && m.focusIndex == 2 {
				if m.missionCursor > 0 {
					m.missionCursor--
				}
				return m, nil
			}
		case "down", "j":
			if m.mode == ModeCreate && m.focusIndex == 2 {
				if m.missionCursor < len(m.missions)-1 {
					m.missionCursor++
				}
				return m, nil
			}
		case "enter":
			return m.handleEnter()
		}

		// Menu-only key handling
		if m.mode == ModeMenu {
			switch msg.String() {
			case "1":
				m.mode = ModeCreate
				m.focusIndex = 0
				m.updateFocus()
				return m, nil
			case "2":
				m.mode = ModeJoin
				m.focusIndex = 0
				m.updateFocus()
				return m, nil
			}
			return m, nil
		}
	}

	// Update focused input
	if m.mode == ModeMenu || m.connecting {
		return m, nil
	}
	var cmd tea.Cmd
	switch m.mode {
	case ModeCreate:
		switch m.focusIndex {
		case 0:
			m.serverInput, cmd = m.serverInput.Update(msg)
		case 1:
			m.nameInput, cmd = m.nameInput.Update(msg)
		}
	case ModeJoin:
		switch m.focusIndex {
		case 0:
			m.serverInput, cmd = m.serverInput.Update(msg)
		case 1:
			m.nameInput, cmd = m.nameInput.Update(msg)
		case 2:
			m.codeInput, cmd = m.codeInput.Update(msg)
		}
	}
	return m, cmd
}

func (m *Model) cycleFocus(reverse bool) Model {
	maxIdx := 2
	if reverse {
		m.focusIndex--
		if m.focusIndex < 0 {
			m.focusIndex = maxIdx
		}
	} else {
		m.focusIndex++
		if m.focusIndex > maxIdx {
			m.focusIndex = 0
		}
	}
	m.updateFocus()
	return *m
}

func (m *Model) updateFocus() {
	m.serverInput.Blur()
	m.nameInput.Blur()
	m.codeInput.Blur()

	switch m.mode {
	case ModeCreate:
		switch m.focusIndex {
		case 0:
			m.serverInput.Focus()
		case 1:
			m.nameInput.Focus()
		}
	case ModeJoin:
		switch m.focusIndex {
		case 0:
			m.serverInput.Focus()
		case 1:
			m.nameInput.Focus()
		case 2:
			m.codeInput.Focus()
		}
	}
}

func (m Model) handleEnter() (Model, tea.Cmd) {
	if m.mode == ModeMenu {
		return m, nil
	}

	addr := m.serverInput.Value()
	if addr == "" {
		addr = "ws://localhost:8080/ws"
	}
	name := strings.TrimSpace(m.nameInput.Value())
	if name == "" {
		m.err = "Name is required"
		return m, nil
	}

	scenarioID := ""
	if m.mode == ModeCreate {
		if len(m.missions) > 0 {
			mi := m.missions[m.missionCursor]
			if !mi.Unlocked {
				m.err = "That mission is locked"
				return m, nil
			}
			scenarioID = mi.ID
		}
	}

	req := ConnectRequest{
		ServerAddr:  addr,
		DisplayName: name,
		Mode:        m.mode,
		ScenarioID:  scenarioID,
	}

	if m.mode == ModeJoin {
		code := strings.TrimSpace(strings.ToUpper(m.codeInput.Value()))
		if code == "" {
			m.err = "Session code is required"
			return m, nil
		}
		req.SessionCode = code
	}

	m.connecting = true
	return m, func() tea.Msg { return req }
}

func (m Model) View() string {
	title := components.TitleStyle.Render("Doing It Right")
	subtitle := components.SubtleStyle.Render("Technical diving simulator")

	var content string

	switch m.mode {
	case ModeMenu:
		content = fmt.Sprintf(
			"%s\n%s\n\n%s\n%s\n\n%s",
			title, subtitle,
			lipgloss.NewStyle().Bold(true).Render("  1) Start Mission"),
			lipgloss.NewStyle().Bold(true).Render("  2) Join Session"),
			components.SubtleStyle.Render("  Press 1 or 2 to choose, ctrl+c to quit"),
		)
	case ModeCreate:
		missionList := m.viewMissionList()
		content = fmt.Sprintf(
			"%s\n%s\n\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s",
			title, subtitle,
			lipgloss.NewStyle().Bold(true).Render("Select Mission"),
			"Server:", m.serverInput.View(),
			"Name:", m.nameInput.View(),
			"Mission:", missionList,
			components.SubtleStyle.Render("enter: start  tab: next field  up/down: mission  esc: back"),
		)
	case ModeJoin:
		content = fmt.Sprintf(
			"%s\n%s\n\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s",
			title, subtitle,
			lipgloss.NewStyle().Bold(true).Render("Join Existing Session"),
			"Server:", m.serverInput.View(),
			"Name:", m.nameInput.View(),
			"Session Code:", m.codeInput.View(),
			components.SubtleStyle.Render("enter: connect  tab: next field  esc: back"),
		)
	}

	if m.connecting {
		content += "\n\n" + components.WarningStyle.Render("Connecting...")
	}

	if m.err != "" {
		content += "\n\n" + components.ErrorStyle.Render(m.err)
	}

	return lipgloss.Place(
		m.width, m.height,
		lipgloss.Center, lipgloss.Center,
		content,
	)
}

func (m Model) viewMissionList() string {
	if len(m.missions) == 0 {
		return components.SubtleStyle.Render("  (no missions loaded)")
	}

	isFocused := m.focusIndex == 2

	var sb strings.Builder
	// Show a window of missions around the cursor
	start := m.missionCursor - 3
	if start < 0 {
		start = 0
	}
	end := start + 8
	if end > len(m.missions) {
		end = len(m.missions)
	}

	for i := start; i < end; i++ {
		mi := m.missions[i]
		cursor := "  "
		if isFocused && i == m.missionCursor {
			cursor = components.ActiveStyle.Render("> ")
		}

		statusIcon := "[X]"
		statusLabel := "LOCKED"
		statusStyle := components.SubtleStyle
		if mi.Done {
			statusIcon = "[*]"
			statusLabel = "COMPLETED"
			statusStyle = components.SuccessStyle
		} else if mi.Unlocked {
			statusIcon = "[ ]"
			statusLabel = "UNLOCKED"
			statusStyle = components.ActiveStyle
		}

		line := fmt.Sprintf("%s%s %2d. %-20s %3.0fm  %s",
			cursor, statusIcon, mi.Order, mi.Name, mi.DepthM,
			statusStyle.Render(statusLabel))
		sb.WriteString(line + "\n")
	}

	return sb.String()
}

// SetError sets an error message to display.
func (m *Model) SetError(err string) {
	m.err = err
	m.connecting = false
}

// SetSize updates the terminal dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
}
