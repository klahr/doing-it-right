package deco

import (
	"math"

	"git.sr.ht/~klahr/doing-it-right/engine/sim/gas"
)

const numCompartments = 16

// Model is the Bühlmann ZHL-16C decompression model (16 compartments).
type Model struct {
	Tissues  [numCompartments]TissueState
	GFLow    int
	GFHigh   int
	MaxDepth float64 // deepest depth reached (for GF interpolation)
}

// NewModel creates a new deco model with tissues at surface equilibrium.
func NewModel(gfLow, gfHigh int) *Model {
	m := &Model{GFLow: gfLow, GFHigh: gfHigh}
	surfacePN2 := 0.79 * (1.0 - 0.0627)
	for i := range m.Tissues {
		m.Tissues[i].PN2 = surfacePN2
		m.Tissues[i].PHe = 0
	}
	return m
}

// Update updates tissue loading for time spent at a given depth breathing a given mix.
func (m *Model) Update(depthM float64, mix gas.Mix, timeMin float64) {
	if depthM > m.MaxDepth {
		m.MaxDepth = depthM
	}
	pamb := gas.Pamb(depthM)
	wvp := 0.0627
	pAlvN2 := mix.FN2 * (pamb - wvp)
	pAlvHe := mix.FHe * (pamb - wvp)

	for i := range m.Tissues {
		comp := ZHL16C[i]
		m.Tissues[i].PN2 = Schreiner(m.Tissues[i].PN2, pAlvN2, comp.HalfTimeN2, timeMin)
		m.Tissues[i].PHe = Schreiner(m.Tissues[i].PHe, pAlvHe, comp.HalfTimeHe, timeMin)
	}
}

// Ceiling returns the current decompression ceiling in meters using GF_low.
func (m *Model) Ceiling() float64 {
	gf := float64(m.GFLow) / 100.0
	maxCeiling := 0.0
	for i := range m.Tissues {
		comp := ZHL16C[i]
		pTissue := m.Tissues[i].PN2 + m.Tissues[i].PHe
		a, b := weightedAB(comp, m.Tissues[i].PN2, m.Tissues[i].PHe)
		ceiling := GFCeiling(pTissue, a, b, gf)
		if ceiling > maxCeiling {
			maxCeiling = ceiling
		}
	}
	return math.Ceil(maxCeiling/3.0) * 3.0
}

// NDL returns the no-decompression limit in minutes at the given depth/mix.
// Uses raw Bühlmann M-values (GF 100%) to match published dive tables
// (NOAA, PADI, USN). The ceiling and TTS still use the diver's GF settings.
func (m *Model) NDL(depthM float64, mix gas.Mix) float64 {
	if depthM <= 0 {
		return 999
	}

	gf := 1.0 // raw M-values — matches published tables
	var testTissues [numCompartments]TissueState
	copy(testTissues[:], m.Tissues[:])

	pamb := gas.Pamb(depthM)
	wvp := 0.0627
	pAlvN2 := mix.FN2 * (pamb - wvp)
	pAlvHe := mix.FHe * (pamb - wvp)

	for t := 1.0; t <= 999; t += 1.0 {
		for i := range testTissues {
			comp := ZHL16C[i]
			testTissues[i].PN2 = Schreiner(testTissues[i].PN2, pAlvN2, comp.HalfTimeN2, 1.0)
			testTissues[i].PHe = Schreiner(testTissues[i].PHe, pAlvHe, comp.HalfTimeHe, 1.0)
		}

		hasCeiling := false
		for i := range testTissues {
			comp := ZHL16C[i]
			pTissue := testTissues[i].PN2 + testTissues[i].PHe
			a, b := weightedAB(comp, testTissues[i].PN2, testTissues[i].PHe)
			ceiling := GFCeiling(pTissue, a, b, gf)
			if ceiling > 0 {
				hasCeiling = true
				break
			}
		}
		if hasCeiling {
			return t - 1
		}
	}
	return 999
}

// TTS returns estimated time to surface in minutes, simulating ascent at 9m/min
// with 3m deco stop increments. Uses GF interpolation along the ascent.
func (m *Model) TTS(depthM float64, mix gas.Mix) float64 {
	if depthM <= 0 {
		return 0
	}

	var testTissues [numCompartments]TissueState
	copy(testTissues[:], m.Tissues[:])

	ascentRate := 9.0
	totalTime := 0.0
	currentDepth := depthM
	firstStopDepth := -1.0 // will be set when we first encounter a stop

	for currentDepth > 0 {
		// Interpolate GF based on depth between first stop and surface
		gf := m.gfAtDepth(currentDepth, firstStopDepth)

		maxCeiling := 0.0
		for i := range testTissues {
			comp := ZHL16C[i]
			pTissue := testTissues[i].PN2 + testTissues[i].PHe
			a, b := weightedAB(comp, testTissues[i].PN2, testTissues[i].PHe)
			ceiling := GFCeiling(pTissue, a, b, gf)
			if ceiling > maxCeiling {
				maxCeiling = ceiling
			}
		}
		stopDepth := math.Ceil(maxCeiling/3.0) * 3.0

		if currentDepth > stopDepth {
			targetDepth := stopDepth
			if targetDepth < 0 {
				targetDepth = 0
			}
			delta := currentDepth - targetDepth
			ascentTime := delta / ascentRate
			midDepth := (currentDepth + targetDepth) / 2.0

			pamb := gas.Pamb(midDepth)
			wvp := 0.0627
			pAlvN2 := mix.FN2 * (pamb - wvp)
			pAlvHe := mix.FHe * (pamb - wvp)
			for i := range testTissues {
				comp := ZHL16C[i]
				testTissues[i].PN2 = Schreiner(testTissues[i].PN2, pAlvN2, comp.HalfTimeN2, ascentTime)
				testTissues[i].PHe = Schreiner(testTissues[i].PHe, pAlvHe, comp.HalfTimeHe, ascentTime)
			}
			totalTime += ascentTime
			currentDepth = targetDepth
		} else {
			// At stop — record first stop depth
			if firstStopDepth < 0 {
				firstStopDepth = currentDepth
			}

			pamb := gas.Pamb(currentDepth)
			wvp := 0.0627
			pAlvN2 := mix.FN2 * (pamb - wvp)
			pAlvHe := mix.FHe * (pamb - wvp)
			for i := range testTissues {
				comp := ZHL16C[i]
				testTissues[i].PN2 = Schreiner(testTissues[i].PN2, pAlvN2, comp.HalfTimeN2, 1.0)
				testTissues[i].PHe = Schreiner(testTissues[i].PHe, pAlvHe, comp.HalfTimeHe, 1.0)
			}
			totalTime += 1.0
		}

		if totalTime > 999 {
			return 999
		}
	}
	return totalTime
}

// gfAtDepth interpolates the gradient factor for the current depth.
// GF = GF_low at first_stop_depth, GF_high at surface, linear between.
func (m *Model) gfAtDepth(depth, firstStopDepth float64) float64 {
	gfLow := float64(m.GFLow) / 100.0
	gfHigh := float64(m.GFHigh) / 100.0

	if firstStopDepth <= 0 {
		return gfLow // haven't found first stop yet, use conservative
	}
	if depth <= 0 {
		return gfHigh
	}
	if depth >= firstStopDepth {
		return gfLow
	}
	// Linear interpolation
	frac := (firstStopDepth - depth) / firstStopDepth
	return gfLow + frac*(gfHigh-gfLow)
}

func weightedAB(comp Compartment, pN2, pHe float64) (float64, float64) {
	total := pN2 + pHe
	if total <= 0 {
		return comp.AN2, comp.BN2
	}
	fracN2 := pN2 / total
	fracHe := pHe / total
	a := comp.AN2*fracN2 + comp.AHe*fracHe
	b := comp.BN2*fracN2 + comp.BHe*fracHe
	return a, b
}
