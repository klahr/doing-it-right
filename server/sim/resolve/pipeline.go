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
	SwimInputs  map[string]float64 // swim input per player (-1 to +1)
	Site        *environment.Site
	Cave        *protocol.CaveMap
}

// DiverTurnResult holds one diver's results from a turn resolution.
type DiverTurnResult struct {
	Events    []protocol.Event
	Narration string
	Warnings  []string
}

// ResolveTurn runs the 8-step resolution pipeline.
func ResolveTurn(ctx *TurnContext, divers []DiverData) []DiverTurnResult {
	results := make([]DiverTurnResult, len(divers))

	for i := range divers {
		action := ctx.Actions[divers[i].PlayerID]
		swimInput := 0.0
		if ctx.SwimInputs != nil {
			swimInput = ctx.SwimInputs[divers[i].PlayerID]
		}

		// Step 1: Validate
		action, warnings := ValidateAction(action, &divers[i])
		results[i].Warnings = warnings

		// Step 2: Movement (vertical buoyancy)
		ApplyMovement(action, &divers[i], ctx.TurnMin)

		// Step 3: Swim (horizontal movement)
		ApplySwim(swimInput, &divers[i], ctx.TurnMin)

		// Step 4: Collision (cave wall check)
		collisionEvents := ApplyCollision(&divers[i], ctx.Cave)
		results[i].Events = append(results[i].Events, collisionEvents...)

		// Step 5: Gas ops
		gasEvents := ApplyGasOps(action, &divers[i], ctx.TurnMin)
		results[i].Events = append(results[i].Events, gasEvents...)

		// Step 6: Deco update
		decoEvents := ApplyDecoUpdate(&divers[i], ctx.TurnMin)
		results[i].Events = append(results[i].Events, decoEvents...)

		// Step 7: Physiology (+ silt + collision stress)
		physEvents := ApplyPhysiology(action, &divers[i], ctx)
		results[i].Events = append(results[i].Events, physEvents...)

		// Step 8: Summary
		results[i].Narration = BuildNarration(action, &divers[i], results[i].Events)
	}

	return results
}
