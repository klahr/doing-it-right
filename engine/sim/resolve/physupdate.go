package resolve

import (
	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/engine/sim/gas"
)

// ApplyPhysiology updates all physiology systems for a turn.
// Caller must skip dead/surfaced divers before calling.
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

	// Oxygen toxicity
	ppo2 := gas.PPO2(mix.FO2, d.DepthM)
	d.Physio.UpdateCNS(ppo2, ctx.TurnMin)

	// PPO2 >= 2.0 is immediately lethal (seizure underwater = drowning)
	if ppo2 >= 2.0 {
		events = append(events, protocol.Event{
			ID:          "ppo2_seizure",
			Description: "Oxygen toxicity seizure — you have drowned.",
			Severity:    protocol.SeverityCritical,
		})
		d.Status = protocol.StatusDead
		return events
	}
	// CNS >= 150% is also fatal even at lower PPO2
	if d.Physio.CNSPct >= 150 {
		events = append(events, protocol.Event{
			ID:          "cns_seizure",
			Description: "CNS oxygen toxicity seizure — you have drowned.",
			Severity:    protocol.SeverityCritical,
		})
		d.Status = protocol.StatusDead
		return events
	}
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

	// Stress decay
	d.Physio.DecayStress()

	// Update overall status
	updateStatus(d)

	return events
}

func updateStatus(d *DiverData) {
	// Don't overwrite terminal states set by movement (surfaced) or earlier checks (dead)
	if d.Status == protocol.StatusSurfaced || d.Status == protocol.StatusDead {
		return
	}
	switch {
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
