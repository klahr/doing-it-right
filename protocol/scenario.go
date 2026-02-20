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
	TargetDepthM     float64              `json:"target_depth_m"`
	Order            int                  `json:"order"`
	Rating           string               `json:"rating,omitempty"` // certification level (OW, AOW, Deep, Tech)
	Briefing         string               `json:"briefing,omitempty"`
	BottomType       string               `json:"bottom_type"`
	VisibilityM      float64              `json:"visibility_m"`
	CurrentKnots     float64              `json:"current_knots"`
	TempProfile      []TemperatureProfile `json:"temp_profile"`
	AvailableCylinders []CylinderState    `json:"available_cylinders"`
	AvailableGear      []GearPreset       `json:"available_gear"`
	AvailableWings     []Wing             `json:"available_wings,omitempty"`
	AvailableBackplates []Backplate       `json:"available_backplates,omitempty"`
	AvailableFins       []Fin            `json:"available_fins,omitempty"`
}
