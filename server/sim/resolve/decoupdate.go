package resolve

import (
	"fmt"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// ApplyDecoUpdate updates tissue loading and checks deco obligations.
// Caller must skip dead/surfaced divers before calling.
func ApplyDecoUpdate(d *DiverData, turnMin float64) []protocol.Event {
	var events []protocol.Event

	if d.ActiveGas >= len(d.Cylinders) || d.DecoModel == nil {
		return events
	}

	mix := d.Cylinders[d.ActiveGas].Mix
	d.DecoModel.Update(d.DepthM, mix, turnMin)

	ceiling := d.DecoModel.Ceiling()
	if ceiling > 0 && d.DepthM < ceiling {
		events = append(events, protocol.Event{
			ID:          "ceiling_violation",
			Description: fmt.Sprintf("CEILING VIOLATION! Ceiling is %.0fm, you are at %.0fm", ceiling, d.DepthM),
			Severity:    protocol.SeverityDanger,
			Effects:     []string{"stress+30"},
		})
		d.Physio.AddStress(30)
	}

	return events
}
