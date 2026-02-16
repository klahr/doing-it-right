package resolve

import (
	"fmt"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim/gas"
)

// ApplyGasOps handles gas switches and consumption for a turn.
// Caller must skip dead/surfaced divers before calling.
func ApplyGasOps(action protocol.Action, d *DiverData, turnMin float64) []protocol.Event {
	var events []protocol.Event

	// Gas switch
	if action.Type == protocol.ActionSwitchGas {
		if err := gas.ValidateSwitch(d.Cylinders, action.GasIndex, d.DepthM); err != nil {
			events = append(events, protocol.Event{
				ID:          "gas_switch_failed",
				Description: fmt.Sprintf("Gas switch failed: %v", err),
				Severity:    protocol.SeverityWarning,
			})
		} else {
			gas.ExecuteSwitch(d.Cylinders, action.GasIndex)
			d.ActiveGas = action.GasIndex
			events = append(events, protocol.Event{
				ID:          "gas_switched",
				Description: fmt.Sprintf("Switched to %s", d.Cylinders[action.GasIndex].Mix.Label),
				Severity:    protocol.SeverityInfo,
			})
		}
	}

	// Consumption
	if d.ActiveGas < len(d.Cylinders) {
		cyl := &d.Cylinders[d.ActiveGas]
		stressMult := d.Physio.StressMultiplier()
		coldMult := d.Physio.ColdMultiplier()

		barUsed := gas.ConsumptionBar(
			gas.DefaultSAC, d.DepthM, turnMin,
			d.Physio.Workload, stressMult, coldMult,
			cyl.VolumeLiters,
		)
		cyl.Consume(barUsed)

		// PPO2 check
		ppo2 := gas.PPO2(cyl.Mix.FO2, d.DepthM)
		level := gas.ClassifyPPO2(ppo2, gas.MaxPPO2Bottom)
		if level == gas.PPO2Danger {
			events = append(events, protocol.Event{
				ID:          "ppo2_danger",
				Description: fmt.Sprintf("PPO2 is %.2f — DANGER!", ppo2),
				Severity:    protocol.SeverityDanger,
				Effects:     []string{"stress+20"},
			})
			d.Physio.AddStress(20)
		} else if level == gas.PPO2Warning {
			events = append(events, protocol.Event{
				ID:          "ppo2_warning",
				Description: fmt.Sprintf("PPO2 is %.2f — approaching limit", ppo2),
				Severity:    protocol.SeverityWarning,
			})
		}

		// Out of gas
		if cyl.IsEmpty() {
			events = append(events, protocol.Event{
				ID:          "out_of_gas",
				Description: "OUT OF GAS on " + cyl.Mix.Label + "!",
				Severity:    protocol.SeverityCritical,
				Effects:     []string{"stress+50"},
			})
			d.Physio.AddStress(50)
		}
	}

	return events
}
