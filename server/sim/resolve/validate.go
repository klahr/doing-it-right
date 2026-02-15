package resolve

import "git.sr.ht/~klahr/doing-it-right/protocol"

// ValidateAction checks if the submitted action is valid given diver state.
// Returns the (possibly corrected) action and any warnings.
func ValidateAction(action protocol.Action, d *DiverData) (protocol.Action, []string) {
	var warnings []string

	// Dead or surfaced divers can't act
	if d.Status == protocol.StatusDead || d.Status == protocol.StatusSurfaced {
		return protocol.Action{Type: protocol.ActionHold}, []string{"cannot act in current state"}
	}

	switch action.Type {
	case protocol.ActionSetRate:
		// Rate is now wing input: clamp to [-1, +1]
		if action.Rate > 1 {
			warnings = append(warnings, "wing input clamped to +1")
			action.Rate = 1
		}
		if action.Rate < -1 {
			warnings = append(warnings, "wing input clamped to -1")
			action.Rate = -1
		}
	case protocol.ActionSwitchGas:
		if action.GasIndex < 0 || action.GasIndex >= len(d.Cylinders) {
			warnings = append(warnings, "invalid gas index; defaulting to HOLD")
			action = protocol.Action{Type: protocol.ActionHold}
		}
	default:
		// Other actions are valid as-is
	}

	return action, warnings
}
