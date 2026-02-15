package connect

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/client/components"
)

// Mode tracks whether user is creating or joining.
type Mode int

const (
	ModeMenu Mode = iota
	ModeCreate
	ModeJoin
)

// ScenarioOption describes a selectable scenario.
type ScenarioOption struct {
	ID   string
	Name string
}

// AvailableScenarios lists the scenarios the user can pick from.
var AvailableScenarios = []ScenarioOption{
	{"sunken_gallery", "Sunken Gallery"},
	{"mineshaft", "The Mineshaft"},
	{"abyss", "The Abyss"},
	{"twin_tunnels", "Twin Tunnels"},
	{"labyrinth", "The Labyrinth"},
	{"dragons_throat", "Dragon's Throat"},
	{"default", "Coral Wall (open water)"},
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
	serverInput   textinput.Model
	nameInput     textinput.Model
	codeInput     textinput.Model
	mode          Mode
	focusIndex    int
	scenarioIndex int // index into AvailableScenarios
	err           string
	connecting    bool
	width         int
	height        int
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
			// Only allow quit while connecting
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
		case "left", "h":
			if m.mode == ModeCreate && m.focusIndex == 2 {
				m.scenarioIndex--
				if m.scenarioIndex < 0 {
					m.scenarioIndex = len(AvailableScenarios) - 1
				}
				return m, nil
			}
		case "right", "l":
			if m.mode == ModeCreate && m.focusIndex == 2 {
				m.scenarioIndex++
				if m.scenarioIndex >= len(AvailableScenarios) {
					m.scenarioIndex = 0
				}
				return m, nil
			}
		case "enter":
			return m.handleEnter()
		}

		// Menu-only key handling (before passing to text inputs)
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

	// Update focused input (only in form modes, not menu)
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
		// case 2: scenario — handled by left/right keys, no text input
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
	maxIdx := 2 // create: server, name, scenario
	if m.mode == ModeJoin {
		maxIdx = 2 // join: server, name, code
	}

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
		// case 2: scenario selector (no text input to focus)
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

	req := ConnectRequest{
		ServerAddr:  addr,
		DisplayName: name,
		Mode:        m.mode,
		ScenarioID:  AvailableScenarios[m.scenarioIndex].ID,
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
	subtitle := components.SubtleStyle.Render("Turn-based multiplayer technical diving simulator")

	var content string

	switch m.mode {
	case ModeMenu:
		content = fmt.Sprintf(
			"%s\n%s\n\n%s\n%s\n\n%s",
			title, subtitle,
			lipgloss.NewStyle().Bold(true).Render("  1) Create Session"),
			lipgloss.NewStyle().Bold(true).Render("  2) Join Session"),
			components.SubtleStyle.Render("  Press 1 or 2 to choose, ctrl+c to quit"),
		)
	case ModeCreate:
		scenarioLabel := AvailableScenarios[m.scenarioIndex].Name
		scenarioLine := fmt.Sprintf("< %s >", scenarioLabel)
		if m.focusIndex == 2 {
			scenarioLine = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205")).Render(scenarioLine)
		}
		content = fmt.Sprintf(
			"%s\n%s\n\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s",
			title, subtitle,
			lipgloss.NewStyle().Bold(true).Render("Create New Session"),
			"Server:", m.serverInput.View(),
			"Name:", m.nameInput.View(),
			"Scenario:", scenarioLine,
			components.SubtleStyle.Render("enter: connect  tab: next field  left/right: scenario  esc: back"),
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
