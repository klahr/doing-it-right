package diving

import (
	"fmt"
	"math"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/client/components"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// SetRateMsg is emitted when the player changes their wing input.
type SetRateMsg struct {
	Rate float64
}

// SetSwimMsg is emitted when the player changes their swim input.
type SetSwimMsg struct {
	Input float64
}

// CommandMsg is emitted when the player issues a discrete command.
type CommandMsg struct {
	Action protocol.Action
}

// Model is the diving phase view — the real-time dive computer.
type Model struct {
	// Current state from server ticks
	tick      int
	divers    []protocol.DiverStateView
	treasures []protocol.TreasureState
	playerID  string
	wingInput float64 // current wing input: -1=deflate, 0=hold, +1=inflate
	swimInput float64 // current swim input: -1=back, 0=stop, +1=forward

	// Scenario data
	cave *protocol.CaveMap
	plan *protocol.DivePlan

	// Layout
	width  int
	height int
}

func New() Model {
	return Model{}
}

// SetPlayerID sets the local player's ID for identifying "your" state.
func (m *Model) SetPlayerID(id string) {
	m.playerID = id
}

// SetPlan sets the dive plan for rendering the slate.
func (m *Model) SetPlan(plan protocol.DivePlan) {
	m.plan = &plan
}

// SetCave sets the cave map for cave rendering.
func (m *Model) SetCave(cave *protocol.CaveMap) {
	m.cave = cave
}

// HandleTick processes a tick message from the server.
func (m *Model) HandleTick(msg protocol.TickMsg) {
	m.tick = msg.Tick
	m.divers = msg.Divers
	m.treasures = msg.Treasures
}

// yourState returns the local player's diver state, or nil.
func (m Model) yourState() *protocol.DiverStateView {
	for i := range m.divers {
		if m.divers[i].PlayerID == m.playerID {
			return &m.divers[i]
		}
	}
	return nil
}

// teamStates returns all diver states except the local player.
func (m Model) teamStates() []protocol.DiverStateView {
	var team []protocol.DiverStateView
	for _, d := range m.divers {
		if d.PlayerID != m.playerID {
			team = append(team, d)
		}
	}
	return team
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit

	case "k", "K", "up":
		// Cycle inflate: off → normal → fast → off
		switch {
		case m.wingInput == 0.5:
			m.wingInput = 1.0
		case m.wingInput == 1.0:
			m.wingInput = 0
		default:
			m.wingInput = 0.5
		}
		return m, func() tea.Msg { return SetRateMsg{Rate: m.wingInput} }

	case "j", "J", "down":
		// Cycle deflate: off → normal → fast → off
		switch {
		case m.wingInput == -0.5:
			m.wingInput = -1.0
		case m.wingInput == -1.0:
			m.wingInput = 0
		default:
			m.wingInput = -0.5
		}
		return m, func() tea.Msg { return SetRateMsg{Rate: m.wingInput} }

	case "left":
		// Stop wing
		m.wingInput = 0
		return m, func() tea.Msg { return SetRateMsg{Rate: 0} }

	case "l", "right":
		// Toggle swim forward
		if m.swimInput > 0 {
			m.swimInput = 0
		} else {
			m.swimInput = 1.0
		}
		return m, func() tea.Msg { return SetSwimMsg{Input: m.swimInput} }

	case "h":
		// Toggle swim backward
		if m.swimInput < 0 {
			m.swimInput = 0
		} else {
			m.swimInput = -1.0
		}
		return m, func() tea.Msg { return SetSwimMsg{Input: m.swimInput} }

	case "0", " ":
		// Stop wing + stop swim
		m.wingInput = 0
		m.swimInput = 0
		return m, func() tea.Msg {
			// Emit both messages — the app will handle routing
			return StopAllMsg{}
		}

	case "g":
		// Gas switch — cycle to next cylinder
		yours := m.yourState()
		if yours != nil && len(yours.Cylinders) > 1 {
			next := (yours.ActiveGas + 1) % len(yours.Cylinders)
			return m, func() tea.Msg {
				return CommandMsg{Action: protocol.Action{Type: protocol.ActionSwitchGas, GasIndex: next}}
			}
		}
		return m, nil

	case "d":
		// Deploy DSMB
		return m, func() tea.Msg {
			return CommandMsg{Action: protocol.Action{Type: protocol.ActionDeployDSMB}}
		}

	case "b":
		// Signal buddy
		return m, func() tea.Msg {
			return CommandMsg{Action: protocol.Action{Type: protocol.ActionSignalBuddy}}
		}

	case "e":
		// Grab nearest treasure
		return m, func() tea.Msg {
			return CommandMsg{Action: protocol.Action{Type: protocol.ActionAttach}}
		}

	case "E":
		// Drop all carried treasure
		return m, func() tea.Msg {
			return CommandMsg{Action: protocol.Action{Type: protocol.ActionDetach}}
		}

	case "!":
		// Abort
		return m, func() tea.Msg {
			return CommandMsg{Action: protocol.Action{Type: protocol.ActionAbort}}
		}
	}

	return m, nil
}

// StopAllMsg tells the app to send both SetRate(0) and SetSwim(0).
type StopAllMsg struct{}

// SetSize updates terminal dimensions.
func (m *Model) SetSize(w, h int) {
	m.width = w
	m.height = h
}

func (m Model) View() string {
	if m.width < 60 || m.height < 15 {
		return "Terminal too small (need 60x15+)"
	}

	yours := m.yourState()
	team := m.teamStates()

	// If cave is present, use the cave layout
	if m.cave != nil {
		return m.viewCaveLayout(yours, team)
	}

	// No cave: keep the existing 2x2 layout
	return m.viewOpenWaterLayout(yours, team)
}

func (m Model) viewCaveLayout(yours *protocol.DiverStateView, team []protocol.DiverStateView) string {
	// Cave layout: cave view on top (~55%), instruments + team below (~45%)
	caveH := m.height * 55 / 100
	if caveH < 5 {
		caveH = 5
	}
	bottomH := m.height - caveH - 1

	// Cave view (full width)
	caveView := renderCave(m.cave, yours, team, m.treasures, m.width, caveH)

	// Bottom: instruments on the left, team/wing on the right
	halfW := m.width / 2
	botLeft := m.viewInstruments(yours, halfW-1, bottomH)
	botRight := m.viewCaveControls(yours, team, m.width-halfW, bottomH)

	botRow := lipgloss.JoinHorizontal(lipgloss.Top, botLeft, " ", botRight)

	return caveView + "\n" + botRow
}

func (m Model) viewOpenWaterLayout(yours *protocol.DiverStateView, team []protocol.DiverStateView) string {
	halfW := m.width / 2
	panelH := m.height/2 - 1

	topLeft := m.viewYourState(yours, halfW-1, panelH)
	topRight := m.viewTeamState(team, m.width-halfW, panelH)
	botLeft := m.viewRateControl(yours, halfW-1, m.height-panelH-2)
	botRight := m.viewPlan(m.width-halfW, m.height-panelH-2)

	topRow := lipgloss.JoinHorizontal(lipgloss.Top, topLeft, " ", topRight)
	botRow := lipgloss.JoinHorizontal(lipgloss.Top, botLeft, " ", botRight)

	return topRow + "\n" + botRow
}

// viewInstruments shows compact instruments panel for cave layout.
func (m Model) viewInstruments(s *protocol.DiverStateView, w, h int) string {
	var sb strings.Builder

	sb.WriteString(components.TitleStyle.Render("INSTRUMENTS") + "\n")

	if s == nil {
		sb.WriteString(components.SubtleStyle.Render("  Waiting..."))
		return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
	}

	// Depth + position
	depthStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	sb.WriteString(fmt.Sprintf("  Depth: %s  Pos: %.0fm\n",
		depthStyle.Render(fmt.Sprintf("%.1fm", s.DepthM)), s.PosM))

	// Velocity
	velStr := "neutral"
	vel := s.RateMMin
	if vel > 0.5 {
		velStr = fmt.Sprintf("v%.0f m/min", vel)
	} else if vel < -0.5 {
		velStr = fmt.Sprintf("^%.0f m/min", math.Abs(vel))
	}
	swimStr := ""
	if s.SwimMMin > 1 {
		swimStr = fmt.Sprintf("  Swim: →%.0f m/min", s.SwimMMin)
	} else if s.SwimMMin < -1 {
		swimStr = fmt.Sprintf("  Swim: ←%.0f m/min", math.Abs(s.SwimMMin))
	}
	sb.WriteString(fmt.Sprintf("  Vert: %s%s\n", velStr, swimStr))

	// Gas
	if s.ActiveGas < len(s.Cylinders) {
		cyl := s.Cylinders[s.ActiveGas]
		pct := 0.0
		if cyl.StartPressure > 0 {
			pct = cyl.Pressure / cyl.StartPressure * 100
		}
		gasColor := lipgloss.Color("82")
		if pct < 25 {
			gasColor = lipgloss.Color("196")
		} else if pct < 50 {
			gasColor = lipgloss.Color("214")
		}
		barW := w - 25
		if barW < 5 {
			barW = 5
		}
		filled := int(float64(barW) * pct / 100)
		if filled > barW {
			filled = barW
		}
		bar := lipgloss.NewStyle().Foreground(gasColor).Render(strings.Repeat("█", filled))
		empty := strings.Repeat("░", barW-filled)
		sb.WriteString(fmt.Sprintf("  %s %.0f bar %s%s\n", cyl.GasMix.Label, cyl.Pressure, bar, empty))
	}

	// PPO2 + deco
	ppo2Label := "OK"
	if s.PPO2 > 1.6 {
		ppo2Label = "DANGER"
	} else if s.PPO2 > 1.4 {
		ppo2Label = "HIGH"
	}
	sb.WriteString(fmt.Sprintf("  PPO2: %.2f %s", s.PPO2, ppo2Label))
	if s.CeilingM > 0 {
		sb.WriteString(fmt.Sprintf("  Ceil:%.0fm TTS:%.0fm", s.CeilingM, s.TTSMin))
	} else {
		sb.WriteString(fmt.Sprintf("  NDL:%.0fm", s.NDLMin))
	}
	sb.WriteString("\n")

	// Carrying
	if len(s.Carrying) > 0 {
		sb.WriteString(fmt.Sprintf("  Carrying: %d item(s)\n", len(s.Carrying)))
	}

	// Bumps
	if s.HeadBumps > 0 {
		bumpStyle := components.WarningStyle
		if s.HeadBumps >= 3 {
			bumpStyle = components.ErrorStyle
		}
		sb.WriteString(fmt.Sprintf("  %s\n", bumpStyle.Render(fmt.Sprintf("Bumps: %d", s.HeadBumps))))
	}

	// Silt/visibility
	if s.SiltLevel > 0.1 {
		sb.WriteString(fmt.Sprintf("  Silt: %.0f%%  Vis: %.0fm\n", s.SiltLevel*100, s.VisibilityM))
	}

	// Status
	statusStr := string(s.Status)
	switch s.Status {
	case protocol.StatusOK:
		statusStr = components.SuccessStyle.Render(statusStr)
	case protocol.StatusStressed:
		statusStr = components.WarningStyle.Render(statusStr)
	case protocol.StatusImpaired, protocol.StatusCritical:
		statusStr = components.ErrorStyle.Render(statusStr)
	case protocol.StatusSurfaced:
		statusStr = components.ActiveStyle.Render(statusStr)
	}
	sb.WriteString("  " + statusStr)

	return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
}

// viewCaveControls shows wing/swim controls and team for cave layout.
func (m Model) viewCaveControls(yours *protocol.DiverStateView, team []protocol.DiverStateView, w, h int) string {
	var sb strings.Builder

	sb.WriteString(components.TitleStyle.Render("CONTROLS") + "\n")

	// Wing state
	stateStr := "  HOLD"
	if m.wingInput > 0.75 {
		stateStr = "  INFLATE ▲▲"
	} else if m.wingInput > 0 {
		stateStr = "  INFLATE ▲"
	} else if m.wingInput < -0.75 {
		stateStr = "  DEFLATE ▼▼"
	} else if m.wingInput < 0 {
		stateStr = "  DEFLATE ▼"
	}

	swimStr := ""
	if m.swimInput > 0 {
		swimStr = " + FORWARD →"
	} else if m.swimInput < 0 {
		swimStr = " + BACK ←"
	}
	sb.WriteString(components.SubtleStyle.Render(stateStr+swimStr) + "\n")

	// Wing gas
	if yours != nil {
		wingPct := 0.0
		if yours.WingCapL > 0 {
			wingPct = yours.WingGasL / yours.WingCapL * 100
		}
		gaugeW := w - 20
		if gaugeW < 5 {
			gaugeW = 5
		}
		filled := int(float64(gaugeW) * wingPct / 100)
		if filled > gaugeW {
			filled = gaugeW
		}
		bar := lipgloss.NewStyle().Foreground(lipgloss.Color("75")).Render(strings.Repeat("█", filled))
		empty := strings.Repeat("░", gaugeW-filled)
		sb.WriteString(fmt.Sprintf("  Wing: %s%s %.0f%%\n", bar, empty, wingPct))

		// Buoyancy
		sb.WriteString(fmt.Sprintf("  Buoyancy: %.1f kg\n", yours.BuoyancyKg))
	}

	// Team
	if len(team) > 0 {
		sb.WriteString(components.TitleStyle.Render("TEAM") + "\n")
		for _, t := range team {
			name := t.DisplayName
			if len(name) > 12 {
				name = name[:12]
			}
			sb.WriteString(fmt.Sprintf("  %s %.1fm pos:%.0fm %s\n",
				name, t.DepthM, t.PosM, string(t.Status)))
		}
	}

	// Legend
	sb.WriteString("\n" + components.SubtleStyle.Render("  ◆→←↑↓ you  B buddy  $ treasure"))
	sb.WriteString("\n" + components.SubtleStyle.Render("  ▒▓█ rock  ▼▲ formations  · rubble"))

	// Controls help
	sb.WriteString("\n" + components.SubtleStyle.Render("  k:↑ j:↓ l:→ h:← spc:stop e:grab E:drop"))

	return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
}

func (m Model) viewYourState(s *protocol.DiverStateView, w, h int) string {
	var sb strings.Builder

	tickInfo := fmt.Sprintf("Tick %d", m.tick)
	if s != nil {
		tickInfo += fmt.Sprintf("  %.0f min", s.RunTimeMin)
	}
	sb.WriteString(components.TitleStyle.Render("YOU") + "  " + components.SubtleStyle.Render(tickInfo) + "\n")

	if s == nil {
		sb.WriteString(components.SubtleStyle.Render("  Waiting for dive start..."))
		return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
	}

	// Depth
	depthStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	sb.WriteString(fmt.Sprintf("  Depth: %s", depthStyle.Render(fmt.Sprintf("%.1f m", s.DepthM))))
	sb.WriteString(fmt.Sprintf("  (max %.1f)\n", s.MaxDepthM))

	// Position (if swimming)
	if s.PosM > 0 || s.SwimMMin != 0 {
		sb.WriteString(fmt.Sprintf("  Pos: %.0fm", s.PosM))
		if s.SwimMMin > 1 {
			sb.WriteString(fmt.Sprintf("  →%.0f m/min", s.SwimMMin))
		} else if s.SwimMMin < -1 {
			sb.WriteString(fmt.Sprintf("  ←%.0f m/min", math.Abs(s.SwimMMin)))
		}
		sb.WriteString("\n")
	}

	// Velocity from server state
	velStr := "neutral"
	velStyle := components.SubtleStyle
	vel := s.RateMMin
	if vel > 0.5 {
		velStr = fmt.Sprintf("v%.0f m/min", vel)
		velStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	} else if vel < -0.5 {
		velStr = fmt.Sprintf("^%.0f m/min", math.Abs(vel))
		velStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	}
	sb.WriteString(fmt.Sprintf("  Velocity: %s\n", velStyle.Render(velStr)))

	// Cylinders — show all, mark active
	sb.WriteString("  Cylinders:\n")
	for i, cyl := range s.Cylinders {
		pct := 0.0
		if cyl.StartPressure > 0 {
			pct = cyl.Pressure / cyl.StartPressure * 100
		}
		gasColor := lipgloss.Color("82")
		if pct < 25 {
			gasColor = lipgloss.Color("196")
		} else if pct < 50 {
			gasColor = lipgloss.Color("214")
		}

		marker := "  "
		if i == s.ActiveGas {
			marker = components.ActiveStyle.Render("> ")
		}

		barW := w - 30
		if barW < 5 {
			barW = 5
		}
		filled := int(float64(barW) * pct / 100)
		if filled > barW {
			filled = barW
		}
		bar := lipgloss.NewStyle().Foreground(gasColor).Render(strings.Repeat("█", filled))
		empty := strings.Repeat("░", barW-filled)

		label := fmt.Sprintf("%-7s %3.0f/%3.0f bar", cyl.GasMix.Label, cyl.Pressure, cyl.StartPressure)
		sb.WriteString(fmt.Sprintf("  %s%s %s%s\n", marker, label, bar, empty))
	}

	// Wing gas gauge
	wingPct := 0.0
	if s.WingCapL > 0 {
		wingPct = s.WingGasL / s.WingCapL * 100
	}
	wingBarW := w - 30
	if wingBarW < 5 {
		wingBarW = 5
	}
	wingFilled := int(float64(wingBarW) * wingPct / 100)
	if wingFilled > wingBarW {
		wingFilled = wingBarW
	}
	wingColor := lipgloss.Color("75")
	wingBar := lipgloss.NewStyle().Foreground(wingColor).Render(strings.Repeat("█", wingFilled))
	wingEmpty := strings.Repeat("░", wingBarW-wingFilled)
	wingLabel := fmt.Sprintf("Wing  %4.1f/%4.0f L  ", s.WingGasL, s.WingCapL)
	sb.WriteString(fmt.Sprintf("  %s%s%s\n", wingLabel, wingBar, wingEmpty))

	// PPO2
	ppo2Str := fmt.Sprintf("%.2f", s.PPO2)
	ppo2Style := lipgloss.NewStyle()
	ppo2Label := "OK"
	if s.PPO2 > 1.6 {
		ppo2Style = components.ErrorStyle
		ppo2Label = "DANGER"
	} else if s.PPO2 > 1.4 {
		ppo2Style = components.WarningStyle
		ppo2Label = "HIGH"
	}
	sb.WriteString(fmt.Sprintf("  PPO2: %s (%s)\n", ppo2Style.Render(ppo2Str), ppo2Label))

	// END / Narcosis
	narcLabel := ""
	switch s.Narcosis {
	case protocol.NarcosisMild:
		narcLabel = components.WarningStyle.Render("mild")
	case protocol.NarcosisModerate:
		narcLabel = components.WarningStyle.Render("moderate")
	case protocol.NarcosisSevere:
		narcLabel = components.ErrorStyle.Render("SEVERE")
	}
	endStr := fmt.Sprintf("  END: %.0fm", s.ENDAM)
	if narcLabel != "" {
		endStr += " (" + narcLabel + ")"
	}
	sb.WriteString(endStr + "\n")

	// CNS
	cnsColor := lipgloss.Color("82")
	if s.CNSPct > 80 {
		cnsColor = lipgloss.Color("196")
	} else if s.CNSPct > 50 {
		cnsColor = lipgloss.Color("214")
	}
	sb.WriteString("  " + components.Gauge("CNS", s.CNSPct, w-4, cnsColor) + "\n")

	// Stress
	stressColor := lipgloss.Color("82")
	if s.StressPct > 60 {
		stressColor = lipgloss.Color("196")
	} else if s.StressPct > 30 {
		stressColor = lipgloss.Color("214")
	}
	sb.WriteString("  " + components.Gauge("Stress", s.StressPct, w-4, stressColor) + "\n")

	// Deco info
	if s.CeilingM > 0 || s.NDLMin <= 0 {
		ceilStr := fmt.Sprintf("  Ceil: %.0fm  TTS: %.0f min", s.CeilingM, s.TTSMin)
		sb.WriteString(components.ErrorStyle.Render(ceilStr) + "\n")
	} else {
		sb.WriteString(fmt.Sprintf("  NDL: %.0f min  TTS: %.0f min\n", s.NDLMin, s.TTSMin))
	}

	// Carrying
	if len(s.Carrying) > 0 {
		sb.WriteString(fmt.Sprintf("  Carrying: %d item(s)\n", len(s.Carrying)))
	}

	// Head bumps
	if s.HeadBumps > 0 {
		bumpStyle := components.WarningStyle
		if s.HeadBumps >= 3 {
			bumpStyle = components.ErrorStyle
		}
		sb.WriteString(fmt.Sprintf("  %s\n", bumpStyle.Render(fmt.Sprintf("Bumps: %d", s.HeadBumps))))
	}

	// Status
	statusStr := string(s.Status)
	switch s.Status {
	case protocol.StatusOK:
		statusStr = components.SuccessStyle.Render(statusStr)
	case protocol.StatusStressed:
		statusStr = components.WarningStyle.Render(statusStr)
	case protocol.StatusImpaired, protocol.StatusCritical:
		statusStr = components.ErrorStyle.Render(statusStr)
	case protocol.StatusSurfaced:
		statusStr = components.ActiveStyle.Render(statusStr)
	}
	sb.WriteString("  Status: " + statusStr)

	return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
}

func (m Model) viewTeamState(team []protocol.DiverStateView, w, h int) string {
	var sb strings.Builder
	sb.WriteString(components.TitleStyle.Render("TEAM") + "\n")

	if len(team) == 0 {
		sb.WriteString(components.SubtleStyle.Render("  Solo dive"))
		return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
	}

	for _, t := range team {
		name := t.DisplayName
		if len(name) > 12 {
			name = name[:12]
		}
		sb.WriteString(fmt.Sprintf("  %s\n", components.ActiveStyle.Render(name)))
		sb.WriteString(fmt.Sprintf("    Depth: %.1fm", t.DepthM))
		if t.PosM > 0 {
			sb.WriteString(fmt.Sprintf("  Pos: %.0fm", t.PosM))
		}

		if t.ActiveGas < len(t.Cylinders) {
			cyl := t.Cylinders[t.ActiveGas]
			sb.WriteString(fmt.Sprintf("  Gas: %s %.0f bar\n", cyl.GasMix.Label, cyl.Pressure))
		} else {
			sb.WriteString("\n")
		}

		sb.WriteString(fmt.Sprintf("    PPO2: %.2f  CNS: %.0f%%\n", t.PPO2, t.CNSPct))

		statusStyle := lipgloss.NewStyle()
		switch t.Status {
		case protocol.StatusStressed:
			statusStyle = components.WarningStyle
		case protocol.StatusImpaired, protocol.StatusCritical:
			statusStyle = components.ErrorStyle
		}
		sb.WriteString(fmt.Sprintf("    Status: %s\n", statusStyle.Render(string(t.Status))))
	}

	return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
}

func (m Model) viewRateControl(yours *protocol.DiverStateView, w, h int) string {
	var sb strings.Builder

	sb.WriteString(components.TitleStyle.Render("WING") + "\n")

	// Wing state indicator
	stateStr := "  HOLD"
	stateStyle := components.SubtleStyle
	if m.wingInput > 0.75 {
		stateStr = "  INFLATE ▲▲"
		stateStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	} else if m.wingInput > 0 {
		stateStr = "  INFLATE ▲"
		stateStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	} else if m.wingInput < -0.75 {
		stateStr = "  DEFLATE ▼▼"
		stateStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("214"))
	} else if m.wingInput < 0 {
		stateStr = "  DEFLATE ▼"
		stateStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	}
	sb.WriteString(stateStyle.Render(stateStr) + "\n")

	// Swim state
	if m.swimInput > 0 {
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("82")).Render("  SWIM →") + "\n")
	} else if m.swimInput < 0 {
		sb.WriteString(lipgloss.NewStyle().Foreground(lipgloss.Color("214")).Render("  SWIM ←") + "\n")
	}

	// Actual velocity from server
	if yours != nil {
		vel := yours.RateMMin
		velStr := "  Velocity: neutral"
		if vel > 0.5 {
			velStr = fmt.Sprintf("  Velocity: v%.0f m/min (sinking)", vel)
		} else if vel < -0.5 {
			velStr = fmt.Sprintf("  Velocity: ^%.0f m/min (rising)", math.Abs(vel))
		}
		sb.WriteString(velStr + "\n")

		// Buoyancy
		buoy := yours.BuoyancyKg
		buoyStr := fmt.Sprintf("  Buoyancy: %.1f kg", buoy)
		buoyStyle := components.SubtleStyle
		if buoy > 0.5 {
			buoyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
		} else if buoy < -0.5 {
			buoyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
		}
		sb.WriteString(buoyStyle.Render(buoyStr) + "\n")

		// Wing gas level
		wingPct := 0.0
		if yours.WingCapL > 0 {
			wingPct = yours.WingGasL / yours.WingCapL * 100
		}
		gaugeW := w - 6
		if gaugeW > 0 {
			filled := int(float64(gaugeW) * wingPct / 100)
			if filled > gaugeW {
				filled = gaugeW
			}
			bar := lipgloss.NewStyle().Foreground(lipgloss.Color("75")).Render(strings.Repeat("█", filled))
			empty := strings.Repeat("░", gaugeW-filled)
			sb.WriteString(fmt.Sprintf("  %s%s %.1f/%.0f L\n", bar, empty, yours.WingGasL, yours.WingCapL))
		}
	}

	sb.WriteString("\n")
	sb.WriteString(components.SubtleStyle.Render("  k:↑ j:↓ l:→ h:← spc:stop e:grab E:drop g:gas d:dsmb !:abort"))

	return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
}

func (m Model) viewPlan(w, h int) string {
	var sb strings.Builder
	sb.WriteString(components.TitleStyle.Render("PLAN") + "\n")

	if m.plan == nil || len(m.plan.Segments) == 0 {
		sb.WriteString(components.SubtleStyle.Render("  No plan loaded"))
		return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
	}

	// Determine current segment based on runtime and depth
	yours := m.yourState()
	activeIdx := -1
	if yours != nil {
		activeIdx = m.findActiveSegment(yours)
	}

	// Header
	sb.WriteString(components.SubtleStyle.Render("  Type  Depth  Time  Gas") + "\n")
	sb.WriteString(components.SubtleStyle.Render("  " + strings.Repeat("─", w-4)) + "\n")

	maxLines := h - 4
	for i, seg := range m.plan.Segments {
		if i >= maxLines {
			break
		}

		typeStr := segTypeLabel(seg.Type)
		depthStr := segDepthStr(seg)
		durStr := segDurStr(seg)
		gasStr := "?"
		if seg.Gas < len(m.plan.Cylinders) {
			gasStr = m.plan.Cylinders[seg.Gas].GasMix.Label
		}

		marker := "  "
		style := lipgloss.NewStyle()
		if i < activeIdx || (yours != nil && yours.Status == protocol.StatusSurfaced) {
			// Completed segment
			style = components.SubtleStyle
			marker = components.SuccessStyle.Render("✓ ")
		} else if i == activeIdx {
			// Active segment
			style = components.ActiveStyle
			marker = components.ActiveStyle.Render("← ")
		}

		line := fmt.Sprintf("  %s%-3s  %5s  %4s  %-7s",
			marker, style.Render(typeStr), style.Render(depthStr), style.Render(durStr), style.Render(gasStr))
		sb.WriteString(line + "\n")
	}

	return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
}

// findActiveSegment determines which plan segment is currently active.
func (m Model) findActiveSegment(yours *protocol.DiverStateView) int {
	if m.plan == nil || len(m.plan.Segments) == 0 {
		return -1
	}

	runtime := yours.RunTimeMin

	// Walk through segments, tracking cumulative time
	cumTime := 0.0
	for i, seg := range m.plan.Segments {
		cumTime += seg.DurMin

		// Simple heuristic: if we haven't passed the cumulative time yet,
		// this is our active segment. Also check depth direction.
		if runtime < cumTime {
			return i
		}

		// For zero-duration segments (gas switches), check depth match
		if seg.DurMin == 0 && i+1 < len(m.plan.Segments) {
			continue
		}
	}

	// Past all segments — check if surfaced
	if yours.DepthM <= 0 {
		return len(m.plan.Segments) - 1
	}

	// Default to last segment
	return len(m.plan.Segments) - 1
}

func segTypeLabel(t protocol.SegmentType) string {
	switch t {
	case protocol.SegDescent:
		return "DSC"
	case protocol.SegBottom:
		return "BOT"
	case protocol.SegAscent:
		return "ASC"
	case protocol.SegDeco:
		return "DEC"
	case protocol.SegSafety:
		return "SAF"
	case protocol.SegSurface:
		return "SFC"
	case protocol.SegGas:
		return "GAS"
	default:
		return "???"
	}
}

func segDepthStr(seg protocol.PlanSegment) string {
	switch seg.Type {
	case protocol.SegDescent, protocol.SegAscent, protocol.SegSurface:
		return fmt.Sprintf("→%2.0fm", seg.DepthM)
	default:
		return fmt.Sprintf("%3.0fm", seg.DepthM)
	}
}

func segDurStr(seg protocol.PlanSegment) string {
	if seg.DurMin == 0 {
		return "--"
	}
	return fmt.Sprintf("%.0fm", seg.DurMin)
}
