package deco

import (
	"math"
	"testing"

	"git.sr.ht/~klahr/doing-it-right/engine/sim/gas"
)

func approxEq(a, b, tol float64) bool {
	return math.Abs(a-b) < tol
}

func TestSchreiner(t *testing.T) {
	// Starting at surface equilibrium (0.74 bar N2), breathing air at 30m
	// Pamb at 30m = 4.0, pAlvN2 = 0.79 × (4.0 - 0.0627) = 3.106
	// After 5 minutes with half-time 5 min:
	// P = 3.106 + (0.74 - 3.106) × exp(-ln2/5 × 5) = 3.106 + (-2.366) × 0.5 = 1.923
	pInit := 0.74
	pAlv := 3.106
	got := Schreiner(pInit, pAlv, 5.0, 5.0)
	expected := pAlv + (pInit-pAlv)*math.Exp(-math.Ln2/5.0*5.0)
	if !approxEq(got, expected, 0.001) {
		t.Errorf("Schreiner = %.4f, want %.4f", got, expected)
	}
}

func TestNewModelSurfaceEquilibrium(t *testing.T) {
	m := NewModel(30, 70)
	// All tissues should be at surface N2: ~0.74 bar
	for i, tissue := range m.Tissues {
		if !approxEq(tissue.PN2, 0.79*(1.0-0.0627), 0.01) {
			t.Errorf("tissue[%d].PN2 = %.4f, want ~0.74", i, tissue.PN2)
		}
		if tissue.PHe != 0 {
			t.Errorf("tissue[%d].PHe = %.4f, want 0", i, tissue.PHe)
		}
	}
}

func TestCeilingAtSurface(t *testing.T) {
	m := NewModel(30, 70)
	// At surface, ceiling should be 0
	ceiling := m.Ceiling()
	if ceiling != 0 {
		t.Errorf("ceiling at surface = %.1f, want 0", ceiling)
	}
}

func TestNDLMatchesNOAATable(t *testing.T) {
	air := gas.Mix{FO2: 0.21, FHe: 0, FN2: 0.79}

	// Bühlmann ZHL-16C raw NDLs (no gradient factors).
	// Reference: Bühlmann "Tauchmedizin" (1995), validated against Subsurface
	// and MultiDeco. NOAA/USN tables use a different algorithm so won't match
	// exactly (especially at shallow depths where NOAA is more conservative).
	tests := []struct {
		depth  float64
		refNDL float64 // Bühlmann ZHL-16C reference
		tol    float64
	}{
		{12, 180, 30}, // slow compartments dominate; wide tolerance
		{18, 57, 8},
		{21, 40, 5},
		{24, 28, 5},
		{27, 21, 5},
		{30, 17, 5},
		{33, 13, 4},
		{36, 10, 3},
		{40, 8, 3},
	}

	for _, tc := range tests {
		m := NewModel(30, 70) // GF shouldn't affect NDL — uses raw M-values
		ndl := m.NDL(tc.depth, air)
		if math.Abs(ndl-tc.refNDL) > tc.tol {
			t.Errorf("NDL at %.0fm = %.0f min, ref says %.0f (±%.0f)",
				tc.depth, ndl, tc.refNDL, tc.tol)
		}
		t.Logf("NDL at %2.0fm: %3.0f min (ref: %3.0f)", tc.depth, ndl, tc.refNDL)
	}
}

func TestTissueLoading(t *testing.T) {
	m := NewModel(30, 70)
	air := gas.Mix{FO2: 0.21, FHe: 0, FN2: 0.79}

	// Spend 20 minutes at 40m
	m.Update(40, air, 20)

	// Fast compartment should be significantly loaded
	if m.Tissues[0].PN2 < 2.0 {
		t.Errorf("fast tissue PN2 = %.4f, expected > 2.0 after 20min at 40m", m.Tissues[0].PN2)
	}

	// Should have a ceiling now
	ceiling := m.Ceiling()
	t.Logf("Ceiling after 40m/20min on air: %.0fm", ceiling)
	if ceiling <= 0 {
		t.Error("expected non-zero ceiling after 40m/20min on air")
	}
}

func TestTTSAfterDecoObligation(t *testing.T) {
	m := NewModel(30, 70)
	air := gas.Mix{FO2: 0.21, FHe: 0, FN2: 0.79}

	// Spend 20 minutes at 40m — should create deco obligation
	m.Update(40, air, 20)

	tts := m.TTS(40, air)
	t.Logf("TTS from 40m after 20min on air: %.0f min", tts)
	if tts <= 40.0/9.0 { // bare ascent time without stops
		t.Errorf("TTS = %.1f, expected more than bare ascent time (%.1f)", tts, 40.0/9.0)
	}
}
