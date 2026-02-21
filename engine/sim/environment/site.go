package environment

import "git.sr.ht/~klahr/doing-it-right/protocol"

// Site holds the dive site environmental data.
type Site struct {
	MaxDepthM    float64
	VisibilityM  float64
	CurrentKnots float64
	TempProfile  []protocol.TemperatureProfile
	BottomType   string
}

// NewSite creates a Site from a scenario definition.
func NewSite(scenario *protocol.Scenario) *Site {
	if scenario == nil {
		return &Site{
			MaxDepthM:    40,
			VisibilityM:  15,
			CurrentKnots: 0,
			TempProfile:  []protocol.TemperatureProfile{{DepthM: 0, TemperatureC: 22}},
			BottomType:   "reef",
		}
	}
	return &Site{
		MaxDepthM:    scenario.MaxDepthM,
		VisibilityM:  scenario.VisibilityM,
		CurrentKnots: scenario.CurrentKnots,
		TempProfile:  scenario.TempProfile,
		BottomType:   scenario.BottomType,
	}
}

// TempAtDepth returns the water temperature at a given depth,
// linearly interpolating between profile points.
func (s *Site) TempAtDepth(depthM float64) float64 {
	if len(s.TempProfile) == 0 {
		return 22.0
	}
	if len(s.TempProfile) == 1 {
		return s.TempProfile[0].TemperatureC
	}

	// Find bounding points
	for i := 1; i < len(s.TempProfile); i++ {
		if depthM <= s.TempProfile[i].DepthM {
			low := s.TempProfile[i-1]
			high := s.TempProfile[i]
			if high.DepthM == low.DepthM {
				return low.TemperatureC
			}
			frac := (depthM - low.DepthM) / (high.DepthM - low.DepthM)
			return low.TemperatureC + frac*(high.TemperatureC-low.TemperatureC)
		}
	}
	// Below last point
	return s.TempProfile[len(s.TempProfile)-1].TemperatureC
}
