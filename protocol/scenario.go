package protocol

// TemperatureProfile maps depth ranges to water temperature.
type TemperatureProfile struct {
	DepthM      float64 `json:"depth_m"`
	TemperatureC float64 `json:"temperature_c"`
}

// Scenario defines a dive site and its environmental conditions.
type Scenario struct {
	ID               string               `json:"id"`
	Name             string               `json:"name"`
	Description      string               `json:"description"`
	MaxDepthM        float64              `json:"max_depth_m"`
	BottomType       string               `json:"bottom_type"` // e.g. "reef", "wall", "wreck"
	VisibilityM      float64              `json:"visibility_m"`
	CurrentKnots     float64              `json:"current_knots"`
	TempProfile      []TemperatureProfile `json:"temp_profile"`
	AvailableCylinders []CylinderState    `json:"available_cylinders"`
	DefaultPlan      DivePlan             `json:"default_plan"`
	Cave             *CaveMap             `json:"cave,omitempty"`
	Treasures        []Treasure           `json:"treasures,omitempty"`
	Multiplayer      bool                 `json:"multiplayer,omitempty"` // requires 2+ players
}
