package physiology

// ColdRate returns the cold exposure increase per minute based on water temperature.
func ColdRate(tempC float64) float64 {
	switch {
	case tempC >= 25:
		return 0.0
	case tempC >= 20:
		return 0.05
	case tempC >= 15:
		return 0.10
	case tempC >= 10:
		return 0.20
	default:
		return 0.40
	}
}

// ColdMultiplier returns the gas consumption multiplier from cold.
// Ranges from 1.0 (warm) to 1.5 (very cold).
func (s *State) ColdMultiplier() float64 {
	return 1.0 + (s.ColdPct/100.0)*0.5
}

// UpdateCold accumulates cold exposure.
func (s *State) UpdateCold(tempC, timeMin float64) {
	rate := ColdRate(tempC)
	s.ColdPct += rate * timeMin
	if s.ColdPct > 100 {
		s.ColdPct = 100
	}
}
