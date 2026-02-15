package components

import (
	"github.com/charmbracelet/lipgloss"
)

var statusBarStyle = lipgloss.NewStyle().
	Background(lipgloss.Color("236")).
	Foreground(lipgloss.Color("252")).
	Padding(0, 1)

// StatusBar renders a bottom status bar with connection state, phase, and key hints.
func StatusBar(connected bool, phase, keys string, width int) string {
	connStr := "● Connected"
	connStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("82"))
	if !connected {
		connStr = "○ Disconnected"
		connStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("196"))
	}

	left := connStyle.Render(connStr)
	if phase != "" {
		left += "  " + lipgloss.NewStyle().Foreground(lipgloss.Color("62")).Render(phase)
	}
	right := lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Render(keys)

	gap := width - lipgloss.Width(left) - lipgloss.Width(right) - 2
	if gap < 1 {
		gap = 1
	}
	spaces := lipgloss.NewStyle().Width(gap).Render("")

	return statusBarStyle.Width(width).Render(left + spaces + right)
}
