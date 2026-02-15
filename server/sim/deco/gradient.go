package deco

// GFCeiling returns the GF-adjusted ceiling depth in meters for a tissue compartment.
// Uses GF_low for the first/deepest stop.
// pTissue = total inert gas loading (PN2 + PHe)
// gf = gradient factor to apply (0–1.0 range)
func GFCeiling(pTissue, a, b, gf float64) float64 {
	if gf <= 0 {
		gf = 0.01
	}

	// Tolerated ambient pressure with gradient factor applied:
	// P_amb_tol = (P_tissue - a × gf) / (gf/b - gf + 1)
	pTol := (pTissue - a*gf) / (gf/b - gf + 1)

	if pTol < 1.0 {
		return 0
	}
	return (pTol - 1.0) * 10.0
}
