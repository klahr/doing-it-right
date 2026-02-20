package gas

import (
	"math"
	"testing"
)

func approxEq(a, b, tol float64) bool {
	return math.Abs(a-b) < tol
}

func TestPamb(t *testing.T) {
	tests := []struct {
		depth, expected float64
	}{
		{0, 1.0},
		{10, 2.0},
		{20, 3.0},
		{30, 4.0},
		{40, 5.0},
	}
	for _, tt := range tests {
		got := Pamb(tt.depth)
		if !approxEq(got, tt.expected, 0.01) {
			t.Errorf("Pamb(%.0f) = %.2f, want %.2f", tt.depth, got, tt.expected)
		}
	}
}

func TestPPO2(t *testing.T) {
	// Air at 30m: PPO2 = 0.21 × 4.0 = 0.84
	got := PPO2(0.21, 30)
	if !approxEq(got, 0.84, 0.01) {
		t.Errorf("PPO2(0.21, 30) = %.2f, want 0.84", got)
	}

	// EAN32 at 30m: PPO2 = 0.32 × 4.0 = 1.28
	got = PPO2(0.32, 30)
	if !approxEq(got, 1.28, 0.01) {
		t.Errorf("PPO2(0.32, 30) = %.2f, want 1.28", got)
	}
}

func TestConsumptionBar(t *testing.T) {
	// SAC 15 L/min, 30m depth, 1 min, workload 1.0, no stress/cold, 11.1L cyl
	// gas_used = (15 × 4.0 × 1.0 × 1.0 × 1.0 × 1.0) / 11.1 = 5.41 bar
	got := ConsumptionBar(15, 30, 1.0, 1.0, 1.0, 1.0, 11.1)
	if !approxEq(got, 5.41, 0.1) {
		t.Errorf("ConsumptionBar = %.2f, want ~5.41", got)
	}
}

func TestCylinderConsume(t *testing.T) {
	cyl := Cylinder{
		Mix:           Mix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7},
		VolumeLiters:  11.1,
		StartPressure: 207,
		Pressure:      207,
		IsActive:      true,
	}

	consumed := cyl.Consume(10)
	if !approxEq(consumed, 10, 0.01) {
		t.Errorf("consumed = %.2f, want 10", consumed)
	}
	if !approxEq(cyl.Pressure, 197, 0.01) {
		t.Errorf("pressure = %.2f, want 197", cyl.Pressure)
	}

	// Consume more than remaining
	consumed = cyl.Consume(300)
	if !approxEq(consumed, 197, 0.01) {
		t.Errorf("consumed = %.2f, want 197", consumed)
	}
	if !cyl.IsEmpty() {
		t.Error("cylinder should be empty")
	}
}

