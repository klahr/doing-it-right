package resolve

import "git.sr.ht/~klahr/doing-it-right/protocol"

// ValidateAction checks if the submitted action is valid given diver state.
// Caller must skip dead/surfaced divers before calling.
func ValidateAction(action protocol.Action, d *DiverData) protocol.Action {
	switch action.Type {
	case protocol.ActionSetRate:
		// Rate is now wing input: clamp to [-1, +1]
		if action.Rate > 1 {
			action.Rate = 1
		}
		if action.Rate < -1 {
			action.Rate = -1
		}
	case protocol.ActionSwitchGas:
		if action.GasIndex < 0 || action.GasIndex >= len(d.Cylinders) {
			action = protocol.Action{Type: protocol.ActionHold}
		}
	}

	return action
}
