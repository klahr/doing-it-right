package protocol

// MissionResult summarises whether a diver completed the mission objective.
type MissionResult struct {
	MissionID    string  `json:"mission_id"`
	TargetDepthM float64 `json:"target_depth_m"`
	MaxDepthM    float64 `json:"max_depth_m"`
	Completed    bool    `json:"completed"`
}
