package deco

import "math"

// TissueState holds the gas loading for one compartment.
type TissueState struct {
	PN2 float64 // tissue N2 partial pressure (bar)
	PHe float64 // tissue He partial pressure (bar)
}

// Schreiner calculates new tissue loading at constant depth over time.
// P_new = P_alv + (P_init - P_alv) × exp(-k × t)
// where k = ln(2) / half_time
func Schreiner(pInit, pAlv, halfTime, time float64) float64 {
	if halfTime <= 0 || time <= 0 {
		return pInit
	}
	k := math.Ln2 / halfTime
	return pAlv + (pInit-pAlv)*math.Exp(-k*time)
}

// MValue returns the M-value (maximum tolerated tissue pressure) for a compartment
// at the given ambient pressure, without gradient factors.
func MValue(a, b, pamb float64) float64 {
	return a + pamb/b
}

// Ceiling returns the minimum safe ambient pressure for a tissue compartment.
// ceiling_bar = (P_tissue - a) × b
func CeilingBar(pTissue, a, b float64) float64 {
	c := (pTissue - a) * b
	if c < 0 {
		return 0
	}
	return c
}

// CeilingDepth converts a ceiling in bar to depth in meters.
func CeilingDepth(ceilingBar float64) float64 {
	depth := (ceilingBar - 1.0) * 10.0
	if depth < 0 {
		return 0
	}
	return depth
}
