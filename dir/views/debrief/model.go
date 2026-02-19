package debrief

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/dir/components"
	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// ContinueMsg is emitted when the player wants to return to the connect screen.
type ContinueMsg struct{}

// Model is the debrief phase view.
type Model struct {
	debrief        *protocol.DebriefMsg
	missionResult  *protocol.MissionResult
	width          int
	height         int
}

func New() Model {
	return Model{}
}

// HandleDebrief stores the debrief data for display.
func (m *Model) HandleDebrief(msg protocol.DebriefMsg) {
	m.debrief = &msg
}

// HandleMissionComplete stores the mission result for display.
func (m *Model) HandleMissionComplete(result protocol.MissionResult) {
	m.missionResult = &result
}

// Reset clears debrief state for a new session.
func (m *Model) Reset() {
	m.debrief = nil
	m.missionResult = nil
}

func (m Model) Init() tea.Cmd { return nil }

func (m Model) Update(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c":
			return m, tea.Quit
		case "q":
			return m, tea.Quit
		case "c", "enter":
			return m, func() tea.Msg { return ContinueMsg{} }
		}
	}
	return m, nil
}

func (m Model) View() string {
	if m.debrief == nil {
		content := components.TitleStyle.Render("Debrief") + "\n\n" +
			components.SubtleStyle.Render("Waiting for debrief data...")
		if m.width > 0 && m.height > 0 {
			return lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, content)
		}
		return content
	}

	var sb strings.Builder
	d := m.debrief

	// Mission result banner
	if m.missionResult != nil {
		if m.missionResult.Completed {
			sb.WriteString(components.SuccessStyle.Render("  MISSION COMPLETE!") + "\n")
			sb.WriteString(components.SuccessStyle.Render("  Next mission unlocked!") + "\n")
		} else {
			sb.WriteString(components.ErrorStyle.Render("  MISSION FAILED") + "\n")
			sb.WriteString(components.SubtleStyle.Render(fmt.Sprintf(
				"  Target: %.0fm  Reached: %.0fm",
				m.missionResult.TargetDepthM, m.missionResult.MaxDepthM)) + "\n")
		}
	}

	// Grade
	gradeStyle := components.SuccessStyle
	if d.Grade == "D" || d.Grade == "F" {
		gradeStyle = components.ErrorStyle
	} else if d.Grade == "C" {
		gradeStyle = components.WarningStyle
	}
	sb.WriteString(fmt.Sprintf("  Grade: %s\n\n", gradeStyle.Render(d.Grade)))

	// Outcome header
	outcomeStyle := components.SuccessStyle
	if d.Outcome == "failure" {
		outcomeStyle = components.ErrorStyle
	} else if d.Outcome == "partial" {
		outcomeStyle = components.WarningStyle
	}
	sb.WriteString(components.TitleStyle.Render("Debrief") + "  " +
		outcomeStyle.Render(strings.ToUpper(d.Outcome)) + "\n\n")

	if d.Summary != "" {
		sb.WriteString("  " + d.Summary + "\n\n")
	}

	// Per-diver stats
	for _, diver := range d.Divers {
		nameStyle := components.ActiveStyle
		sb.WriteString("  " + nameStyle.Render(diver.DisplayName) + "\n")
		sb.WriteString(fmt.Sprintf("    Max depth: %.1f m   Avg: %.1f m   Runtime: %.1f min\n",
			diver.MaxDepthM, diver.AvgDepthM, diver.RunTimeMin))
		sb.WriteString(fmt.Sprintf("    Gas used: %.0f L   Max PPO2: %.2f   Peak CNS: %.0f%%\n",
			diver.GasConsumedL, diver.MaxPPO2, diver.PeakCNSPct))
		sb.WriteString(fmt.Sprintf("    Max END: %.0f m   Peak stress: %.0f%%\n",
			diver.MaxENDM, diver.PeakStressPct))
		ascentStyle := lipgloss.NewStyle()
		if diver.MaxAscentMMin > 9 {
			ascentStyle = components.ErrorStyle
		}
		sb.WriteString(fmt.Sprintf("    Max ascent: %s m/min\n",
			ascentStyle.Render(fmt.Sprintf("%.0f", diver.MaxAscentMMin))))

		statusStyle := lipgloss.NewStyle()
		switch diver.FinalStatus {
		case protocol.StatusSurfaced:
			statusStyle = components.SuccessStyle
		case protocol.StatusDead:
			statusStyle = components.ErrorStyle
		}
		sb.WriteString(fmt.Sprintf("    Final status: %s\n", statusStyle.Render(string(diver.FinalStatus))))

		// Violations
		if len(diver.Violations) > 0 {
			sb.WriteString("    Violations:\n")
			for _, v := range diver.Violations {
				vStyle := components.SubtleStyle
				switch v.Severity {
				case protocol.SeverityCritical:
					vStyle = components.ErrorStyle
				case protocol.SeverityDanger:
					vStyle = components.ErrorStyle
				case protocol.SeverityWarning:
					vStyle = components.WarningStyle
				}
				sb.WriteString(fmt.Sprintf("      %s  x%d\n",
					vStyle.Render(v.Description), v.Count))
			}
		}

		// Depth profile spark line
		if len(diver.DepthProfile) > 0 {
			w := m.width
			if w <= 0 {
				w = 80
			}
			profileWidth := w - 16
			if profileWidth < 10 {
				profileWidth = 10
			}

			maxD := 0.0
			for _, p := range diver.DepthProfile {
				if p.DepthM > maxD {
					maxD = p.DepthM
				}
			}

			if maxD > 0 {
				nPoints := len(diver.DepthProfile)
				levels := 16

				// Single row using ▀ with fg/bg colors for 16-level resolution.
				// Upper half (fg) encodes levels 1-8, lower half (bg) encodes levels 9-16.
				sb.WriteString("    Profile: ")
				for col := 0; col < profileWidth; col++ {
					idx := col * nPoints / profileWidth
					if idx >= nPoints {
						idx = nPoints - 1
					}
					lv := int(diver.DepthProfile[idx].DepthM / maxD * float64(levels))
					if lv > levels {
						lv = levels
					}

					if lv <= 0 {
						sb.WriteString(" ")
						continue
					}

					top := lv
					if top > 8 {
						top = 8
					}
					bot := lv - 8
					if bot < 0 {
						bot = 0
					}

					s := lipgloss.NewStyle().Foreground(depthShade(top))
					if bot > 0 {
						s = s.Background(depthShade(bot))
					}
					sb.WriteString(s.Render("▀"))
				}
				sb.WriteString(fmt.Sprintf(" %.0fm\n", maxD))
			}
		}

		sb.WriteString("\n")
	}

	sb.WriteString("  " + components.SubtleStyle.Render("c/enter: continue  q: quit"))

	content := sb.String()
	if m.width > 0 && m.height > 0 {
		return lipgloss.NewStyle().Width(m.width).Height(m.height).Render(content)
	}
	return content
}

func (m *Model) SetSize(w, h int) { m.width = w; m.height = h }

// depthShade maps a level (1-8) to a blue color for the depth profile.
func depthShade(level int) lipgloss.Color {
	shades := [8]string{
		"#003366",
		"#004488",
		"#0055aa",
		"#0066cc",
		"#0077ee",
		"#0088ff",
		"#1199ff",
		"#33bbff",
	}
	return lipgloss.Color(shades[level-1])
}
