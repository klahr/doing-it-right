package resolve

import (
	"fmt"
	"math"
	"strings"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// BuildNarration creates a human-readable turn narration.
func BuildNarration(action protocol.Action, d *DiverData, events []protocol.Event) string {
	var parts []string

	switch action.Type {
	case protocol.ActionHold:
		parts = append(parts, fmt.Sprintf("holds at %.0fm", d.DepthM))
	case protocol.ActionSetRate:
		vel := 0.0
		if d.Buoyancy != nil {
			vel = d.Buoyancy.VelocityMMin()
		}
		if vel > 1 {
			parts = append(parts, fmt.Sprintf("descending at %.0f m/min (%.0fm)", vel, d.DepthM))
		} else if vel < -1 {
			parts = append(parts, fmt.Sprintf("ascending at %.0f m/min (%.0fm)", math.Abs(vel), d.DepthM))
		} else {
			parts = append(parts, fmt.Sprintf("hovering at %.0fm", d.DepthM))
		}
	case protocol.ActionSwitchGas:
		if d.ActiveGas < len(d.Cylinders) {
			parts = append(parts, fmt.Sprintf("switches to %s", d.Cylinders[d.ActiveGas].Mix.Label))
		}
	case protocol.ActionDeployDSMB:
		parts = append(parts, "deploys DSMB")
	case protocol.ActionSignalBuddy:
		parts = append(parts, "signals buddy")
	case protocol.ActionAbort:
		parts = append(parts, "initiates emergency ascent!")
	case protocol.ActionAttach:
		parts = append(parts, "grabs treasure")
	case protocol.ActionDetach:
		parts = append(parts, "drops treasure")
	}

	// Swim narration
	if d.Swim != nil {
		swimVel := d.Swim.VelocityMMin()
		if swimVel > 1 {
			parts = append(parts, fmt.Sprintf("swimming forward at %.0f m/min (pos %.0fm)", swimVel, d.PosM))
		} else if swimVel < -1 {
			parts = append(parts, fmt.Sprintf("swimming back at %.0f m/min (pos %.0fm)", math.Abs(swimVel), d.PosM))
		}
	}

	for _, ev := range events {
		parts = append(parts, ev.Description)
	}

	if d.Status == protocol.StatusSurfaced {
		parts = append(parts, "reaches the surface")
	}

	return strings.Join(parts, ". ") + "."
}
