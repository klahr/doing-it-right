package gas

import "git.sr.ht/~klahr/doing-it-right/protocol"

// Mix represents a breathing gas mixture.
type Mix struct {
	Label string
	FO2   float64
	FHe   float64
	FN2   float64
	MOD   float64
}

// AirMix returns standard air.
func AirMix() Mix {
	return Mix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7}
}

// Cylinder represents a gas cylinder with current pressure.
type Cylinder struct {
	Mix           Mix
	VolumeLiters  float64 // physical volume
	StartPressure float64 // bar
	Pressure      float64 // bar, current
	IsActive      bool
}

// RemainingLiters returns the remaining gas in liters at surface pressure.
func (c *Cylinder) RemainingLiters() float64 {
	return c.Pressure * c.VolumeLiters
}

// Consume reduces cylinder pressure by the given amount in bar.
// Returns the actual amount consumed (may be less if cylinder runs out).
func (c *Cylinder) Consume(bar float64) float64 {
	if bar <= 0 {
		return 0
	}
	if bar > c.Pressure {
		consumed := c.Pressure
		c.Pressure = 0
		return consumed
	}
	c.Pressure -= bar
	return bar
}

// IsEmpty returns true if the cylinder has no gas remaining.
func (c *Cylinder) IsEmpty() bool {
	return c.Pressure <= 0
}

// CylinderFromProto converts a protocol CylinderState to a sim Cylinder.
func CylinderFromProto(cs protocol.CylinderState) Cylinder {
	return Cylinder{
		Mix: Mix{
			Label: cs.GasMix.Label,
			FO2:   cs.GasMix.FO2,
			FHe:   cs.GasMix.FHe,
			FN2:   cs.GasMix.FN2,
			MOD:   cs.GasMix.MOD,
		},
		VolumeLiters:  cs.VolumeLiters,
		StartPressure: cs.StartPressure,
		Pressure:      cs.Pressure,
		IsActive:      cs.IsActive,
	}
}

// ToProto converts a sim Cylinder to a protocol CylinderState.
func (c *Cylinder) ToProto() protocol.CylinderState {
	return protocol.CylinderState{
		GasMix: protocol.GasMix{
			Label: c.Mix.Label,
			FO2:   c.Mix.FO2,
			FHe:   c.Mix.FHe,
			FN2:   c.Mix.FN2,
			MOD:   c.Mix.MOD,
		},
		VolumeLiters:  c.VolumeLiters,
		StartPressure: c.StartPressure,
		Pressure:      c.Pressure,
		IsActive:      c.IsActive,
	}
}
