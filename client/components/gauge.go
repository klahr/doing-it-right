package components

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// Gauge renders a horizontal bar gauge with label and percentage.
func Gauge(label string, pct float64, width int, color lipgloss.Color) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}

	barWidth := width - len(label) - 8 // label + space + [ + ] + space + "100%"
	if barWidth < 5 {
		barWidth = 5
	}

	filled := int(float64(barWidth) * pct / 100)
	if filled > barWidth {
		filled = barWidth
	}

	bar := lipgloss.NewStyle().Foreground(color).Render(strings.Repeat("█", filled))
	empty := strings.Repeat("░", barWidth-filled)

	return fmt.Sprintf("%s [%s%s] %3.0f%%", label, bar, empty, pct)
}
