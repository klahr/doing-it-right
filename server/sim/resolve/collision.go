package resolve

import (
	"math"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim/buoyancy"
)

// ApplyCollision checks if the diver is inside cave walls and resolves collisions.
func ApplyCollision(d *DiverData, cave *protocol.CaveMap) []protocol.Event {
	if cave == nil {
		return nil
	}

	ceiling, floor, inside := cave.BoundsAt(d.PosM)
	if !inside {
		return nil // open water, no collision
	}

	var events []protocol.Event

	if d.DepthM < ceiling {
		impactSpeed := math.Abs(d.Buoyancy.VelocityMS)
		d.DepthM = ceiling + 0.1
		d.Buoyancy.VelocityMS = math.Abs(d.Buoyancy.VelocityMS) * 0.3 // bounce down
		events = append(events, collisionEvent("ceiling", impactSpeed, d))
	}

	if d.DepthM > floor {
		impactSpeed := math.Abs(d.Buoyancy.VelocityMS)
		d.DepthM = floor - 0.1
		d.Buoyancy.VelocityMS = -math.Abs(d.Buoyancy.VelocityMS) * 0.3 // bounce up
		events = append(events, collisionEvent("floor", impactSpeed, d))
	}

	return events
}

func collisionEvent(surface string, impactSpeed float64, d *DiverData) protocol.Event {
	severity := impactSpeed * buoyancy.DiverMassKg
	d.HeadBumps++

	stressAdd := 15.0
	evSev := protocol.SeverityWarning
	desc := "Bumped the " + surface + "."

	if severity > 5 {
		stressAdd = 30
		evSev = protocol.SeverityDanger
		desc = "Hard collision with " + surface + "!"
	}

	d.Physio.AddStress(stressAdd)

	if d.HeadBumps >= 5 {
		d.Status = protocol.StatusCritical
		desc += " Losing consciousness!"
		evSev = protocol.SeverityCritical
	} else if d.HeadBumps >= 3 {
		d.Status = protocol.StatusImpaired
		desc += " Vision blurring..."
	}

	return protocol.Event{
		ID:          "collision_" + surface,
		Description: desc,
		Severity:    evSev,
	}
}
