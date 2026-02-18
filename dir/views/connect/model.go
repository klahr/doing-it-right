package connect

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/dir/components"
	"git.sr.ht/~klahr/doing-it-right/dir/save"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Mode tracks which screen the connect view is showing.
type Mode int

const (
	ModeIntro Mode = iota
	ModeSelect
	ModeFreeDive
)

// MissionOption describes a selectable mission in the list.
type MissionOption struct {
	ID        string
	Name      string
	DepthM    float64
	Order     int
	Unlocked  bool
	Done      bool
	BestGrade string // best grade achieved (A–F), or "" if never completed
}

// ConnectRequest is sent as a tea.Msg when the user confirms mission selection.
type ConnectRequest struct {
	DisplayName   string
	DiverWeightKg float64
	SACRate       float64
	ScenarioID    string
	Scenario      *protocol.Scenario
}

// Model is the connect screen model.
type Model struct {
	nameInput     textinput.Model
	diverWeightKg float64
	sacRate       float64
	mode          Mode
	focusIndex    int // 0=name, 1=weight, 2=sac, 3=missions
	missions      []MissionOption
	missionCursor int
	err           string
	connecting    bool
	width         int
	height        int

	// Free dive config
	fdDepth   float64 // 10–200, step 5
	fdBottom  int     // index into bottomTypes
	fdVis     float64 // 1–30, step 1
	fdCurrent float64 // 0–2.0, step 0.1
	fdTemp    float64 // 5–30, step 1
	fdFocus   int     // which field is focused (0-4)
}

var bottomTypes = []string{"reef", "wall"}

// New creates a new connect view model.
func New() Model {
	ni := textinput.New()
	ni.Placeholder = "Your Name"
	ni.CharLimit = 32
	ni.Width = 40

	return Model{
		nameInput:     ni,
		diverWeightKg: protocol.DefaultDiverWeightKg,
		sacRate:       protocol.DefaultSACRate,
		mode:          ModeIntro,
		focusIndex:    0,
		fdDepth:       30,
		fdVis:         15,
		fdCurrent:     0,
		fdTemp:        22,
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

// SetSaveData pre-fills name from save data.
func (m *Model) SetSaveData(s save.SaveData) {
	if s.PlayerName != "" {
		m.nameInput.SetValue(s.PlayerName)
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
			if m.mode == ModeFreeDive {
				m.mode = ModeSelect
				return m, nil
			}
			if m.mode == ModeSelect {
				m.mode = ModeIntro
				m.focusIndex = 0
				return m, nil
			}
		case "tab", "shift+tab":
			if m.mode == ModeSelect {
				return m.cycleFocus(msg.String() == "shift+tab"), nil
			}
		case "up", "k":
			if m.mode == ModeFreeDive {
				if m.fdFocus > 0 {
					m.fdFocus--
				}
				return m, nil
			}
			if m.mode == ModeSelect && m.focusIndex == 3 {
				if m.missionCursor > 0 {
					m.missionCursor--
				}
				return m, nil
			}
		case "down", "j":
			if m.mode == ModeFreeDive {
				if m.fdFocus < 4 {
					m.fdFocus++
				}
				return m, nil
			}
			if m.mode == ModeSelect && m.focusIndex == 3 {
				if m.missionCursor < len(m.missions)-1 {
					m.missionCursor++
				}
				return m, nil
			}
		case "left", "h":
			if m.mode == ModeFreeDive {
				m.fdAdjust(-1)
				return m, nil
			}
			if m.mode == ModeSelect && m.focusIndex == 1 {
				m.diverWeightKg -= 5
				if m.diverWeightKg < 40 {
					m.diverWeightKg = 40
				}
				return m, nil
			}
			if m.mode == ModeSelect && m.focusIndex == 2 {
				m.sacRate--
				if m.sacRate < 8 {
					m.sacRate = 8
				}
				return m, nil
			}
		case "right", "l":
			if m.mode == ModeFreeDive {
				m.fdAdjust(+1)
				return m, nil
			}
			if m.mode == ModeSelect && m.focusIndex == 1 {
				m.diverWeightKg += 5
				if m.diverWeightKg > 150 {
					m.diverWeightKg = 150
				}
				return m, nil
			}
			if m.mode == ModeSelect && m.focusIndex == 2 {
				m.sacRate++
				if m.sacRate > 30 {
					m.sacRate = 30
				}
				return m, nil
			}
		case "enter":
			return m.handleEnter()
		}

		if m.mode == ModeIntro || m.mode == ModeFreeDive {
			return m, nil
		}
	}

	// Update focused input
	if m.mode == ModeIntro || m.connecting {
		return m, nil
	}
	var cmd tea.Cmd
	if m.focusIndex == 0 {
		m.nameInput, cmd = m.nameInput.Update(msg)
	}
	return m, cmd
}

func (m *Model) cycleFocus(reverse bool) Model {
	maxIdx := 3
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
	m.nameInput.Blur()
	if m.focusIndex == 0 {
		m.nameInput.Focus()
	}
}

func (m *Model) fdAdjust(dir int) {
	switch m.fdFocus {
	case 0: // depth: 10–200, step 5
		m.fdDepth += float64(dir) * 5
		if m.fdDepth < 10 {
			m.fdDepth = 10
		}
		if m.fdDepth > 200 {
			m.fdDepth = 200
		}
	case 1: // bottom type
		m.fdBottom += dir
		if m.fdBottom < 0 {
			m.fdBottom = len(bottomTypes) - 1
		}
		if m.fdBottom >= len(bottomTypes) {
			m.fdBottom = 0
		}
	case 2: // visibility: 1–30, step 1
		m.fdVis += float64(dir)
		if m.fdVis < 1 {
			m.fdVis = 1
		}
		if m.fdVis > 30 {
			m.fdVis = 30
		}
	case 3: // current: 0–2.0, step 0.1
		m.fdCurrent += float64(dir) * 0.1
		if m.fdCurrent < 0 {
			m.fdCurrent = 0
		}
		if m.fdCurrent > 2.0 {
			m.fdCurrent = 2.0
		}
	case 4: // temp: 5–30, step 1
		m.fdTemp += float64(dir)
		if m.fdTemp < 5 {
			m.fdTemp = 5
		}
		if m.fdTemp > 30 {
			m.fdTemp = 30
		}
	}
}

func (m *Model) buildFreeDiveScenario() *protocol.Scenario {
	// All gas presets as cylinders, first one active
	cyls := make([]protocol.CylinderState, len(protocol.GasPresets))
	for i, p := range protocol.GasPresets {
		cyls[i] = protocol.MakeCylinder(p)
		if i == 0 {
			cyls[i].IsActive = true
		}
	}

	bt := bottomTypes[m.fdBottom]
	surfTemp := m.fdTemp
	bottomTemp := surfTemp - m.fdDepth*0.1 // rough thermocline
	if bottomTemp < 2 {
		bottomTemp = 2
	}

	return &protocol.Scenario{
		ID:           "free_dive",
		Name:         "Free Dive",
		Description:  "Custom free dive session.",
		TargetDepthM: m.fdDepth,
		MaxDepthM:    m.fdDepth + 10,
		BottomType:   bt,
		VisibilityM:  m.fdVis,
		CurrentKnots: m.fdCurrent,
		TempProfile: []protocol.TemperatureProfile{
			{DepthM: 0, TemperatureC: surfTemp},
			{DepthM: m.fdDepth + 10, TemperatureC: bottomTemp},
		},
		AvailableCylinders: cyls,
		AvailableGear:      protocol.GearPresets,
	}
}

func (m Model) handleEnter() (Model, tea.Cmd) {
	if m.mode == ModeIntro {
		m.mode = ModeSelect
		m.focusIndex = 0
		m.updateFocus()
		return m, nil
	}

	if m.mode == ModeFreeDive {
		name := strings.TrimSpace(m.nameInput.Value())
		if name == "" {
			m.err = "Name is required"
			return m, nil
		}
		req := ConnectRequest{
			DisplayName:   name,
			DiverWeightKg: m.diverWeightKg,
			SACRate:       m.sacRate,
			Scenario:      m.buildFreeDiveScenario(),
		}
		m.connecting = true
		return m, func() tea.Msg { return req }
	}

	name := strings.TrimSpace(m.nameInput.Value())
	if name == "" {
		m.err = "Name is required"
		return m, nil
	}

	scenarioID := ""
	if len(m.missions) > 0 {
		mi := m.missions[m.missionCursor]
		if !mi.Unlocked {
			m.err = "That mission is locked"
			return m, nil
		}
		// Free Dive entry — transition to config screen
		if mi.ID == "free_dive" {
			m.mode = ModeFreeDive
			m.fdFocus = 0
			return m, nil
		}
		scenarioID = mi.ID
	}

	req := ConnectRequest{
		DisplayName:   name,
		DiverWeightKg: m.diverWeightKg,
		SACRate:       m.sacRate,
		ScenarioID:    scenarioID,
	}

	m.connecting = true
	return m, func() tea.Msg { return req }
}

var asciiTitle = lipgloss.NewStyle().Foreground(lipgloss.Color("62")).Bold(true).Render(`
    ____  ____  _____   ________   __________
   / __ \/ __ \/  _/ | / / ____/  /  _/_  __/
  / / / / / / // //  |/ / / __    / /  / /
 / /_/ / /_/ // // /|  / /_/ /  _/ /  / /
/_____/\____/___/_/ |_/\____/  /___/ /_/

       ____  __________  __  __________
      / __ \/  _/ ____/ / / / /_  __/ /
     / /_/ // // / __  / /_/ / / / / /
    / _, _// // /_/ / / __  / / / /_/
   /_/ |_/___/\____/ /_/ /_/ /_/ (_)`)

func (m Model) View() string {
	var content string

	switch m.mode {
	case ModeIntro:
		content = fmt.Sprintf(
			"%s\n\n%s\n\n%s",
			asciiTitle,
			components.SubtleStyle.Render("  Technical diving simulator"),
			components.SubtleStyle.Render("  Press enter to start, ctrl+c to quit"),
		)
	case ModeSelect:
		title := components.TitleStyle.Render("Doing It Right")
		subtitle := components.SubtleStyle.Render("Technical diving simulator")
		missionList := m.viewMissionList()
		weightStr := fmt.Sprintf("%.0f kg", m.diverWeightKg)
		if m.focusIndex == 1 {
			weightStr = components.ActiveStyle.Render(weightStr) + "  " +
				components.SubtleStyle.Render("←→: adjust")
		}
		sacStr := fmt.Sprintf("%.0f L/min", m.sacRate)
		if m.focusIndex == 2 {
			sacStr = components.ActiveStyle.Render(sacStr) + "  " +
				components.SubtleStyle.Render("←→: adjust")
		}
		content = fmt.Sprintf(
			"%s\n%s\n\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s\n%s\n\n%s",
			title, subtitle,
			lipgloss.NewStyle().Bold(true).Render("Select Mission"),
			"Name:", m.nameInput.View(),
			"Weight:", weightStr,
			"SAC Rate:", sacStr,
			"Mission:", missionList,
			components.SubtleStyle.Render("enter: start  tab: next field  up/down: mission  esc: back"),
		)
	case ModeFreeDive:
		content = m.viewFreeDive()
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

	isFocused := m.focusIndex == 3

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

		if mi.ID == "free_dive" {
			line := fmt.Sprintf("%s    %2d. %s",
				cursor, mi.Order, components.ActiveStyle.Render(mi.Name))
			sb.WriteString(line + "\n")
			continue
		}

		statusIcon := "[X]"
		suffix := components.SubtleStyle.Render("LOCKED")
		if mi.Done {
			statusIcon = "[*]"
			if mi.BestGrade != "" {
				suffix = components.SuccessStyle.Render(mi.BestGrade)
			} else {
				suffix = components.SuccessStyle.Render("DONE")
			}
		} else if mi.Unlocked {
			statusIcon = "[ ]"
			suffix = ""
		}

		line := fmt.Sprintf("%s%s %2d. %-20s %3.0fm  %s",
			cursor, statusIcon, mi.Order, mi.Name, mi.DepthM, suffix)
		sb.WriteString(line + "\n")
	}

	return sb.String()
}

func (m Model) viewFreeDive() string {
	title := components.TitleStyle.Render("Free Dive")
	subtitle := components.SubtleStyle.Render("Configure your environment")

	fields := []struct {
		label string
		value string
	}{
		{"Depth", fmt.Sprintf("%.0f m", m.fdDepth)},
		{"Bottom", bottomTypes[m.fdBottom]},
		{"Visibility", fmt.Sprintf("%.0f m", m.fdVis)},
		{"Current", fmt.Sprintf("%.1f kn", m.fdCurrent)},
		{"Temperature", fmt.Sprintf("%.0f °C", m.fdTemp)},
	}

	var sb strings.Builder
	for i, f := range fields {
		cursor := "  "
		if i == m.fdFocus {
			cursor = components.ActiveStyle.Render("> ")
		}
		sb.WriteString(fmt.Sprintf("%s%-14s  %s\n", cursor, f.label, f.value))
	}

	return fmt.Sprintf(
		"%s\n%s\n\n%s\n%s",
		title, subtitle,
		sb.String(),
		components.SubtleStyle.Render("up/down: field  left/right: adjust  enter: dive  esc: back"),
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
