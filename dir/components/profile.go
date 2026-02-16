package components

import (
	"fmt"
	"math"
	"strings"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// DepthProfile renders an ASCII depth profile chart.
func DepthProfile(records []protocol.DepthRecord, width, height int) string {
	if len(records) == 0 || width < 10 || height < 3 {
		return "(no profile data)"
	}

	// Find ranges
	var maxDepth, maxTime float64
	for _, r := range records {
		if r.DepthM > maxDepth {
			maxDepth = r.DepthM
		}
		if r.TimeMin > maxTime {
			maxTime = r.TimeMin
		}
	}
	if maxDepth == 0 {
		maxDepth = 1
	}
	if maxTime == 0 {
		maxTime = 1
	}

	// Build grid (surface at top, max depth at bottom)
	labelW := len(fmt.Sprintf("%.0fm", maxDepth)) + 1
	plotW := width - labelW - 1
	plotH := height - 2 // leave room for time axis

	if plotW < 5 {
		plotW = 5
	}
	if plotH < 3 {
		plotH = 3
	}

	grid := make([][]rune, plotH)
	for i := range grid {
		grid[i] = make([]rune, plotW)
		for j := range grid[i] {
			grid[i][j] = ' '
		}
	}

	// Plot points
	for _, r := range records {
		x := int(math.Round(r.TimeMin / maxTime * float64(plotW-1)))
		y := int(math.Round(r.DepthM / maxDepth * float64(plotH-1)))
		if x >= 0 && x < plotW && y >= 0 && y < plotH {
			grid[y][x] = '█'
		}
	}

	// Connect with lines (simple: fill between consecutive points)
	for i := 1; i < len(records); i++ {
		x1 := int(math.Round(records[i-1].TimeMin / maxTime * float64(plotW-1)))
		y1 := int(math.Round(records[i-1].DepthM / maxDepth * float64(plotH-1)))
		x2 := int(math.Round(records[i].TimeMin / maxTime * float64(plotW-1)))
		y2 := int(math.Round(records[i].DepthM / maxDepth * float64(plotH-1)))

		steps := abs(x2-x1) + abs(y2-y1)
		if steps == 0 {
			continue
		}
		for s := range steps + 1 {
			t := float64(s) / float64(steps)
			x := int(math.Round(float64(x1) + t*float64(x2-x1)))
			y := int(math.Round(float64(y1) + t*float64(y2-y1)))
			if x >= 0 && x < plotW && y >= 0 && y < plotH {
				if grid[y][x] == ' ' {
					grid[y][x] = '·'
				}
			}
		}
	}

	// Render
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("%*s│\n", labelW, "0m"))
	for i, row := range grid {
		depth := maxDepth * float64(i+1) / float64(plotH)
		if i == plotH-1 || i == plotH/2 {
			sb.WriteString(fmt.Sprintf("%*s│%s\n", labelW, fmt.Sprintf("%.0fm", depth), string(row)))
		} else {
			sb.WriteString(fmt.Sprintf("%*s│%s\n", labelW, "", string(row)))
		}
	}
	// Time axis
	sb.WriteString(fmt.Sprintf("%*s└%s\n", labelW, "", strings.Repeat("─", plotW)))
	sb.WriteString(fmt.Sprintf("%*s 0%*s%.0fmin\n", labelW, "", plotW-5, "", maxTime))

	return sb.String()
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
