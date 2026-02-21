package physiology

import (
	"math"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// actionWorkload returns the workload multiplier for a given action.
// For SET_RATE (wing input), actively adjusting the wing adds minor workload.
func actionWorkload(action protocol.Action) float64 {
	switch action.Type {
	case protocol.ActionHold:
		return 1.0
	case protocol.ActionSetRate:
		absInput := math.Abs(action.Rate)
		if absInput < 0.1 {
			return 1.0 // holding, no wing adjustment
		}
		return 1.1 // actively inflating/deflating
	case protocol.ActionSwitchGas:
		return 1.1
	case protocol.ActionDeployDSMB:
		return 1.8
	case protocol.ActionSignalBuddy:
		return 1.1
	case protocol.ActionAbort:
		return 2.5
	default:
		return 1.0
	}
}

// UpdateWorkload sets the workload from the action plus environmental modifiers.
func (s *State) UpdateWorkload(action protocol.Action, currentKnots float64) {
	base := actionWorkload(action)
	// Current adds to workload
	envMod := currentKnots * 0.2
	s.Workload = base + envMod
	if s.Workload < 1.0 {
		s.Workload = 1.0
	}
}
