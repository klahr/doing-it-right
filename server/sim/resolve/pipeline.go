package resolve

import (
	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim/environment"
)

// TurnContext holds all the data needed to resolve a turn.
type TurnContext struct {
	TurnNumber  int
	TurnMin     float64
	Actions     map[string]protocol.Action
	LungInputs  map[string]float64 // lung input per player: -1=exhale, 0=neutral, +1=inhale
	Site        *environment.Site
}

// DiverTurnResult holds one diver's results from a turn resolution.
type DiverTurnResult struct {
	Events    []protocol.Event
	Narration string
	Warnings  []string
}

// ResolveTurn runs the 6-step resolution pipeline.
func ResolveTurn(ctx *TurnContext, divers []DiverData) []DiverTurnResult {
	results := make([]DiverTurnResult, len(divers))

	for i := range divers {
		d := &divers[i]
		action := ctx.Actions[d.PlayerID]

		// Dead or surfaced divers skip all steps
		if d.Status == protocol.StatusDead || d.Status == protocol.StatusSurfaced {
			continue
		}

		// Step 1: Validate
		action, warnings := ValidateAction(action, d)
		results[i].Warnings = warnings

		// Step 2: Movement
		lungInput := ctx.LungInputs[d.PlayerID]
		ApplyMovement(action, d, lungInput, ctx.TurnMin)

		// Step 3: Gas ops
		gasEvents := ApplyGasOps(action, d, ctx.TurnMin)
		results[i].Events = append(results[i].Events, gasEvents...)

		// Step 4: Deco update
		decoEvents := ApplyDecoUpdate(d, ctx.TurnMin)
		results[i].Events = append(results[i].Events, decoEvents...)

		// Step 5: Physiology
		physEvents := ApplyPhysiology(action, d, ctx)
		results[i].Events = append(results[i].Events, physEvents...)

		// Step 6: Summary
		results[i].Narration = BuildNarration(action, d, results[i].Events)
	}

	return results
}
