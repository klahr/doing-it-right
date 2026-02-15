package diving

import (
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

var (
	rockDeep  = lipgloss.NewStyle().Foreground(lipgloss.Color("236"))
	rockMid   = lipgloss.NewStyle().Foreground(lipgloss.Color("240"))
	rockEdge  = lipgloss.NewStyle().Foreground(lipgloss.Color("245"))
	fogStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("237"))
	waterLit  = lipgloss.NewStyle().Foreground(lipgloss.Color("24"))
	waterDark = lipgloss.NewStyle().Foreground(lipgloss.Color("17"))

	diverStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("82"))
	buddyStyle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("75"))
	treasureStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("220"))
	siltStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("130"))
	surfaceStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("39"))
	skyStyle      = lipgloss.NewStyle().Foreground(lipgloss.Color("17"))
	stalStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("243"))
	sandStyle     = lipgloss.NewStyle().Foreground(lipgloss.Color("180"))
	seabedStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("94"))
)

// rawHash returns a deterministic integer hash for a given seed.
func rawHash(n int) int {
	n = ((n >> 16) ^ n) * 0x45d9f3b
	n = ((n >> 16) ^ n) * 0x45d9f3b
	n = (n >> 16) ^ n
	if n < 0 {
		n = -n
	}
	return n
}

// smoothNoise returns smooth, continuous noise in [0, 1] at a world position.
// freq controls the spatial frequency, seed decorrelates different noise channels.
func smoothNoise(posM, freq float64, seed int) float64 {
	scaled := posM * freq
	i := int(math.Floor(scaled))
	f := scaled - float64(i)
	// Smoothstep interpolation
	f = f * f * (3 - 2*f)
	a := float64(rawHash(i+seed)%10000) / 10000.0
	b := float64(rawHash(i+1+seed)%10000) / 10000.0
	return a + (b-a)*f
}

// stableHash returns true with probability ~1/n at integer world-meter position.
func stableHash(meterPos, seed, n int) bool {
	return rawHash(meterPos*131+seed)%n == 0
}

// diverRune picks a direction arrow based on swim and vertical velocity.
func diverRune(swimMMin, rateMMin float64) rune {
	swimming := swimMMin > 1 || swimMMin < -1
	sinking := rateMMin > 1
	rising := rateMMin < -1

	switch {
	case swimming && sinking && swimMMin > 0:
		return '↘'
	case swimming && sinking:
		return '↙'
	case swimming && rising && swimMMin > 0:
		return '↗'
	case swimming && rising:
		return '↖'
	case swimming && swimMMin > 0:
		return '→'
	case swimming:
		return '←'
	case sinking:
		return '↓'
	case rising:
		return '↑'
	default:
		return '◆'
	}
}

// seaFloorDepth returns the depth of the seafloor at a given horizontal position
// before the cave entrance. It slopes from shallow to the cave entrance depth.
func seaFloorDepth(posM float64, cave *protocol.CaveMap) (float64, bool) {
	if cave == nil || len(cave.Points) == 0 {
		return 0, false
	}
	entrance := cave.Points[0]
	if posM >= entrance.PosM {
		return 0, false
	}
	if posM < 0 {
		posM = 0
	}
	// Slope from 2m depth at pos=0 to entrance floor depth
	t := posM / entrance.PosM
	// Smooth ease-in curve so it's not a straight ramp
	t = t * t * (3 - 2*t)
	depth := 2.0 + t*(entrance.FloorM-2.0)
	// Add gentle undulation
	depth += (smoothNoise(posM, 0.2, 777) - 0.5) * 1.5
	return depth, true
}

// renderCave draws a 2D ASCII cross-section of the cave.
func renderCave(cave *protocol.CaveMap, yours *protocol.DiverStateView, team []protocol.DiverStateView, treasures []protocol.TreasureState, w, h int) string {
	if cave == nil || yours == nil || w < 10 || h < 5 {
		return ""
	}

	// Viewport: center on diver, snapped to integer meters to prevent jitter
	halfW := float64(w) / 2.0
	viewLeft := math.Floor(yours.PosM - halfW)

	// Vertical viewport: center on diver's depth (~1m per row), snapped
	viewRange := float64(h)
	viewTop := math.Floor(yours.DepthM - viewRange/2)
	if viewTop < -2 {
		viewTop = -2
	}
	viewBot := viewTop + viewRange

	depthRange := viewBot - viewTop
	if depthRange <= 0 {
		depthRange = float64(h)
	}
	scaleY := depthRange / float64(h)

	// Effective visibility
	visM := yours.VisibilityM
	if visM <= 0 {
		visM = 10
	}

	// Build the grid
	grid := make([][]rune, h)
	styles := make([][]lipgloss.Style, h)
	for row := 0; row < h; row++ {
		grid[row] = make([]rune, w)
		styles[row] = make([]lipgloss.Style, w)
		for col := 0; col < w; col++ {
			grid[row][col] = ' '
			styles[row][col] = waterLit
		}
	}

	for col := 0; col < w; col++ {
		posM := viewLeft + float64(col)
		ceil, floor, inside := cave.BoundsAt(posM)
		meterPos := int(math.Floor(posM))

		for row := 0; row < h; row++ {
			depthM := viewTop + float64(row)*scaleY

			// Above surface
			if depthM < 0 {
				grid[row][col] = ' '
				styles[row][col] = skyStyle
				continue
			}

			// Surface line
			if depthM >= 0 && depthM-scaleY < 0 {
				grid[row][col] = '~'
				styles[row][col] = surfaceStyle
				continue
			}

			// Distance from diver for visibility
			dx := posM - yours.PosM
			dy := depthM - yours.DepthM
			dist := math.Sqrt(dx*dx + dy*dy)

			if !inside {
				// Open water — check for seafloor
				sfDepth, hasSF := seaFloorDepth(posM, cave)
				if hasSF && depthM > sfDepth {
					// Seabed
					distInto := depthM - sfDepth
					if distInto < 1.0 {
						// Sandy top layer
						if dist <= visM {
							if stableHash(meterPos, row*3+100, 4) {
								grid[row][col] = '.'
							} else {
								grid[row][col] = '░'
							}
							styles[row][col] = sandStyle
						} else {
							grid[row][col] = '░'
							styles[row][col] = fogStyle
						}
					} else {
						grid[row][col] = '█'
						styles[row][col] = seabedStyle
					}
				} else if dist > visM {
					grid[row][col] = '░'
					styles[row][col] = fogStyle
				} else {
					// Open water — deeper water is darker
					grid[row][col] = ' '
					if depthM > 15 {
						styles[row][col] = waterDark
					} else {
						styles[row][col] = waterLit
					}
				}
				continue
			}

			// Inside cave
			if depthM < ceil || depthM > floor {
				// Rock — layered texture by distance from nearest edge
				edgeDist := 0.0
				if depthM < ceil {
					edgeDist = ceil - depthM
				} else {
					edgeDist = depthM - floor
				}

				if edgeDist < 1.0 {
					grid[row][col] = '▒'
					styles[row][col] = rockEdge
				} else if edgeDist < 3.0 {
					grid[row][col] = '▓'
					styles[row][col] = rockMid
				} else {
					grid[row][col] = '█'
					styles[row][col] = rockDeep
				}
			} else if dist > visM {
				grid[row][col] = '░'
				styles[row][col] = fogStyle
			} else {
				// Visible water inside cave
				grid[row][col] = ' '
				if depthM > 30 {
					styles[row][col] = waterDark
				} else {
					styles[row][col] = waterLit
				}
			}
		}
	}

	// Stalactites and stalagmites — stable per integer meter
	for col := 0; col < w; col++ {
		posM := viewLeft + float64(col)
		ceil, floor, inside := cave.BoundsAt(posM)
		if !inside {
			continue
		}
		meterPos := int(math.Floor(posM))

		// Stalactite: ~1 in 7 meter positions
		if stableHash(meterPos, 1, 7) {
			stalLen := 0.3 + float64(rawHash(meterPos*31+5)%5)*0.15
			for row := 0; row < h; row++ {
				depthM := viewTop + float64(row)*scaleY
				below := depthM - ceil
				if below >= 0 && below < stalLen {
					dx := posM - yours.PosM
					dy := depthM - yours.DepthM
					dist := math.Sqrt(dx*dx + dy*dy)
					if grid[row][col] == ' ' {
						if dist <= visM {
							grid[row][col] = '▼'
							styles[row][col] = stalStyle
						}
					}
				}
			}
		}

		// Stalagmite: ~1 in 9 meter positions
		if stableHash(meterPos, 2, 9) {
			stagLen := 0.3 + float64(rawHash(meterPos*37+9)%5)*0.15
			for row := 0; row < h; row++ {
				depthM := viewTop + float64(row)*scaleY
				above := floor - depthM
				if above >= 0 && above < stagLen {
					dx := posM - yours.PosM
					dy := depthM - yours.DepthM
					dist := math.Sqrt(dx*dx + dy*dy)
					if grid[row][col] == ' ' {
						if dist <= visM {
							grid[row][col] = '▲'
							styles[row][col] = stalStyle
						}
					}
				}
			}
		}
	}

	// Floor rubble — stable scatter near cave floor
	for col := 0; col < w; col++ {
		posM := viewLeft + float64(col)
		_, floor, inside := cave.BoundsAt(posM)
		if !inside {
			continue
		}
		meterPos := int(math.Floor(posM))

		for row := 0; row < h; row++ {
			depthM := viewTop + float64(row)*scaleY
			above := floor - depthM
			if above >= 0 && above < 1.2 && grid[row][col] == ' ' {
				dx := posM - yours.PosM
				dy := depthM - yours.DepthM
				dist := math.Sqrt(dx*dx + dy*dy)
				if dist <= visM {
					meterDepth := int(math.Floor(depthM))
					if stableHash(meterPos*71+meterDepth*13, 55, 5) {
						grid[row][col] = '·'
						styles[row][col] = siltStyle
					} else if stableHash(meterPos*83+meterDepth*17, 77, 10) {
						grid[row][col] = ','
						styles[row][col] = siltStyle
					}
				}
			}
		}
	}

	// Silt cloud when disturbed
	if yours.SiltLevel > 0.3 {
		for col := 0; col < w; col++ {
			posM := viewLeft + float64(col)
			_, floor, inside := cave.BoundsAt(posM)
			if !inside {
				continue
			}
			for row := 0; row < h; row++ {
				depthM := viewTop + float64(row)*scaleY
				above := floor - depthM
				if above >= 0 && above < 3 {
					dx := posM - yours.PosM
					dy := depthM - yours.DepthM
					dist := math.Sqrt(dx*dx + dy*dy)
					if dist <= visM && grid[row][col] == ' ' {
						meterPos := int(math.Floor(posM))
						meterDepth := int(math.Floor(depthM))
						if stableHash(meterPos+meterDepth*3, 99, 3) {
							grid[row][col] = '·'
							styles[row][col] = siltStyle
						}
					}
				}
			}
		}
	}

	// Seabed decorations in open water (seaweed, rocks)
	for col := 0; col < w; col++ {
		posM := viewLeft + float64(col)
		_, _, inside := cave.BoundsAt(posM)
		if inside {
			continue
		}
		sfDepth, hasSF := seaFloorDepth(posM, cave)
		if !hasSF {
			continue
		}
		meterPos := int(math.Floor(posM))

		// Seaweed
		if stableHash(meterPos, 200, 6) {
			weedLen := 0.5 + float64(rawHash(meterPos*43+200)%4)*0.3
			for row := 0; row < h; row++ {
				depthM := viewTop + float64(row)*scaleY
				above := sfDepth - depthM
				if above >= 0 && above < weedLen && grid[row][col] == ' ' {
					dx := posM - yours.PosM
					dy := depthM - yours.DepthM
					dist := math.Sqrt(dx*dx + dy*dy)
					if dist <= visM {
						grid[row][col] = '|'
						styles[row][col] = lipgloss.NewStyle().Foreground(lipgloss.Color("28"))
					}
				}
			}
		}

		// Scattered rocks on seabed surface
		if stableHash(meterPos, 300, 8) {
			for row := 0; row < h; row++ {
				depthM := viewTop + float64(row)*scaleY
				above := sfDepth - depthM
				if above >= 0 && above < 0.5 && grid[row][col] == ' ' {
					dx := posM - yours.PosM
					dy := depthM - yours.DepthM
					dist := math.Sqrt(dx*dx + dy*dy)
					if dist <= visM {
						grid[row][col] = 'o'
						styles[row][col] = rockEdge
					}
				}
			}
		}
	}

	// Helpers
	posToCol := func(posM float64) int {
		return int(math.Round(posM - viewLeft))
	}
	depthToRow := func(depthM float64) int {
		return int(math.Round((depthM - viewTop) / scaleY))
	}

	// Draw treasures
	for _, t := range treasures {
		if t.PickedUp {
			continue
		}
		col := posToCol(t.PosM)
		row := depthToRow(t.DepthM)
		if col >= 0 && col < w && row >= 0 && row < h {
			dx := t.PosM - yours.PosM
			dy := t.DepthM - yours.DepthM
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist <= visM {
				grid[row][col] = '$'
				styles[row][col] = treasureStyle
			}
		}
	}

	// Draw buddy
	for _, t := range team {
		col := posToCol(t.PosM)
		row := depthToRow(t.DepthM)
		if col >= 0 && col < w && row >= 0 && row < h {
			dx := t.PosM - yours.PosM
			dy := t.DepthM - yours.DepthM
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist <= visM {
				grid[row][col] = 'B'
				styles[row][col] = buddyStyle
			}
		}
	}

	// Draw diver as direction arrow
	diverCol := posToCol(yours.PosM)
	diverRow := depthToRow(yours.DepthM)
	if diverCol >= 0 && diverCol < w && diverRow >= 0 && diverRow < h {
		grid[diverRow][diverCol] = diverRune(yours.SwimMMin, yours.RateMMin)
		styles[diverRow][diverCol] = diverStyle
	}

	// Render
	var sb strings.Builder
	for row := 0; row < h; row++ {
		for col := 0; col < w; col++ {
			sb.WriteString(styles[row][col].Render(string(grid[row][col])))
		}
		if row < h-1 {
			sb.WriteString("\n")
		}
	}

	return sb.String()
}
