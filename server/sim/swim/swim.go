package swim

import "math"

const (
	SwimAccel  = 0.4  // m/s² from full kick
	SwimDragK  = 3.0  // drag coefficient
	MaxSwimMS  = 0.3  // ~18 m/min forward
	MaxBackMS  = 0.15 // ~9 m/min backward
)

// Model holds per-diver horizontal swim state.
type Model struct {
	VelocityMS float64 // current horizontal velocity (m/s, positive = forward)
}

// NewModel returns a swim model at rest.
func NewModel() *Model {
	return &Model{}
}

// Step runs one physics tick. swimInput is -1 (backward) to +1 (forward), 0 = glide.
// Returns distance traveled this tick (meters).
func (m *Model) Step(swimInput, dt float64) float64 {
	// Thrust
	accel := swimInput * SwimAccel

	// Drag (opposes velocity)
	drag := SwimDragK * m.VelocityMS * math.Abs(m.VelocityMS)
	accel -= drag

	// Integrate
	m.VelocityMS += accel * dt

	// Clamp
	if m.VelocityMS > MaxSwimMS {
		m.VelocityMS = MaxSwimMS
	}
	if m.VelocityMS < -MaxBackMS {
		m.VelocityMS = -MaxBackMS
	}

	// Small velocities: snap to zero when no input
	if swimInput == 0 && math.Abs(m.VelocityMS) < 0.001 {
		m.VelocityMS = 0
	}

	return m.VelocityMS * dt
}

// VelocityMMin returns horizontal velocity in m/min.
func (m *Model) VelocityMMin() float64 {
	return m.VelocityMS * 60.0
}
