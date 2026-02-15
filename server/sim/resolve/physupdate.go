package resolve

import (
	"math"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim/gas"
)

// ApplyPhysiology updates all physiology systems for a turn.
func ApplyPhysiology(action protocol.Action, d *DiverData, ctx *TurnContext) []protocol.Event {
	var events []protocol.Event

	if d.ActiveGas >= len(d.Cylinders) {
		return events
	}
	mix := d.Cylinders[d.ActiveGas].Mix

	// Workload
	d.Physio.UpdateWorkload(action, ctx.Site.CurrentKnots)

	// Narcosis
	d.Physio.UpdateNarcosis(d.DepthM, mix.FN2)
	if d.Physio.NarcosisSev >= 2 {
		events = append(events, protocol.Event{
			ID:          "narcosis",
			Description: "Nitrogen narcosis is affecting your judgment.",
			Severity:    protocol.SeverityWarning,
			Effects:     []string{"stress+10"},
		})
		d.Physio.AddStress(10)
	}

	// CNS
	ppo2 := gas.PPO2(mix.FO2, d.DepthM)
	d.Physio.UpdateCNS(ppo2, ctx.TurnMin)
	if d.Physio.CNSPct >= 100 {
		events = append(events, protocol.Event{
			ID:          "cns_danger",
			Description: "CNS oxygen toxicity — EXTREME DANGER!",
			Severity:    protocol.SeverityCritical,
			Effects:     []string{"stress+40"},
		})
		d.Physio.AddStress(40)
	} else if d.Physio.CNSPct >= 80 {
		events = append(events, protocol.Event{
			ID:          "cns_warning",
			Description: "CNS oxygen clock is high — consider reducing PPO2.",
			Severity:    protocol.SeverityWarning,
		})
	}

	// Cold
	temp := ctx.Site.TempAtDepth(d.DepthM)
	d.Physio.UpdateCold(temp, ctx.TurnMin)

	// Fatigue
	d.Physio.UpdateFatigue(ctx.TurnMin)

	// Silt: when diver is near the floor inside a cave, movement kicks up sediment
	updateSilt(d, ctx)

	// Stress decay
	d.Physio.DecayStress()

	// Update overall status
	updateStatus(d)

	return events
}

func updateSilt(d *DiverData, ctx *TurnContext) {
	dt := ctx.TurnMin * 60.0 // seconds

	if ctx.Cave != nil {
		_, floor, inside := ctx.Cave.BoundsAt(d.PosM)
		if inside {
			distToFloor := floor - d.DepthM
			if distToFloor < 1.0 && distToFloor >= 0 && d.Swim != nil {
				// Silt increases proportional to swim velocity when near floor
				swimSpeed := math.Abs(d.Swim.VelocityMS)
				proximity := 1.0 - distToFloor // 0 at 1m away, 1 at floor
				siltAdd := swimSpeed * proximity * 0.5 * dt
				d.SiltLevel += siltAdd
			}
		}
	}

	// Decay
	d.SiltLevel -= 0.02 * dt
	if d.SiltLevel < 0 {
		d.SiltLevel = 0
	}
	if d.SiltLevel > 1 {
		d.SiltLevel = 1
	}
}

func updateStatus(d *DiverData) {
	switch {
	case d.Status == protocol.StatusSurfaced || d.Status == protocol.StatusDead:
		return
	case d.Physio.StressPct >= 90 || d.Physio.CNSPct >= 100:
		d.Status = protocol.StatusCritical
	case d.Physio.NarcosisSev >= 2 || d.Physio.StressPct >= 60:
		d.Status = protocol.StatusImpaired
	case d.Physio.StressPct >= 30:
		d.Status = protocol.StatusStressed
	default:
		d.Status = protocol.StatusOK
	}
}
