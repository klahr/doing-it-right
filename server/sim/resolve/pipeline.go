package resolve

import (
	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim/environment"
)

// TurnContext holds all the data needed to resolve a turn.
type TurnContext struct {
	TurnNumber int
	TurnMin    float64
	Actions    map[string]protocol.Action
	Site       *environment.Site
}

// DiverTurnResult holds one diver's results from a turn resolution.
type DiverTurnResult struct {
	Events    []protocol.Event
	Narration string
	Warnings  []string
}

// ResolveTurn runs the 7-step resolution pipeline.
// This is the orchestrator — each step is in its own file.
func ResolveTurn(ctx *TurnContext, divers []DiverData) []DiverTurnResult {
	results := make([]DiverTurnResult, len(divers))

	for i := range divers {
		action := ctx.Actions[divers[i].PlayerID]

		// Step 1: Validate
		action, warnings := ValidateAction(action, &divers[i])
		results[i].Warnings = warnings

		// Step 2: Movement
		ApplyMovement(action, &divers[i], ctx.TurnMin)

		// Step 3: Gas ops
		gasEvents := ApplyGasOps(action, &divers[i], ctx.TurnMin)
		results[i].Events = append(results[i].Events, gasEvents...)

		// Step 4: Deco update
		decoEvents := ApplyDecoUpdate(&divers[i], ctx.TurnMin)
		results[i].Events = append(results[i].Events, decoEvents...)

		// Step 5: Physiology
		physEvents := ApplyPhysiology(action, &divers[i], ctx)
		results[i].Events = append(results[i].Events, physEvents...)

		// Step 6: Summary
		results[i].Narration = BuildNarration(action, &divers[i], results[i].Events)
	}

	return results
}
