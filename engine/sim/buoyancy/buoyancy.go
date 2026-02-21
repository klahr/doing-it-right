package buoyancy

import (
	"math"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Physics constants (tunable for gameplay).
const (
	WaterDensity   = 1.025  // kg/L saltwater
	DragK          = 340.0 // drag coefficient (realistic for typical diver — ½ρCdA)
	InflateRateLPS = 0.5    // max wing inflate rate (L/s)
	DeflateRateLPS = 1.0    // max wing deflate rate (L/s)
	G              = 9.81   // m/s^2

	// Lung volume constants (liters, at surface pressure)
	LungNeutralL  = 3.0  // normal tidal midpoint
	LungMinL      = 1.2  // residual volume (max exhale)
	LungMaxL      = 5.5  // total lung capacity (max inhale)
	LungRateLPS   = 2.0  // inhale/exhale rate (L/s) — full range in ~2s
	LungReturnLPS = 2.5  // return-to-neutral rate (L/s) — slightly faster than deliberate
	ExhaleHoldMax = 5.0  // max seconds you can hold below neutral before forced inhale
)

// Default gear values (kept for backward compatibility).
const (
	DefaultWingCapL     = 25.0 // wing capacity in surface-equivalent liters
	DefaultOverweightKg = 8.0  // diver weight minus body+tank displacement (before suit/wing)
	DefaultSuitBuoyKg   = 6.15 // suit buoyancy at surface (6L * 1.025 kg/L)
	DefaultSuitCompExp  = 0.55 // neoprene compression exponent
)

// GearConfig holds the configurable gear parameters for a diver.
type GearConfig struct {
	WingCapL     float64
	SuitBuoyKg   float64
	SuitCompExp  float64
	OverweightKg float64
	DiverMassKg  float64 // body mass for F=ma (0 = use protocol default)
}

// Model holds per-diver buoyancy state.
type Model struct {
	WingGasL     float64 // surface-equivalent liters of gas in the wing (0 to Gear.WingCapL)
	LungVolL     float64 // current lung volume in liters (LungMinL to LungMaxL)
	ExhaleHeldS  float64 // seconds lungs have been held below neutral
	VelocityMS   float64 // current vertical velocity (m/s, positive = descending)
	Gear         GearConfig
}

// neutralWingGas returns the wing gas (surface-equivalent liters) needed for
// neutral buoyancy at the surface. This is (overweight - suitBuoy) / waterDensity.
func neutralWingGas(gc GearConfig) float64 {
	gas := (gc.OverweightKg - gc.SuitBuoyKg) / WaterDensity
	if gas < 0 {
		return 0
	}
	if gas > gc.WingCapL {
		return gc.WingCapL
	}
	return gas
}

// NewModel returns a buoyancy model at surface with neutral buoyancy and default gear.
func NewModel() *Model {
	gc := GearConfig{
		WingCapL:     DefaultWingCapL,
		SuitBuoyKg:   DefaultSuitBuoyKg,
		SuitCompExp:  DefaultSuitCompExp,
		OverweightKg: DefaultOverweightKg,
		DiverMassKg:  protocol.DefaultDiverWeightKg,
	}
	return &Model{
		WingGasL: neutralWingGas(gc),
		LungVolL: LungNeutralL,
		Gear:     gc,
	}
}

// NewModelWithGear returns a buoyancy model configured from a gear preset,
// starting with enough wing gas for neutral buoyancy at the surface.
// wingCapL overrides the wing capacity from the gear preset (used when a
// specific Wing is selected). diverMassKg sets the body mass for physics;
// weightbeltKg is the lead weight and backplateInWaterKg is the backplate's
// in-water negative buoyancy. If either is > 0, overweight = weightbeltKg +
// backplateInWaterKg. Otherwise the gear preset's OverweightKg is used.
func NewModelWithGear(gear protocol.GearPreset, wingCapL float64, diverMassKg float64, weightbeltKg float64, backplateInWaterKg float64) *Model {
	overweight := gear.OverweightKg
	if weightbeltKg > 0 || backplateInWaterKg > 0 {
		overweight = weightbeltKg + backplateInWaterKg
	}
	if diverMassKg <= 0 {
		diverMassKg = protocol.DefaultDiverWeightKg
	}
	gc := GearConfig{
		WingCapL:     wingCapL,
		SuitBuoyKg:   gear.SuitBuoyKg,
		SuitCompExp:  gear.SuitCompExp,
		OverweightKg: overweight,
		DiverMassKg:  diverMassKg,
	}
	return &Model{
		WingGasL: neutralWingGas(gc),
		LungVolL: LungNeutralL,
		Gear:     gc,
	}
}

// Step runs one physics tick. wingInput is -1 (deflate), 0 (hold), or +1 (inflate).
// lungInput is -1 (exhale), 0 (return to neutral), or +1 (inhale).
// Returns the new depth and surface-equivalent liters of gas consumed by inflation.
func (m *Model) Step(wingInput, lungInput, depth, dt float64) (newDepth float64, gasConsumedL float64) {
	ambientP := 1.0 + depth/10.0

	// 1. Adjust wing gas from player input.
	// Both LP inflator and dump valve operate at ambient pressure,
	// so flow rate in surface-equivalent liters scales with depth.
	var added float64
	if wingInput > 0 {
		added = wingInput * InflateRateLPS * ambientP * dt
		if m.WingGasL+added > m.Gear.WingCapL {
			added = m.Gear.WingCapL - m.WingGasL
		}
		if added < 0 {
			added = 0
		}
		m.WingGasL += added
		gasConsumedL = added
	} else if wingInput < 0 {
		m.WingGasL += wingInput * DeflateRateLPS * ambientP * dt // wingInput is negative
		if m.WingGasL < 0 {
			m.WingGasL = 0
		}
	}

	// 2. Adjust lung volume from player input.
	// lungInput +1 = inhale (increase volume), -1 = exhale (decrease volume),
	// 0 = return to normal tidal breathing (LungNeutralL).
	// Exhale hold is limited — after ExhaleHoldMax seconds, forced return to neutral.
	exhaleAllowed := m.ExhaleHeldS < ExhaleHoldMax
	if lungInput > 0 {
		m.LungVolL += lungInput * LungRateLPS * dt
		if m.LungVolL > LungMaxL {
			m.LungVolL = LungMaxL
		}
		m.ExhaleHeldS = 0
	} else if lungInput < 0 && exhaleAllowed {
		m.LungVolL += lungInput * LungRateLPS * dt
		if m.LungVolL < LungMinL {
			m.LungVolL = LungMinL
		}
		if m.LungVolL < LungNeutralL {
			m.ExhaleHeldS += dt
		}
	} else {
		// Return to neutral (also triggered when exhale limit exceeded)
		if m.LungVolL > LungNeutralL {
			m.LungVolL -= LungReturnLPS * dt
			if m.LungVolL < LungNeutralL {
				m.LungVolL = LungNeutralL
			}
		} else if m.LungVolL < LungNeutralL {
			m.LungVolL += LungReturnLPS * dt
			if m.LungVolL > LungNeutralL {
				m.LungVolL = LungNeutralL
			}
		}
		// Only reset exhale timer when the player has released exhale (input 0)
		// and lungs have returned to neutral — prevents re-exhale while still holding key
		if lungInput >= 0 && m.LungVolL >= LungNeutralL {
			m.ExhaleHeldS = 0
		}
	}

	// 3. Buoyancy forces
	wingVol := m.WingGasL / ambientP
	lungBuoy := (m.LungVolL - LungNeutralL) * WaterDensity // relative to neutral breathing
	suitBuoy := m.Gear.SuitBuoyKg / math.Pow(ambientP, m.Gear.SuitCompExp)
	wingBuoy := wingVol * WaterDensity
	netDownKg := m.Gear.OverweightKg - wingBuoy - suitBuoy - lungBuoy

	// 4. Acceleration (positive = sinking)
	accel := netDownKg * G / m.Gear.DiverMassKg

	// 5. Drag (opposes velocity)
	drag := DragK * m.VelocityMS * math.Abs(m.VelocityMS) / m.Gear.DiverMassKg
	accel -= drag

	// 6. Integrate
	m.VelocityMS += accel * dt
	newDepth = depth + m.VelocityMS*dt
	if newDepth < 0 {
		newDepth = 0
		m.VelocityMS = 0
	}

	return newDepth, gasConsumedL
}

// NetBuoyancyKg returns the net buoyancy at the given depth.
// Positive = floating up, negative = sinking.
func (m *Model) NetBuoyancyKg(depth float64) float64 {
	ambientP := 1.0 + depth/10.0
	wingVol := m.WingGasL / ambientP
	lungBuoy := (m.LungVolL - LungNeutralL) * WaterDensity
	suitBuoy := m.Gear.SuitBuoyKg / math.Pow(ambientP, m.Gear.SuitCompExp)
	wingBuoy := wingVol * WaterDensity
	// netDownKg is positive when sinking; negate for "buoyancy" (positive = floating)
	return wingBuoy + suitBuoy + lungBuoy - m.Gear.OverweightKg
}

// VelocityMMin returns the current velocity in m/min (positive = descending).
func (m *Model) VelocityMMin() float64 {
	return m.VelocityMS * 60.0
}
