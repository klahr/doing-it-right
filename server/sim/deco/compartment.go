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

