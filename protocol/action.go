package protocol

// ActionType represents a diver action.
type ActionType string

const (
	ActionHold        ActionType = "HOLD"
	ActionSetRate     ActionType = "SET_RATE"     // wing input: +1=inflate, -1=deflate, 0=hold
	ActionSwitchGas   ActionType = "SWITCH_GAS"
	ActionDeployDSMB  ActionType = "DEPLOY_DSMB"
	ActionSignalBuddy ActionType = "SIGNAL_BUDDY"
	ActionAbort       ActionType = "ABORT"
	ActionAttach      ActionType = "ATTACH"       // pick up nearest treasure
	ActionDetach      ActionType = "DETACH"       // drop carried treasure
)

// Action represents a player's chosen action.
type Action struct {
	Type     ActionType `json:"type"`
	Rate     float64    `json:"rate,omitempty"`      // wing input for SET_RATE: +1=inflate, -1=deflate, 0=hold
	GasIndex int        `json:"gas_index,omitempty"` // cylinder index for SWITCH_GAS
}
