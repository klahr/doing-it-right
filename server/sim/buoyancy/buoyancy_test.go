package buoyancy

import (
	"math"
	"testing"
)

func TestNewModel_NeutralAtSurface(t *testing.T) {
	m := NewModel()
	buoy := m.NetBuoyancyKg(0)
	if math.Abs(buoy) > 0.1 {
		t.Errorf("new model should be near-neutral at surface, got buoyancy=%.3f kg", buoy)
	}
}

func TestStep_DescentUnderNegativeBuoyancy(t *testing.T) {
	m := NewModel()
	m.WingGasL = 0 // fully deflated → very negative buoyancy
	depth := 0.0
	for i := 0; i < 100; i++ {
		depth, _ = m.Step(0, 0, depth, 0.05)
	}
	if depth <= 0 {
		t.Errorf("diver with deflated wing should sink, got depth=%.3f", depth)
	}
}

func TestStep_AscentUnderPositiveBuoyancy(t *testing.T) {
	m := NewModel()
	m.WingGasL = m.Gear.WingCapL // fully inflated
	depth := 20.0
	for i := 0; i < 100; i++ {
		depth, _ = m.Step(0, 0, depth, 0.05)
	}
	if depth >= 20.0 {
		t.Errorf("diver with full wing should ascend from 20m, got depth=%.3f", depth)
	}
}

func TestStep_SurfaceClamp(t *testing.T) {
	m := NewModel()
	m.WingGasL = m.Gear.WingCapL
	m.VelocityMS = -5.0 // rocketing upward — will overshoot past 0
	depth, _ := m.Step(0, 0, 1.0, 1.0)
	if depth < 0 {
		t.Errorf("depth should not go negative, got %.3f", depth)
	}
	if depth == 0 && m.VelocityMS != 0 {
		t.Errorf("velocity should be zeroed when clamped to surface, got %.3f", m.VelocityMS)
	}
}

func TestStep_WingInflateConsumesGas(t *testing.T) {
	m := NewModel()
	startGas := m.WingGasL
	_, consumed := m.Step(1, 0, 10.0, 1.0)
	if consumed <= 0 {
		t.Error("inflating wing should consume gas")
	}
	if m.WingGasL <= startGas {
		t.Errorf("wing gas should increase on inflate, was %.3f now %.3f", startGas, m.WingGasL)
	}
}

func TestStep_WingDeflate(t *testing.T) {
	m := NewModel()
	m.WingGasL = 10.0
	m.Step(-1, 0, 10.0, 1.0)
	if m.WingGasL >= 10.0 {
		t.Errorf("wing gas should decrease on deflate, got %.3f", m.WingGasL)
	}
}

func TestStep_WingCapacity(t *testing.T) {
	m := NewModel()
	m.WingGasL = m.Gear.WingCapL - 0.01
	m.Step(1, 0, 0, 1.0)
	if m.WingGasL > m.Gear.WingCapL {
		t.Errorf("wing gas should not exceed capacity, got %.3f > %.3f", m.WingGasL, m.Gear.WingCapL)
	}
}

func TestStep_LungInhale(t *testing.T) {
	m := NewModel()
	startVol := m.LungVolL
	m.Step(0, 1, 10.0, 1.0)
	if m.LungVolL <= startVol {
		t.Errorf("inhale should increase lung volume, was %.3f now %.3f", startVol, m.LungVolL)
	}
	if m.LungVolL > LungMaxL {
		t.Errorf("lung volume should not exceed max, got %.3f", m.LungVolL)
	}
}

func TestStep_LungExhale(t *testing.T) {
	m := NewModel()
	startVol := m.LungVolL
	m.Step(0, -1, 10.0, 1.0)
	if m.LungVolL >= startVol {
		t.Errorf("exhale should decrease lung volume, was %.3f now %.3f", startVol, m.LungVolL)
	}
	if m.LungVolL < LungMinL {
		t.Errorf("lung volume should not go below min, got %.3f", m.LungVolL)
	}
}

func TestStep_LungReturnToNeutral(t *testing.T) {
	m := NewModel()
	m.LungVolL = LungMaxL // full inhale
	// Run with input 0 — should return to neutral
	for i := 0; i < 100; i++ {
		m.Step(0, 0, 10.0, 0.05)
	}
	if math.Abs(m.LungVolL-LungNeutralL) > 0.01 {
		t.Errorf("lung volume should return to neutral, got %.3f (want %.3f)", m.LungVolL, LungNeutralL)
	}
}

func TestStep_LungReturnFromExhale(t *testing.T) {
	m := NewModel()
	m.LungVolL = LungMinL
	for i := 0; i < 100; i++ {
		m.Step(0, 0, 10.0, 0.05)
	}
	if math.Abs(m.LungVolL-LungNeutralL) > 0.01 {
		t.Errorf("lung volume should return to neutral from exhale, got %.3f", m.LungVolL)
	}
}

func TestStep_ExhaleHoldLimit(t *testing.T) {
	m := NewModel()
	// Exhale for longer than the limit
	dt := 0.05
	totalS := 0.0
	for totalS < ExhaleHoldMax+2.0 {
		m.Step(0, -1, 10.0, dt)
		totalS += dt
	}
	// At this point, exhale should have been cut off and lungs returning to neutral
	// Keep running with exhale input — it should be ignored
	for i := 0; i < 100; i++ {
		m.Step(0, -1, 10.0, dt)
	}
	// Lungs should be back at or near neutral since exhale is blocked
	if m.LungVolL < LungNeutralL-0.1 {
		t.Errorf("after exhale hold limit, lungs should return to neutral, got %.3f", m.LungVolL)
	}
}

func TestStep_LungAffectsBuoyancy(t *testing.T) {
	m := NewModel()
	buoyNeutral := m.NetBuoyancyKg(10.0)

	m.LungVolL = LungMaxL
	buoyInhale := m.NetBuoyancyKg(10.0)

	m.LungVolL = LungMinL
	buoyExhale := m.NetBuoyancyKg(10.0)

	if buoyInhale <= buoyNeutral {
		t.Errorf("full inhale should increase buoyancy: inhale=%.3f neutral=%.3f", buoyInhale, buoyNeutral)
	}
	if buoyExhale >= buoyNeutral {
		t.Errorf("full exhale should decrease buoyancy: exhale=%.3f neutral=%.3f", buoyExhale, buoyNeutral)
	}
}

func TestStep_SuitCompression(t *testing.T) {
	m := NewModel()
	buoySurface := m.NetBuoyancyKg(0)
	buoyDeep := m.NetBuoyancyKg(30.0)
	// Suit compresses at depth → less buoyancy
	if buoyDeep >= buoySurface {
		t.Errorf("suit compression should reduce buoyancy at depth: surface=%.3f deep=%.3f", buoySurface, buoyDeep)
	}
}

func TestStep_DragLimitsVelocity(t *testing.T) {
	m := NewModel()
	m.WingGasL = 0 // max negative buoyancy
	depth := 0.0
	// Run for a long time — velocity should reach terminal, not grow forever
	for i := 0; i < 10000; i++ {
		depth, _ = m.Step(0, 0, depth, 0.05)
	}
	// Terminal velocity for the given overweight and drag
	// Should be well under 1 m/s for realistic parameters
	if math.Abs(m.VelocityMS) > 2.0 {
		t.Errorf("drag should limit terminal velocity, got %.3f m/s", m.VelocityMS)
	}
}
