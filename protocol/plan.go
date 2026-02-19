package protocol

import "sort"

// ComputeMOD returns the maximum operating depth (meters) for a given FO2
// at the specified PPO2 limit.
func ComputeMOD(fo2, ppo2Limit float64) float64 {
	if fo2 <= 0 {
		return 0
	}
	return (ppo2Limit/fo2 - 1) * 10
}

// GasPreset is a standard breathing gas configuration.
type GasPreset struct {
	Label    string
	FO2      float64
	FHe      float64
	Volume   float64 // default cylinder volume (L)
	Pressure float64 // default fill pressure (bar)
}

// GasPresets lists standard technical diving gas mixes.
// Back-gas MOD computed at PPO2 1.4; deco gas (>40% O2) at PPO2 1.6.
var GasPresets = []GasPreset{
	{"Air", 0.21, 0.00, 24.0, 232},     // twin-set equivalent
	{"EAN32", 0.32, 0.00, 11.1, 207},    // nitrox back gas / deco
	{"EAN50", 0.50, 0.00, 11.1, 207},    // deco gas
	{"O2", 1.00, 0.00, 11.1, 207},       // shallow deco
	{"Tx21/35", 0.21, 0.35, 24.0, 232},  // trimix back gas
	{"Tx18/45", 0.18, 0.45, 24.0, 232},  // deep trimix
	{"Tx15/55", 0.15, 0.55, 24.0, 232},  // deep trimix
}

// MakeCylinder creates a full CylinderState from a preset.
func MakeCylinder(p GasPreset) CylinderState {
	ppo2 := 1.4
	if p.FO2 > 0.40 {
		ppo2 = 1.6
	}
	mod := ComputeMOD(p.FO2, ppo2)
	fn2 := 1.0 - p.FO2 - p.FHe
	if fn2 < 0 {
		fn2 = 0
	}
	return CylinderState{
		GasMix: GasMix{
			Label: p.Label,
			FO2:   p.FO2,
			FHe:   p.FHe,
			FN2:   fn2,
			MOD:   mod,
		},
		VolumeLiters:  p.Volume,
		StartPressure: p.Pressure,
		Pressure:      p.Pressure,
	}
}

// SegmentType classifies a segment in the dive plan.
type SegmentType string

const (
	SegDescend SegmentType = "descend" // go down
	SegStop    SegmentType = "stop"    // stay at depth (bottom, deco, safety)
	SegAscend  SegmentType = "ascend"  // go up (including to surface)
	SegSwitch  SegmentType = "switch"  // change gas (0 duration)
)

// SegmentTypes lists available segment types for UI cycling.
var SegmentTypes = []SegmentType{SegDescend, SegStop, SegAscend, SegSwitch}

// PlanSegment is one row in the dive slate.
type PlanSegment struct {
	Type   SegmentType `json:"type"`
	DepthM float64     `json:"depth_m"`  // target depth
	DurMin float64     `json:"dur_min"`  // planned minutes at this depth
	Gas    int         `json:"gas"`      // cylinder index
}

// DivePlan is the collaboratively-edited dive plan.
type DivePlan struct {
	ScenarioID   string          `json:"scenario_id"`
	MaxDepthM    float64         `json:"max_depth_m"`
	BottomTimeM  float64         `json:"bottom_time_min"`
	GFLow        int             `json:"gf_low"`          // gradient factor low (0–100)
	GFHigh       int             `json:"gf_high"`         // gradient factor high (0–100)
	WeightbeltKg float64         `json:"weightbelt_kg"`   // lead weight (kg), affects buoyancy
	Gear         GearPreset      `json:"gear"`
	Wing         Wing            `json:"wing,omitzero"`
	Backplate    Backplate       `json:"backplate,omitzero"`
	Fins         Fin             `json:"fins,omitzero"`
	Cylinders    []CylinderState `json:"cylinders"`
	Segments     []PlanSegment   `json:"segments"`
}

// ResolveWingCapacityL returns the wing capacity to use for simulation.
// If a Wing is explicitly set (non-empty ID), its capacity is used.
// Otherwise falls back to the Gear preset's WingCapL for backward compatibility.
func (p *DivePlan) ResolveWingCapacityL() float64 {
	if p.Wing.ID != "" {
		return p.Wing.CapacityL
	}
	return p.Gear.WingCapL
}

// ResolveBackplateInWaterKg returns the backplate's in-water weight contribution.
// Returns 0 for plans without a backplate (legacy fallback).
func (p *DivePlan) ResolveBackplateInWaterKg() float64 {
	if p.Backplate.ID != "" {
		return p.Backplate.InWaterKg
	}
	return 0
}

// DefaultSegments returns the 5 core slate entries seeded from the plan's depth and bottom time.
func (p *DivePlan) DefaultSegments() []PlanSegment {
	depth := p.MaxDepthM
	if depth <= 0 {
		depth = 30
	}
	bt := p.BottomTimeM
	if bt < 0 {
		bt = 20
	}
	segs := []PlanSegment{
		{Type: SegDescend, DepthM: depth, DurMin: depth / 18.0, Gas: 0},
		{Type: SegStop, DepthM: depth, DurMin: bt, Gas: 0},
	}
	// Only include a safety stop when depth is meaningfully above 5m
	if depth > 10 {
		segs = append(segs,
			PlanSegment{Type: SegAscend, DepthM: 5, DurMin: (depth - 5) / 9.0, Gas: 0},
			PlanSegment{Type: SegStop, DepthM: 5, DurMin: 3, Gas: 0},
			PlanSegment{Type: SegAscend, DepthM: 0, DurMin: 5.0 / 3.0, Gas: 0},
		)
	} else {
		segs = append(segs,
			PlanSegment{Type: SegAscend, DepthM: 0, DurMin: depth / 9.0, Gas: 0},
		)
	}
	return segs
}

// BuildSegments fills p.Segments from the high-level plan fields and cylinder MODs.
func (p *DivePlan) BuildSegments() {
	p.Segments = nil
	if p.MaxDepthM <= 0 {
		return
	}

	activeGas := 0

	// 1. Descent: surface → MaxDepthM at 18 m/min
	descentMin := p.MaxDepthM / 18.0
	p.Segments = append(p.Segments, PlanSegment{
		Type:   SegDescend,
		DepthM: p.MaxDepthM,
		DurMin: descentMin,
		Gas:    activeGas,
	})

	// 2. Bottom time at MaxDepthM
	p.Segments = append(p.Segments, PlanSegment{
		Type:   SegStop,
		DepthM: p.MaxDepthM,
		DurMin: p.BottomTimeM,
		Gas:    activeGas,
	})

	// 3. Collect deco/switch gases (cylinder index > 0), sorted by MOD descending
	type switchGas struct {
		index int
		mod   float64
	}
	var switches []switchGas
	for i := 1; i < len(p.Cylinders); i++ {
		switches = append(switches, switchGas{index: i, mod: p.Cylinders[i].GasMix.MOD})
	}
	sort.Slice(switches, func(a, b int) bool {
		return switches[a].mod > switches[b].mod
	})

	currentDepth := p.MaxDepthM

	for _, sw := range switches {
		switchDepth := sw.mod
		if switchDepth >= currentDepth {
			continue // already above this switch depth
		}

		// Ascent to switch depth at 9 m/min
		dist := currentDepth - switchDepth
		ascMin := dist / 9.0
		p.Segments = append(p.Segments, PlanSegment{
			Type:   SegAscend,
			DepthM: switchDepth,
			DurMin: ascMin,
			Gas:    activeGas,
		})
		currentDepth = switchDepth

		// Gas switch (0 duration)
		activeGas = sw.index
		p.Segments = append(p.Segments, PlanSegment{
			Type:   SegSwitch,
			DepthM: switchDepth,
			DurMin: 0,
			Gas:    activeGas,
		})
	}

	// 4. Ascent to 5m at 9 m/min
	if currentDepth > 5 {
		dist := currentDepth - 5
		ascMin := dist / 9.0
		p.Segments = append(p.Segments, PlanSegment{
			Type:   SegAscend,
			DepthM: 5,
			DurMin: ascMin,
			Gas:    activeGas,
		})
		currentDepth = 5
	}

	// 5. Safety stop at 5m, 3 min
	if currentDepth >= 5 {
		p.Segments = append(p.Segments, PlanSegment{
			Type:   SegStop,
			DepthM: 5,
			DurMin: 3,
			Gas:    activeGas,
		})
	}

	// 6. Surface: 5m → 0m at 3 m/min
	surfMin := currentDepth / 3.0
	p.Segments = append(p.Segments, PlanSegment{
		Type:   SegAscend,
		DepthM: 0,
		DurMin: surfMin,
		Gas:    activeGas,
	})
}
