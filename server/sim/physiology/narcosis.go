package physiology

// END calculates the Equivalent Narcotic Depth in meters.
// END = (depth + 10) × FN2 − 10
func END(depthM, fN2 float64) float64 {
	end := (depthM+10)*fN2 - 10
	if end < 0 {
		return 0
	}
	return end
}

// NarcosisSeverity returns the narcosis severity (0–3) from END.
func NarcosisSeverity(endM float64) int {
	switch {
	case endM >= 50:
		return 3 // severe
	case endM >= 35:
		return 2 // moderate
	case endM >= 24:
		return 1 // mild
	default:
		return 0 // none
	}
}

// UpdateNarcosis updates the diver's narcosis state.
func (s *State) UpdateNarcosis(depthM, fN2 float64) {
	endM := END(depthM, fN2)
	s.NarcosisSev = NarcosisSeverity(endM)
}
