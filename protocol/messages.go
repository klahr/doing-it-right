package protocol

import "encoding/json"

// Envelope wraps all WebSocket messages with a type discriminator.
type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

// --- Client → Server messages ---

type CreateSessionMsg struct {
	DisplayName string    `json:"display_name"`
	ScenarioID  string    `json:"scenario_id"`
	Scenario    *Scenario `json:"scenario,omitempty"`
	TimeScale   int       `json:"time_scale,omitempty"` // simulation speed multiplier (0 or 1 = normal)
}

type JoinSessionMsg struct {
	SessionCode string `json:"session_code"`
	DisplayName string `json:"display_name"`
}

type ReconnectMsg struct {
	SessionCode    string `json:"session_code"`
	ReconnectToken string `json:"reconnect_token"`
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

type CommandMsg struct {
	Action Action `json:"action"`
}

type StartGameMsg struct{}

type LockPlanMsg struct{}

type ChatMsg struct {
	Text string `json:"text"`
}

type RequestStateMsg struct{}

type LeaveSessionMsg struct{}

// --- Server → Client messages ---

type SessionCreatedMsg struct {
	SessionCode    string `json:"session_code"`
	ReconnectToken string `json:"reconnect_token"`
	PlayerID       string `json:"player_id"`
}

type SessionJoinedMsg struct {
	SessionCode    string       `json:"session_code"`
	ReconnectToken string       `json:"reconnect_token"`
	PlayerID       string       `json:"player_id"`
	Players        []PlayerInfo `json:"players"`
	Phase          Phase        `json:"phase"`
}

type PlayerJoinedMsg struct {
	Player PlayerInfo `json:"player"`
}

type PlayerLeftMsg struct {
	PlayerID    string `json:"player_id"`
	DisplayName string `json:"display_name"`
}

type PlayerReconnectedMsg struct {
	PlayerID    string `json:"player_id"`
	DisplayName string `json:"display_name"`
}

type PhaseChangedMsg struct {
	Phase    Phase    `json:"phase"`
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
	Tick      int              `json:"tick"`
	Divers    []DiverStateView `json:"divers"`
	Events    []TickDiverEvents `json:"events,omitempty"`
	Narration string           `json:"narration,omitempty"`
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
	PlayerID         string         `json:"player_id"`
	DisplayName      string         `json:"display_name"`
	MaxDepthM        float64        `json:"max_depth_m"`
	AvgDepthM        float64        `json:"avg_depth_m"`
	RunTimeMin       float64        `json:"run_time_min"`
	GasConsumedL     float64        `json:"gas_consumed_l"`
	MaxPPO2          float64        `json:"max_ppo2"`
	MaxENDM          float64        `json:"max_end_m"`
	PeakCNSPct       float64        `json:"peak_cns_pct"`
	PeakStressPct    float64        `json:"peak_stress_pct"`
	MaxAscentMMin    float64        `json:"max_ascent_mmin"`
	MaxDescentMMin   float64        `json:"max_descent_mmin"`
	AscentViolations int            `json:"ascent_violations"`
	Grade            string         `json:"grade"`
	DepthProfile     []DepthRecord  `json:"depth_profile"`
	FinalStatus      DiverStatus    `json:"final_status"`
}

type DebriefMsg struct {
	Divers  []DiverDebrief `json:"divers"`
	Outcome string         `json:"outcome"` // "success", "partial", "failure"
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
	TypeCreateSession = "create_session"
	TypeJoinSession   = "join_session"
	TypeReconnect     = "reconnect"
	TypeSetReady      = "set_ready"
	TypeUpdatePlan    = "update_plan"
	TypeSetRate = "set_rate"
	TypeCommand = "command"
	TypeStartGame     = "start_game"
	TypeLockPlan      = "lock_plan"
	TypeChat          = "chat"
	TypeRequestState  = "request_state"
	TypeLeaveSession  = "leave_session"

	// Server → Client
	TypeSessionCreated    = "session_created"
	TypeSessionJoined     = "session_joined"
	TypePlayerJoined      = "player_joined"
	TypePlayerLeft        = "player_left"
	TypePlayerReconnected = "player_reconnected"
	TypePhaseChanged      = "phase_changed"
	TypeStateSync         = "state_sync"
	TypePlanUpdated       = "plan_updated"
	TypeReadyState        = "ready_state"
	TypeTick              = "tick"
	TypeDiveComplete      = "dive_complete"
	TypeMissionComplete   = "mission_complete"
	TypeDebrief           = "debrief"
	TypeError             = "error"
	TypeServerChat        = "server_chat"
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
