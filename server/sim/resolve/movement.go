package resolve

import "git.sr.ht/~klahr/doing-it-right/protocol"

// ApplyMovement updates the diver's depth using the buoyancy physics model.
// Caller must skip dead/surfaced divers before calling.
func ApplyMovement(action protocol.Action, d *DiverData, lungInput float64, turnMin float64) {
	dt := turnMin * 60.0 // seconds

	switch action.Type {
	case protocol.ActionSetRate:
		// Rate now means wing input: +1=inflate, -1=deflate, 0=hold
		wingInput := action.Rate
		if wingInput > 1 {
			wingInput = 1
		}
		if wingInput < -1 {
			wingInput = -1
		}
		newDepth, gasUsed := d.Buoyancy.Step(wingInput, lungInput, d.DepthM, dt)
		d.DepthM = newDepth
		// Deduct inflation gas from active cylinder
		if gasUsed > 0 && d.ActiveGas < len(d.Cylinders) {
			cyl := &d.Cylinders[d.ActiveGas]
			if cyl.VolumeLiters > 0 {
				bar := gasUsed / cyl.VolumeLiters
				cyl.Consume(bar)
			}
		}

	case protocol.ActionHold:
		// No wing input, but physics still runs
		newDepth, _ := d.Buoyancy.Step(0, lungInput, d.DepthM, dt)
		d.DepthM = newDepth

	case protocol.ActionAbort:
		d.DepthM = 0
		d.Buoyancy.VelocityMS = 0
		d.Status = protocol.StatusSurfaced
		d.Aborted = true
	}

	// Surface check: diver at or near the surface after having been underwater
	if d.DepthM <= 0.5 && d.MaxDepthM >= 1.0 {
		d.DepthM = 0
		d.Buoyancy.VelocityMS = 0
		d.Status = protocol.StatusSurfaced
	}
	if d.DepthM > d.MaxDepthM {
		d.MaxDepthM = d.DepthM
	}
	d.RunTimeMin += turnMin
}
