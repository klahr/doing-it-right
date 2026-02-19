package diving

import (
	"fmt"
	"math"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/dir/components"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// SetRateMsg is emitted when the player changes their wing input.
type SetRateMsg struct {
	Rate float64
}

// SetLungInputMsg is emitted when the player changes their lung input.
type SetLungInputMsg struct {
	Input float64
}

// CommandMsg is emitted when the player issues a discrete command.
type CommandMsg struct {
	Action protocol.Action
}

// lungReleaseMsg is sent after a delay to simulate key release for lung input.
type lungReleaseMsg struct {
	seq int // matches lungSeq to avoid stale releases
}

// StopAllMsg tells the app to send SetRate(0) and SetLung(0).
type StopAllMsg struct{}

// Model is the diving phase view — the real-time dive computer.
type Model struct {
	// Current state from server ticks
	divers   []protocol.DiverStateView
	playerID string

	wingInput float64 // current wing input: -1=deflate, 0=hold, +1=inflate
	lungInput float64 // current lung input: -1=exhale, 0=neutral, +1=inhale
	lungSeq   int     // sequence number for lung release timeout

	// Dive plan for the slate
	plan *protocol.DivePlan

	// Plan segment tracking (depth-based, not time-based)
	activeSegment int // index into plan.Segments

	// Safety stop tracking
	safetyDepthM   float64 // target depth from plan's safety segment
	safetyDurMin   float64 // planned duration in minutes
	safetyTimeMin  float64 // accumulated time within zone
	safetySkipped  bool    // true if diver left zone without completing the stop
	lastRunTimeMin float64 // previous tick's RunTimeMin for computing deltas

	// Gas switch confirmation
	pendingGas int // -1 = no pending switch, >= 0 = awaiting confirmation

	// Layout
	width  int
	height int
}

func New() Model {
	return Model{pendingGas: -1}
}

// SetPlayerID sets the local player's ID for identifying "your" state.
func (m *Model) SetPlayerID(id string) {
	m.playerID = id
}

// SetPlan sets the dive plan for rendering the slate and resets all dive state.
func (m *Model) SetPlan(plan protocol.DivePlan) {
	m.plan = &plan
	m.activeSegment = 0
	m.safetyTimeMin = 0
	m.safetySkipped = false
	m.lastRunTimeMin = 0
	m.wingInput = 0
	m.lungInput = 0
	m.lungSeq = 0
	m.divers = nil
	m.pendingGas = -1
	// Extract safety stop parameters from plan (heuristic: SegStop at 3–6m depth)
	m.safetyDepthM = 0
	m.safetyDurMin = 0
	for _, seg := range plan.Segments {
		if seg.Type == protocol.SegStop && seg.DepthM >= 3 && seg.DepthM <= 6 {
			m.safetyDepthM = seg.DepthM
			m.safetyDurMin = seg.DurMin
			break
		}
	}
}

// HandleTick processes a tick message from the server.
func (m *Model) HandleTick(msg protocol.TickMsg) {
	m.divers = msg.Divers

	yours := m.yourState()
	if yours == nil {
		return
	}

	// Advance plan segment based on depth + direction
	m.advanceSegment(yours)

	// Accumulate safety stop time when ascending, in zone, and with nitrogen to offgas
	if m.safetyDurMin > 0 {
		delta := yours.RunTimeMin - m.lastRunTimeMin
		inZone := yours.DepthM >= 3.0 && yours.DepthM <= 6.0
		ascending := yours.RateMMin < -0.5
		hasNitrogen := yours.TTSMin > 0
		if delta > 0 && inZone && (ascending || m.safetyTimeMin > 0) && hasNitrogen {
			m.safetyTimeMin += delta
		}
		m.lastRunTimeMin = yours.RunTimeMin
	}
}

// advanceSegment moves the active segment forward when depth-based conditions are met.
func (m *Model) advanceSegment(yours *protocol.DiverStateView) {
	if m.plan == nil {
		return
	}
	segs := m.plan.Segments

	for m.activeSegment < len(segs) {
		seg := segs[m.activeSegment]
		switch seg.Type {
		case protocol.SegDescend:
			// Complete when diver reaches the target depth
			if yours.DepthM >= seg.DepthM {
				m.activeSegment++
				continue
			}
			return
		case protocol.SegStop:
			// Covers bottom, deco, and safety stops.
			// Safety stop (3–6m): complete when diver leaves zone upward
			isSafety := seg.DepthM >= 3 && seg.DepthM <= 6
			if isSafety {
				if yours.DepthM < 3.0 {
					if m.safetyTimeMin < m.safetyDurMin {
						m.safetySkipped = true
					}
					m.activeSegment++
					continue
				}
				return
			}
			// Bottom/deco stop: complete when diver reached ~target and is ascending away
			reachedDepth := yours.MaxDepthM >= seg.DepthM*0.9
			leftDepth := yours.DepthM < seg.DepthM-2.0
			if reachedDepth && leftDepth {
				m.activeSegment++
				continue
			}
			return
		case protocol.SegAscend:
			// Complete when diver reaches or passes above the target depth
			if yours.DepthM <= seg.DepthM {
				m.activeSegment++
				continue
			}
			return
		case protocol.SegSwitch:
			// Gas switches are instantaneous markers
			m.activeSegment++
			continue
		default:
			return
		}
	}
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

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case tea.KeyMsg:
		return m.handleKey(msg)

	case lungReleaseMsg:
		// Only release if this matches the current sequence (no newer press)
		if msg.seq == m.lungSeq {
			m.lungInput = 0
			return m, func() tea.Msg { return SetLungInputMsg{Input: 0} }
		}
		return m, nil
	}
	return m, nil
}

func (m Model) handleKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	// If a gas switch is pending, only g/enter confirm — anything else cancels.
	if m.pendingGas >= 0 {
		switch msg.String() {
		case "g", "enter":
			idx := m.pendingGas
			m.pendingGas = -1
			return m, func() tea.Msg {
				return CommandMsg{Action: protocol.Action{Type: protocol.ActionSwitchGas, GasIndex: idx}}
			}
		default:
			m.pendingGas = -1
			return m, nil
		}
	}

	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit

	case "k", "K", "up":
		// Slide toward inflate: -1 → -0.5 → 0 → 0.5 → 1
		if m.wingInput < 1.0 {
			m.wingInput += 0.5
		}
		rate := m.wingInput
		return m, func() tea.Msg { return SetRateMsg{Rate: rate} }

	case "j", "J", "down":
		// Slide toward deflate: 1 → 0.5 → 0 → -0.5 → -1
		if m.wingInput > -1.0 {
			m.wingInput -= 0.5
		}
		rate := m.wingInput
		return m, func() tea.Msg { return SetRateMsg{Rate: rate} }

	case "h", "H":
		// Exhale — lung input -1; auto-releases after 200ms without repeat
		m.lungInput = -1
		m.lungSeq++
		seq := m.lungSeq
		return m, tea.Batch(
			func() tea.Msg { return SetLungInputMsg{Input: -1} },
			tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return lungReleaseMsg{seq: seq} }),
		)

	case "l", "L":
		// Inhale — lung input +1; auto-releases after 200ms without repeat
		m.lungInput = 1
		m.lungSeq++
		seq := m.lungSeq
		return m, tea.Batch(
			func() tea.Msg { return SetLungInputMsg{Input: 1} },
			tea.Tick(200*time.Millisecond, func(time.Time) tea.Msg { return lungReleaseMsg{seq: seq} }),
		)

	case "0", " ":
		// Stop all
		m.wingInput = 0
		return m, func() tea.Msg { return StopAllMsg{} }

	case "g":
		// Gas switch — first press selects, second confirms
		yours := m.yourState()
		if yours != nil && len(yours.Cylinders) > 1 {
			m.pendingGas = (yours.ActiveGas + 1) % len(yours.Cylinders)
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

	case "!":
		// Abort
		return m, func() tea.Msg {
			return CommandMsg{Action: protocol.Action{Type: protocol.ActionAbort}}
		}
	}

	return m, nil
}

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

	// New depth-only layout: left 60% main, right 40% reference
	leftW := m.width * 60 / 100
	rightW := m.width - leftW - 1

	left := m.viewMain(yours, leftW, m.height)
	right := m.viewReference(yours, rightW, m.height)

	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", right)
}

func (m Model) viewMain(s *protocol.DiverStateView, w, h int) string {
	var sb strings.Builder

	clock := "00:00:00"
	if s != nil {
		totalSec := int(s.RunTimeMin * 60)
		h := totalSec / 3600
		min := (totalSec % 3600) / 60
		sec := totalSec % 60
		clock = fmt.Sprintf("%02d:%02d:%02d", h, min, sec)
	}
	sb.WriteString(components.TitleStyle.Render("DIVE") + "  " + components.SubtleStyle.Render(clock) + "\n")

	if s == nil {
		sb.WriteString(components.SubtleStyle.Render("  Waiting for dive start..."))
		return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
	}

	// Depth — big and prominent
	depthStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	sb.WriteString(fmt.Sprintf("  Depth: %s", depthStyle.Render(fmt.Sprintf("%.1f m", s.DepthM))))
	sb.WriteString(fmt.Sprintf("  (max %.1f)\n", s.MaxDepthM))

	// Velocity
	velStr := "neutral"
	velStyle := components.SubtleStyle
	vel := s.RateMMin
	if vel > 0.5 {
		velStr = fmt.Sprintf("v%.0f m/min", vel)
		velStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	} else if vel < -0.5 {
		absVel := math.Abs(vel)
		velStr = fmt.Sprintf("^%.0f m/min", absVel)
		if absVel > 9 {
			velStyle = components.ErrorStyle
		} else {
			velStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
		}
	}
	sb.WriteString(fmt.Sprintf("  Velocity: %s\n", velStyle.Render(velStr)))

	// Buoyancy + wing state
	buoy := s.BuoyancyKg
	buoyStr := fmt.Sprintf("%.1f kg", buoy)
	buoyStyle := components.SubtleStyle
	if buoy > 0.5 {
		buoyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("75"))
	} else if buoy < -0.5 {
		buoyStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("214"))
	}
	sb.WriteString(fmt.Sprintf("  Buoyancy: %s", buoyStyle.Render(buoyStr)))

	// Wing input slider: ▼▼ ▼ · ▲ ▲▲
	sliderPositions := []string{"▼▼", "▼ ", "· ", "▲ ", "▲▲"}
	sliderIdx := int(m.wingInput*2) + 2 // -1→0, -0.5→1, 0→2, 0.5→3, 1→4
	if sliderIdx < 0 {
		sliderIdx = 0
	}
	if sliderIdx > 4 {
		sliderIdx = 4
	}
	var sliderParts []string
	for i, pos := range sliderPositions {
		if i == sliderIdx {
			sliderParts = append(sliderParts, components.ActiveStyle.Render(pos))
		} else {
			sliderParts = append(sliderParts, components.SubtleStyle.Render(pos))
		}
	}
	sb.WriteString("  Wing: " + strings.Join(sliderParts, " "))

	sb.WriteString("\n")

	// Wing gas gauge
	gaugeBarW := w - 30
	if gaugeBarW < 5 {
		gaugeBarW = 5
	}
	wingPct := 0.0
	if s.WingCapL > 0 {
		wingPct = s.WingGasL / s.WingCapL * 100
	}
	wingFilled := int(float64(gaugeBarW) * wingPct / 100)
	wingFilled = max(0, min(wingFilled, gaugeBarW))
	wingBar := lipgloss.NewStyle().Foreground(lipgloss.Color("75")).Render(strings.Repeat("█", wingFilled))
	wingEmpty := strings.Repeat("░", gaugeBarW-wingFilled)
	sb.WriteString(fmt.Sprintf("  Wing: %4.1f/%4.0f L %s%s\n", s.WingGasL, s.WingCapL, wingBar, wingEmpty))

	// Lung volume gauge — shows min (1.2L) to max (5.5L), neutral at 3.0L
	const lungMinL, lungMaxL, lungNeutralL = 1.2, 5.5, 3.0
	lungRange := lungMaxL - lungMinL
	lungPct := (s.LungVolL - lungMinL) / lungRange
	lungFilled := int(float64(gaugeBarW) * lungPct)
	lungFilled = max(0, min(lungFilled, gaugeBarW))
	neutralPos := int(float64(gaugeBarW) * (lungNeutralL - lungMinL) / lungRange)
	lungColor := lipgloss.Color("75")
	if s.LungVolL < lungNeutralL-0.3 {
		lungColor = lipgloss.Color("214")
	}
	var lungBarParts strings.Builder
	for i := range gaugeBarW {
		if i < lungFilled {
			lungBarParts.WriteString(lipgloss.NewStyle().Foreground(lungColor).Render("█"))
		} else if i == neutralPos {
			lungBarParts.WriteString(components.SubtleStyle.Render("│"))
		} else {
			lungBarParts.WriteString("░")
		}
	}
	sb.WriteString(fmt.Sprintf("  Lung: %3.1f L    %s\n", s.LungVolL, lungBarParts.String()))

	sb.WriteString("\n")

	// Cylinders
	sb.WriteString(components.TitleStyle.Render("GAS") + "\n")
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
		filled = max(0, min(filled, barW))
		bar := lipgloss.NewStyle().Foreground(gasColor).Render(strings.Repeat("█", filled))
		empty := strings.Repeat("░", barW-filled)

		label := fmt.Sprintf("%-7s %3.0f/%3.0f bar", cyl.GasMix.Label, cyl.Pressure, cyl.StartPressure)
		sb.WriteString(fmt.Sprintf("  %s%s %s%s\n", marker, label, bar, empty))
	}

	// Status
	sb.WriteString("\n")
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
	sb.WriteString("  Status: " + statusStr + "\n")

	// Safety stop countdown — only show when ascending and there's nitrogen to offgas
	ascending := s.RateMMin < -0.5
	if m.safetyDurMin > 0 && s.DepthM > 0 && s.TTSMin > 0 {
		inZone := s.DepthM >= 3.0 && s.DepthM <= 6.0
		remaining := m.safetyDurMin - m.safetyTimeMin
		if remaining < 0 {
			remaining = 0
		}

		if m.safetyTimeMin > 0 || (inZone && ascending) {
			stopStyle := components.WarningStyle
			stopLabel := "SAFETY STOP"
			if remaining <= 0 {
				stopStyle = components.SuccessStyle
				stopLabel = "SAFETY STOP COMPLETE"
			} else if !inZone {
				stopStyle = components.ErrorStyle
				stopLabel = "SAFETY STOP (out of zone!)"
			}
			secs := int(remaining * 60)
			sb.WriteString(fmt.Sprintf("  %s %d:%02d\n",
				stopStyle.Render(stopLabel), secs/60, secs%60))
		}
	}

	// Gas switch confirmation prompt
	if m.pendingGas >= 0 && m.pendingGas < len(s.Cylinders) {
		gas := s.Cylinders[m.pendingGas].GasMix
		ppo2 := gas.FO2 * (s.DepthM/10 + 1)
		promptStyle := components.WarningStyle
		label := "SWITCH GAS →"
		extra := ""
		if ppo2 > 1.6 {
			promptStyle = components.ErrorStyle
			label = "⚠ FATAL PPO2"
			extra = fmt.Sprintf(" (%.2f)", ppo2)
		}
		sb.WriteString(fmt.Sprintf("\n  %s %s%s? %s",
			promptStyle.Render(label),
			gas.Label, extra,
			components.SubtleStyle.Render("g/enter=confirm, any=cancel")))
	}

	// Controls help
	sb.WriteString("\n" + components.SubtleStyle.Render("  k:inflate j:deflate g:gas !:abort 0/spc:stop"))

	return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
}

func (m Model) viewReference(s *protocol.DiverStateView, w, h int) string {
	var sb strings.Builder

	// Dive slate with active segment
	sb.WriteString(components.TitleStyle.Render("PLAN") + "\n")

	if m.plan == nil || len(m.plan.Segments) == 0 {
		sb.WriteString(components.SubtleStyle.Render("  No plan loaded") + "\n")
	} else {
		activeIdx := m.activeSegment

		sb.WriteString(components.SubtleStyle.Render("  Type     Depth  Time   Run   Gas") + "\n")
		sb.WriteString(components.SubtleStyle.Render("  " + strings.Repeat("─", w-4)) + "\n")

		maxLines := h/2 - 2
		var runMin float64
		for i, seg := range m.plan.Segments {
			if i >= maxLines {
				break
			}

			runMin += seg.DurMin
			typeStr := components.SegTypeLabel(seg.Type)
			depthStr := components.SegDepthStr(seg)
			durStr := components.SegDurStr(seg)
			runStr := components.FmtMMSS(runMin)
			gasStr := "?"
			if seg.Gas < len(m.plan.Cylinders) {
				gasStr = m.plan.Cylinders[seg.Gas].GasMix.Label
			}

			marker := "  "
			style := lipgloss.NewStyle()
			isSafety := seg.Type == protocol.SegStop && seg.DepthM >= 3 && seg.DepthM <= 6
			if i < activeIdx || (s != nil && s.Status == protocol.StatusSurfaced) {
				style = components.SubtleStyle
				if isSafety && m.safetySkipped {
					marker = components.ErrorStyle.Render("✗ ")
				} else {
					marker = components.SuccessStyle.Render("✓ ")
				}
			} else if i == activeIdx {
				style = components.ActiveStyle
				marker = components.ActiveStyle.Render("← ")
			}

			line := fmt.Sprintf("  %s%-7s  %5s  %5s %5s  %-7s",
				marker, style.Render(typeStr), style.Render(depthStr), style.Render(durStr), runStr, style.Render(gasStr))
			sb.WriteString(line + "\n")
		}
	}

	sb.WriteString("\n")

	// Instruments
	sb.WriteString(components.TitleStyle.Render("INSTRUMENTS") + "\n")

	if s == nil {
		sb.WriteString(components.SubtleStyle.Render("  Waiting..."))
		return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
	}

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

	// NDL — always visible
	ndlStyle := lipgloss.NewStyle()
	if s.NDLMin <= 5 && s.NDLMin > 0 {
		ndlStyle = components.WarningStyle
	} else if s.NDLMin <= 0 {
		ndlStyle = components.ErrorStyle
	}
	sb.WriteString(fmt.Sprintf("  NDL: %s min\n", ndlStyle.Render(fmt.Sprintf("%.0f", s.NDLMin))))

	if s.CeilingM > 0 {
		sb.WriteString(components.ErrorStyle.Render(
			fmt.Sprintf("  DECO  Ceil: %.0fm  TTS: %.0f min", s.CeilingM, s.TTSMin)) + "\n")
	} else {
		sb.WriteString(fmt.Sprintf("  TTS: %.0f min\n", s.TTSMin))
	}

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

	// Cold + Fatigue
	sb.WriteString(fmt.Sprintf("  Cold: %.0f%%  Fatigue: %.0f%%\n", s.ColdPct, s.FatiguePct))

	return lipgloss.NewStyle().Width(w).Height(h).Render(sb.String())
}


