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

// GearPresets lists all available suit configurations.
// SuitBuoyKg = buoyancy at surface from suit material + trapped gas.
// SuitCompExp = compression exponent (higher = more buoyancy loss at depth).
// WingCapL and OverweightKg are legacy fallbacks for plans without explicit Wing/Backplate.
var GearPresets = []GearPreset{
	// Wetsuits
	{ID: "scubapro_everflex_3", Label: "Scubapro Everflex 3mm", SuitType: "wetsuit", SuitBuoyKg: 3.5, SuitCompExp: 0.35, WingCapL: 18, OverweightKg: 5},
	{ID: "scubapro_everflex_5", Label: "Scubapro Everflex 5mm", SuitType: "wetsuit", SuitBuoyKg: 5.5, SuitCompExp: 0.30, WingCapL: 18, OverweightKg: 7},
	{ID: "scubapro_everflex_7", Label: "Scubapro Everflex 7mm", SuitType: "wetsuit", SuitBuoyKg: 7.5, SuitCompExp: 0.28, WingCapL: 18, OverweightKg: 9},
	{ID: "wp_w30", Label: "Waterproof W30 2.5mm", SuitType: "wetsuit", SuitBuoyKg: 2.5, SuitCompExp: 0.40, WingCapL: 18, OverweightKg: 4},
	{ID: "wp_w4_5", Label: "Waterproof W4 5mm", SuitType: "wetsuit", SuitBuoyKg: 5.5, SuitCompExp: 0.30, WingCapL: 18, OverweightKg: 7},
	{ID: "wp_w7", Label: "Waterproof W7 7mm", SuitType: "wetsuit", SuitBuoyKg: 7.5, SuitCompExp: 0.28, WingCapL: 18, OverweightKg: 9},
	{ID: "bare_velocity_3", Label: "Bare Velocity 3mm", SuitType: "wetsuit", SuitBuoyKg: 3.0, SuitCompExp: 0.35, WingCapL: 18, OverweightKg: 4},
	{ID: "bare_velocity_5", Label: "Bare Velocity 5mm", SuitType: "wetsuit", SuitBuoyKg: 5.0, SuitCompExp: 0.30, WingCapL: 18, OverweightKg: 6},
	{ID: "bare_velocity_7", Label: "Bare Velocity 7mm", SuitType: "wetsuit", SuitBuoyKg: 7.0, SuitCompExp: 0.28, WingCapL: 18, OverweightKg: 8},
	{ID: "fourthelement_thermocline", Label: "Fourth Element Thermocline", SuitType: "wetsuit", SuitBuoyKg: 1.5, SuitCompExp: 0.45, WingCapL: 18, OverweightKg: 3},
	{ID: "fourthelement_xenos_5", Label: "Fourth Element Xenos 5mm", SuitType: "wetsuit", SuitBuoyKg: 5.0, SuitCompExp: 0.30, WingCapL: 18, OverweightKg: 6},
	{ID: "fourthelement_xenos_7", Label: "Fourth Element Xenos 7mm", SuitType: "wetsuit", SuitBuoyKg: 7.0, SuitCompExp: 0.28, WingCapL: 18, OverweightKg: 8},
	// Drysuits — neoprene
	{ID: "wp_d7", Label: "Waterproof D7", SuitType: "drysuit", SuitBuoyKg: 5.0, SuitCompExp: 0.15, WingCapL: 18, OverweightKg: 8},
	// Drysuits — membrane / trilaminate
	{ID: "santi_emotion", Label: "Santi E.Motion+", SuitType: "drysuit", SuitBuoyKg: 1.8, SuitCompExp: 0.08, WingCapL: 18, OverweightKg: 6},
	{ID: "santi_enduro", Label: "Santi Enduro", SuitType: "drysuit", SuitBuoyKg: 2.2, SuitCompExp: 0.08, WingCapL: 18, OverweightKg: 7},
	{ID: "ursuit_softdura", Label: "Ursuit Softdura", SuitType: "drysuit", SuitBuoyKg: 2.5, SuitCompExp: 0.08, WingCapL: 18, OverweightKg: 7},
	{ID: "wp_d10", Label: "Waterproof D10 Pro ISS", SuitType: "drysuit", SuitBuoyKg: 2.0, SuitCompExp: 0.08, WingCapL: 18, OverweightKg: 6},
	{ID: "fe_argonaut", Label: "Fourth Element Argonaut", SuitType: "drysuit", SuitBuoyKg: 2.0, SuitCompExp: 0.08, WingCapL: 18, OverweightKg: 6},
	// No suit
	{ID: "none", Label: "No Suit", SuitType: "none", SuitBuoyKg: 0, SuitCompExp: 0, WingCapL: 18, OverweightKg: 2},
}

// DefaultGearPreset returns the first preset (Scubapro Everflex 5mm).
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

// Wing describes a backmount wing (buoyancy cell) with real-world specs.
type Wing struct {
	ID        string  `json:"id"`
	Label     string  `json:"label"`
	CapacityL float64 `json:"capacity_l"`
	WeightKg  float64 `json:"weight_kg"`  // dry weight
	BPW       bool    `json:"bpw"`        // true if this wing uses a backplate (BPW system)
}

// WingPresets lists available wings and wing-vests with manufacturer specs.
// Capacities in liters, derived from manufacturer lift ratings (lb / 2.2 / 1.025).
// BPW wings mount on a separate backplate; wing-vests (BPW=false) have an integrated harness.
var WingPresets = []Wing{
	// Wing-vests (no backplate)
	{ID: "cressi_travelight", Label: "Cressi Travelight", CapacityL: 12, WeightKg: 2.2, BPW: false},
	{ID: "cressi_aquawing", Label: "Cressi Aquawing Plus", CapacityL: 14, WeightKg: 2.8, BPW: false},
	{ID: "cressi_air_travel", Label: "Cressi Air Travel", CapacityL: 9, WeightKg: 2.5, BPW: false},
	// BPW wings
	{ID: "halcyon_eclipse_20", Label: "Halcyon Eclipse 20", CapacityL: 9, WeightKg: 1.5, BPW: true},
	{ID: "halcyon_eclipse_30", Label: "Halcyon Eclipse 30", CapacityL: 13, WeightKg: 1.8, BPW: true},
	{ID: "agir_blackbird_30", Label: "Agir Blackbird 30", CapacityL: 13, WeightKg: 1.8, BPW: true},
	{ID: "agir_blackbird_36", Label: "Agir Blackbird 36", CapacityL: 16, WeightKg: 2.0, BPW: true},
	{ID: "dive_rite_voyager", Label: "Dive Rite Voyager XT", CapacityL: 16, WeightKg: 2.3, BPW: true},
	{ID: "xdeep_ghost", Label: "xDeep NX Ghost", CapacityL: 17, WeightKg: 2.1, BPW: true},
	{ID: "halcyon_evolve_40", Label: "Halcyon Evolve 40", CapacityL: 18, WeightKg: 2.3, BPW: true},
	{ID: "oms_deep_ocean", Label: "OMS Deep Ocean 2.0", CapacityL: 27, WeightKg: 2.9, BPW: true},
	{ID: "halcyon_evolve_60", Label: "Halcyon Evolve 60", CapacityL: 27, WeightKg: 3.2, BPW: true},
}

// FindWing returns the wing with the given ID, or an empty Wing if not found.
func FindWing(id string) Wing {
	for _, w := range WingPresets {
		if w.ID == id {
			return w
		}
	}
	return Wing{}
}

// Backplate describes a backplate for a BPW system.
type Backplate struct {
	ID          string  `json:"id"`
	Label       string  `json:"label"`
	WeightKg    float64 `json:"weight_kg"`      // dry weight
	InWaterKg   float64 `json:"in_water_kg"`    // negative buoyancy contribution
	ThicknessMM float64 `json:"thickness_mm"`   // plate thickness in millimeters
}

// BackplatePresets lists available backplates.
var BackplatePresets = []Backplate{
	{ID: "steel", Label: "Steel Backplate", WeightKg: 2.7, InWaterKg: 2.4, ThicknessMM: 3},
	{ID: "aluminum", Label: "Aluminum Backplate", WeightKg: 0.7, InWaterKg: 0.1, ThicknessMM: 3},
}

// FindBackplate returns the backplate with the given ID, or an empty Backplate if not found.
func FindBackplate(id string) Backplate {
	for _, b := range BackplatePresets {
		if b.ID == id {
			return b
		}
	}
	return Backplate{}
}

// Fin describes a pair of diving fins with real-world specs.
type Fin struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	WeightKg float64 `json:"weight_kg"` // dry weight per pair
}

// FinPresets lists available fins with manufacturer specs.
var FinPresets = []Fin{
	// Recreational
	{ID: "cressi_frog_plus", Label: "Cressi Frog Plus", WeightKg: 0.9},
	{ID: "mares_avanti_quattro", Label: "Mares Avanti Quattro+", WeightKg: 1.9},
	{ID: "scubapro_seawing_nova", Label: "Scubapro Seawing Nova", WeightKg: 2.1},
	// Technical
	{ID: "hollis_f1", Label: "Hollis F1", WeightKg: 1.9},
	{ID: "dive_rite_xt", Label: "Dive Rite XT", WeightKg: 1.8},
	{ID: "apeks_rk3", Label: "Apeks RK3", WeightKg: 2.2},
	{ID: "scubapro_jet_fin", Label: "ScubaPro Jet Fin", WeightKg: 3.1},
}

// FindFin returns the fin with the given ID, or an empty Fin if not found.
func FindFin(id string) Fin {
	for _, f := range FinPresets {
		if f.ID == id {
			return f
		}
	}
	return Fin{}
}
