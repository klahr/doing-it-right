package protocol

import "encoding/json"

// Envelope wraps all WebSocket messages with a type discriminator.
type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// --- Client → Server messages ---

type ConnectMsg struct {
	DisplayName   string    `json:"display_name"`
	DiverWeightKg float64   `json:"diver_weight_kg,omitempty"` // body mass (kg); 0 = use default 80
	SACRate       float64   `json:"sac_rate,omitempty"`        // surface air consumption (L/min); 0 = use default 15
	ScenarioID    string    `json:"scenario_id,omitempty"`
	Scenario      *Scenario `json:"scenario,omitempty"`
	TimeScale     int       `json:"time_scale,omitempty"` // simulation speed multiplier (0 or 1 = normal)
}

type SetReadyMsg struct {
	Ready bool `json:"ready"`
}

type UpdatePlanMsg struct {
	Plan DivePlan `json:"plan"`
}

type SetRateMsg struct {
	Rate float64 `json:"rate"` // wing input: +1=inflate, -1=deflate, 0=hold
}

type SetLungMsg struct {
	Input float64 `json:"input"` // lung input: +1=inhale, -1=exhale, 0=return to neutral
}

type CommandMsg struct {
	Action Action `json:"action"`
}

type LockPlanMsg struct{}

type ChatMsg struct {
	Text string `json:"text"`
}

type RequestStateMsg struct{}

// --- Server → Client messages ---

type ConnectedMsg struct {
	PlayerID string           `json:"player_id"`
	Phase    Phase            `json:"phase"`
	Plan     *DivePlan        `json:"plan,omitempty"`
	Scenario *Scenario        `json:"scenario,omitempty"`
	Divers   []DiverStateView `json:"divers,omitempty"`
	Tick     int              `json:"tick,omitempty"`
}

type PhaseChangedMsg struct {
	Phase    Phase     `json:"phase"`
	Scenario *Scenario `json:"scenario,omitempty"`
}

type StateSyncMsg struct {
	Phase    Phase            `json:"phase"`
	Players  []PlayerInfo     `json:"players"`
	Plan     *DivePlan        `json:"plan,omitempty"`
	Scenario *Scenario        `json:"scenario,omitempty"`
	Divers   []DiverStateView `json:"divers,omitempty"`
	Tick     int              `json:"tick,omitempty"`
}

type PlanUpdatedMsg struct {
	Plan     DivePlan `json:"plan"`
	PlayerID string   `json:"player_id"`
}

type ReadyStateMsg struct {
	PlayerID string `json:"player_id"`
	Ready    bool   `json:"ready"`
}

// TickDiverEvents holds events for one diver during a tick.
type TickDiverEvents struct {
	PlayerID string  `json:"player_id"`
	Events   []Event `json:"events,omitempty"`
}

type TickMsg struct {
	Tick      int               `json:"tick"`
	Divers    []DiverStateView  `json:"divers"`
	Events    []TickDiverEvents `json:"events,omitempty"`
	Narration string            `json:"narration,omitempty"`
}

type DiveCompleteMsg struct {
	Reason string `json:"reason"` // "surfaced", "abort", "emergency"
}

type MissionCompleteMsg struct {
	Result MissionResult `json:"result"`
}

// DepthRecord is a single point in the depth profile.
type DepthRecord struct {
	TimeMin float64 `json:"time_min"`
	DepthM  float64 `json:"depth_m"`
}

// DiverDebrief summarizes one diver's dive performance.
type DiverDebrief struct {
	PlayerID         string        `json:"player_id"`
	DisplayName      string        `json:"display_name"`
	MaxDepthM        float64       `json:"max_depth_m"`
	AvgDepthM        float64       `json:"avg_depth_m"`
	RunTimeMin       float64       `json:"run_time_min"`
	GasConsumedL     float64       `json:"gas_consumed_l"`
	MaxPPO2          float64       `json:"max_ppo2"`
	MaxENDM          float64       `json:"max_end_m"`
	PeakCNSPct       float64       `json:"peak_cns_pct"`
	PeakStressPct    float64       `json:"peak_stress_pct"`
	MaxAscentMMin  float64     `json:"max_ascent_mmin"`
	MaxDescentMMin float64     `json:"max_descent_mmin"`
	Violations     []Violation `json:"violations,omitempty"`
	Grade            string        `json:"grade"`
	DepthProfile     []DepthRecord `json:"depth_profile"`
	FinalStatus      DiverStatus   `json:"final_status"`
}

type DebriefMsg struct {
	Divers  []DiverDebrief `json:"divers"`
	Summary string         `json:"summary"`
	Grade   string         `json:"grade"`
}

type ErrorMsg struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ServerChatMsg struct {
	PlayerID    string `json:"player_id"`
	DisplayName string `json:"display_name"`
	Text        string `json:"text"`
}

// Message type constants for the envelope Type field.
const (
	// Client → Server
	TypeConnect      = "connect"
	TypeSetReady     = "set_ready"
	TypeUpdatePlan   = "update_plan"
	TypeSetRate      = "set_rate"
	TypeSetLung      = "set_lung"
	TypeCommand      = "command"
	TypeLockPlan     = "lock_plan"
	TypeChat         = "chat"
	TypeRequestState = "request_state"

	// Server → Client
	TypeConnected       = "connected"
	TypePhaseChanged    = "phase_changed"
	TypeStateSync       = "state_sync"
	TypePlanUpdated     = "plan_updated"
	TypeReadyState      = "ready_state"
	TypeTick            = "tick"
	TypeDiveComplete    = "dive_complete"
	TypeMissionComplete = "mission_complete"
	TypeDebrief         = "debrief"
	TypeError           = "error"
	TypeServerChat      = "server_chat"
)

// MakeEnvelope creates an Envelope with the given type and payload.
func MakeEnvelope(msgType string, payload any) (Envelope, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{
		Type:    msgType,
		Payload: json.RawMessage(data),
	}, nil
}
