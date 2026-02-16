package protocol

// GearPreset bundles suit type, wing size, and weight into a named configuration.
type GearPreset struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	SuitType    string  `json:"suit_type"` // "wetsuit" or "drysuit"
	SuitBuoyKg  float64 `json:"suit_buoy_kg"`
	SuitCompExp float64 `json:"suit_comp_exp"`
	WingCapL    float64 `json:"wing_cap_l"`
	OverweightKg float64 `json:"overweight_kg"`
}

// GearPresets lists all available gear configurations.
var GearPresets = []GearPreset{
	{ID: "rec_wet", Label: "Rec Wetsuit", SuitType: "wetsuit", SuitBuoyKg: 6.15, SuitCompExp: 0.30, WingCapL: 18, OverweightKg: 7},
	{ID: "rec_dry", Label: "Rec Drysuit", SuitType: "drysuit", SuitBuoyKg: 8.0, SuitCompExp: 0.10, WingCapL: 18, OverweightKg: 9},
	{ID: "tech_wet", Label: "Tech Wetsuit", SuitType: "wetsuit", SuitBuoyKg: 6.15, SuitCompExp: 0.30, WingCapL: 40, OverweightKg: 8},
	{ID: "tech_dry", Label: "Tech Drysuit", SuitType: "drysuit", SuitBuoyKg: 8.0, SuitCompExp: 0.10, WingCapL: 40, OverweightKg: 12},
	{ID: "expedition", Label: "Expedition", SuitType: "drysuit", SuitBuoyKg: 8.0, SuitCompExp: 0.10, WingCapL: 60, OverweightKg: 10},
}

// DefaultGearPreset returns the rec_wet preset.
func DefaultGearPreset() GearPreset {
	return GearPresets[0]
}

// FindGearPreset returns the preset with the given ID, or the default if not found.
func FindGearPreset(id string) GearPreset {
	for _, g := range GearPresets {
		if g.ID == id {
			return g
		}
	}
	return DefaultGearPreset()
}
