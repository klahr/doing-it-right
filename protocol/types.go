package protocol

// GasMix describes a breathing gas mixture.
type GasMix struct {
	Label string  `json:"label"`   // e.g. "Air", "EAN32", "Tx21/35"
	FO2   float64 `json:"fo2"`     // fraction O2 (0.0–1.0)
	FHe   float64 `json:"fhe"`     // fraction He (0.0–1.0)
	FN2   float64 `json:"fn2"`     // fraction N2 (computed: 1 - FO2 - FHe)
	MOD   float64 `json:"mod"`     // max operating depth (meters)
}

// CylinderState represents the current state of a gas cylinder.
type CylinderState struct {
	GasMix        GasMix  `json:"gas_mix"`
	VolumeLiters  float64 `json:"volume_liters"`   // physical volume of cylinder
	StartPressure float64 `json:"start_pressure"`  // bar, initial fill
	Pressure      float64 `json:"pressure"`        // bar, current
	IsActive      bool    `json:"is_active"`       // currently breathing from this
}

// DiverStatus indicates the diver's overall condition.
type DiverStatus string

const (
	StatusOK       DiverStatus = "OK"
	StatusStressed DiverStatus = "STRESSED"
	StatusImpaired DiverStatus = "IMPAIRED"
	StatusCritical DiverStatus = "CRITICAL"
	StatusSurfaced DiverStatus = "SURFACED"
	StatusDead     DiverStatus = "DEAD"
)

// NarcosisSeverity classifies nitrogen narcosis level.
type NarcosisSeverity int

const (
	NarcosisNone     NarcosisSeverity = 0
	NarcosisMild     NarcosisSeverity = 1
	NarcosisModerate NarcosisSeverity = 2
	NarcosisSevere   NarcosisSeverity = 3
)

// DiverStateView is the client-visible state of a diver.
type DiverStateView struct {
	PlayerID     string           `json:"player_id"`
	DisplayName  string           `json:"display_name"`
	DepthM       float64          `json:"depth_m"`
	Cylinders    []CylinderState  `json:"cylinders"`
	ActiveGas    int              `json:"active_gas"`    // index into Cylinders
	PPO2         float64          `json:"ppo2"`
	ENDAM        float64          `json:"end_am"`        // equivalent narcotic depth (meters)
	NDLMin       float64          `json:"ndl_min"`       // no-deco limit remaining
	CeilingM     float64          `json:"ceiling_m"`     // deco ceiling
	TTSMin       float64          `json:"tts_min"`       // time to surface
	StressPct    float64          `json:"stress_pct"`    // 0–100
	CNSPct       float64          `json:"cns_pct"`       // 0–100+
	Narcosis     NarcosisSeverity `json:"narcosis"`
	ColdPct      float64          `json:"cold_pct"`      // 0–100
	FatiguePct   float64          `json:"fatigue_pct"`   // 0–100
	Workload     float64          `json:"workload"`      // current multiplier
	RateMMin     float64          `json:"rate_mmin"`     // current vertical velocity (m/min, positive=descend)
	WingGasL     float64          `json:"wing_gas_l"`    // current wing gas (surface-equiv L)
	WingCapL     float64          `json:"wing_cap_l"`    // wing capacity
	LungVolL     float64          `json:"lung_vol_l"`    // current lung volume (liters)
	BuoyancyKg       float64          `json:"buoyancy_kg"`       // net buoyancy (positive = floating)
	SafetyStopDurMin float64          `json:"safety_stop_dur"`   // planned safety stop duration (0 = none)
	SafetyStopTimeMin float64         `json:"safety_stop_time"`  // accumulated time in safety zone
	Status           DiverStatus      `json:"status"`
	RunTimeMin   float64          `json:"run_time_min"`  // total elapsed dive time
	MaxDepthM    float64          `json:"max_depth_m"`
	AvgDepthM    float64          `json:"avg_depth_m"`
	GasConsumedL float64          `json:"gas_consumed_l"` // total liters consumed
}

// DefaultDiverWeightKg is the default diver body mass.
const DefaultDiverWeightKg = 80.0

// DefaultSACRate is the default surface air consumption rate in liters per minute.
const DefaultSACRate = 15.0

// PlayerInfo is the lobby-visible information about a connected player.
type PlayerInfo struct {
	ID            string  `json:"id"`
	DisplayName   string  `json:"display_name"`
	DiverWeightKg float64 `json:"diver_weight_kg"` // body mass (kg)
	SACRate       float64 `json:"sac_rate"`         // surface air consumption (L/min)
	IsHost        bool    `json:"is_host"`
	IsReady       bool    `json:"is_ready"`
	IsConnected   bool    `json:"is_connected"`
}
