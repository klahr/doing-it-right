package sim

import (
	"math"
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim/buoyancy"
	"git.sr.ht/~klahr/doing-it-right/server/sim/deco"
	"git.sr.ht/~klahr/doing-it-right/server/sim/environment"
	"git.sr.ht/~klahr/doing-it-right/server/sim/gas"
	"git.sr.ht/~klahr/doing-it-right/server/sim/physiology"
	"git.sr.ht/~klahr/doing-it-right/server/sim/resolve"
	"git.sr.ht/~klahr/doing-it-right/server/sim/swim"
)


// DiverState holds the full internal state of a diver during the simulation.
type DiverState struct {
	PlayerID    string
	DisplayName string
	DepthM      float64
	PosM        float64 // horizontal position (meters from cave entrance)
	Cylinders   []gas.Cylinder
	ActiveGas   int
	DecoModel   *deco.Model
	Physio      *physiology.State
	Buoyancy    *buoyancy.Model
	Swim        *swim.Model
	Status      protocol.DiverStatus
	RunTimeMin  float64
	MaxDepthM   float64
	DepthSum    float64 // for avg depth
	DepthCount  int
	GasConsumed float64
	MaxPPO2     float64
	MaxENDM     float64
	Profile     []protocol.DepthRecord
	RateMMin    float64 // current vertical velocity for View() (m/min, positive=descend)
	SiltLevel   float64
	HeadBumps   int
	Carrying    []string // treasure IDs being carried
}

// TreasureRuntime tracks a treasure during the simulation.
type TreasureRuntime struct {
	Def      protocol.Treasure
	PosM     float64
	DepthM   float64
	PickedUp bool
	Carriers []string // player IDs carrying this treasure
	// For buddy-required treasures: track attach requests within a window
	AttachRequests map[string]int // playerID → tick of request
}

// Engine manages the simulation state for all divers.
type Engine struct {
	Divers    []*DiverState
	Site      *environment.Site
	Cave      *protocol.CaveMap
	Treasures []*TreasureRuntime
	Tick      int
	TurnMin   float64 // duration of one tick in minutes

	mu         sync.Mutex
	wingInputs map[string]float64          // current wing input per player (-1, 0, +1)
	swimInputs map[string]float64          // current swim input per player (-1 to +1)
	commands   map[string][]protocol.Action // queued discrete commands per player
}

// NewEngine creates a new sim engine from a plan and player list.
func NewEngine(plan *protocol.DivePlan, scenario *protocol.Scenario, players []protocol.PlayerInfo) *Engine {
	site := environment.NewSite(scenario)

	turnMin := 0.05 / 60.0 // 1 tick = 0.05 seconds of sim time (50ms)
	gfLow := 30
	gfHigh := 70
	if plan != nil {
		if plan.GFLow > 0 {
			gfLow = plan.GFLow
		}
		if plan.GFHigh > 0 {
			gfHigh = plan.GFHigh
		}
	}

	hasCave := scenario != nil && scenario.Cave != nil

	divers := make([]*DiverState, len(players))
	for i, p := range players {
		cyls := makeCylinders(plan, scenario)
		ds := &DiverState{
			PlayerID:    p.ID,
			DisplayName: p.DisplayName,
			DepthM:      0,
			Cylinders:   cyls,
			ActiveGas:   0,
			DecoModel:   deco.NewModel(gfLow, gfHigh),
			Physio:      physiology.NewState(),
			Buoyancy:    buoyancy.NewModel(),
			Status:      protocol.StatusOK,
		}
		if hasCave {
			ds.Swim = swim.NewModel()
		}
		divers[i] = ds
	}

	wingInputs := make(map[string]float64, len(players))
	swimInputs := make(map[string]float64, len(players))
	commands := make(map[string][]protocol.Action, len(players))
	for _, p := range players {
		wingInputs[p.ID] = 0
		swimInputs[p.ID] = 0
	}

	var cave *protocol.CaveMap
	var treasures []*TreasureRuntime
	if scenario != nil {
		cave = scenario.Cave
		for _, t := range scenario.Treasures {
			treasures = append(treasures, &TreasureRuntime{
				Def:            t,
				PosM:           t.PosM,
				DepthM:         t.DepthM,
				AttachRequests: make(map[string]int),
			})
		}
	}

	return &Engine{
		Divers:     divers,
		Site:       site,
		Cave:       cave,
		Treasures:  treasures,
		Tick:       0,
		TurnMin:    turnMin,
		wingInputs: wingInputs,
		swimInputs: swimInputs,
		commands:   commands,
	}
}

func makeCylinders(plan *protocol.DivePlan, scenario *protocol.Scenario) []gas.Cylinder {
	var cyls []gas.Cylinder

	// Use plan cylinders if available, else scenario defaults
	var src []protocol.CylinderState
	if plan != nil && len(plan.Cylinders) > 0 {
		src = plan.Cylinders
	} else if scenario != nil && len(scenario.AvailableCylinders) > 0 {
		src = scenario.AvailableCylinders
	}

	if len(src) == 0 {
		// Default: single AL80 with air
		src = []protocol.CylinderState{{
			GasMix:        protocol.GasMix{Label: "Air", FO2: 0.21, FHe: 0, FN2: 0.79, MOD: 56.7},
			VolumeLiters:  11.1,
			StartPressure: 207,
			Pressure:      207,
			IsActive:      true,
		}}
	}

	for _, s := range src {
		cyls = append(cyls, gas.CylinderFromProto(s))
	}
	if len(cyls) > 0 {
		cyls[0].IsActive = true
	}
	return cyls
}

// SetWingInput updates the current wing input for a player.
func (e *Engine) SetWingInput(playerID string, input float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.wingInputs[playerID] = input
}

// SetSwimInput updates the current swim input for a player.
func (e *Engine) SetSwimInput(playerID string, input float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.swimInputs[playerID] = input
}

// QueueCommand queues a discrete command (gas switch, DSMB, abort, attach, detach) for a player.
func (e *Engine) QueueCommand(playerID string, action protocol.Action) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.commands[playerID] = append(e.commands[playerID], action)
}

// ResolveTick processes one tick of simulation and returns a TickMsg.
func (e *Engine) ResolveTick() protocol.TickMsg {
	e.Tick++

	// Snapshot inputs under lock
	e.mu.Lock()
	wingInputs := make(map[string]float64, len(e.wingInputs))
	for k, v := range e.wingInputs {
		wingInputs[k] = v
	}
	swimInputs := make(map[string]float64, len(e.swimInputs))
	for k, v := range e.swimInputs {
		swimInputs[k] = v
	}
	commands := make(map[string][]protocol.Action, len(e.commands))
	for k, v := range e.commands {
		commands[k] = v
	}
	e.commands = make(map[string][]protocol.Action, len(e.Divers))
	e.mu.Unlock()

	// Build actions map: one action per diver per tick
	actions := make(map[string]protocol.Action, len(e.Divers))
	for _, d := range e.Divers {
		pid := d.PlayerID
		cmds := commands[pid]
		if len(cmds) > 0 {
			actions[pid] = cmds[0]
			if len(cmds) > 1 {
				e.mu.Lock()
				e.commands[pid] = append(e.commands[pid], cmds[1:]...)
				e.mu.Unlock()
			}
		} else {
			input := wingInputs[pid]
			actions[pid] = protocol.Action{Type: protocol.ActionSetRate, Rate: input}
		}
	}

	// Build DiverData refs for the resolve pipeline
	diverData := make([]resolve.DiverData, len(e.Divers))
	for i, d := range e.Divers {
		diverData[i] = resolve.DiverData{
			PlayerID:   d.PlayerID,
			DepthM:     d.DepthM,
			PosM:       d.PosM,
			Cylinders:  d.Cylinders,
			ActiveGas:  d.ActiveGas,
			DecoModel:  d.DecoModel,
			Physio:     d.Physio,
			Buoyancy:   d.Buoyancy,
			Swim:       d.Swim,
			Status:     d.Status,
			RunTimeMin: d.RunTimeMin,
			MaxDepthM:  d.MaxDepthM,
			SiltLevel:  d.SiltLevel,
			HeadBumps:  d.HeadBumps,
			Carrying:   d.Carrying,
		}
	}

	ctx := &resolve.TurnContext{
		TurnNumber: e.Tick,
		TurnMin:    e.TurnMin,
		Actions:    actions,
		SwimInputs: swimInputs,
		Site:       e.Site,
		Cave:       e.Cave,
	}

	turnResults := resolve.ResolveTurn(ctx, diverData)

	// Copy results back to engine state
	narrations := make([]string, 0, len(e.Divers))
	var tickEvents []protocol.TickDiverEvents

	for i, d := range e.Divers {
		dd := &diverData[i]
		d.DepthM = dd.DepthM
		d.PosM = dd.PosM
		d.Cylinders = dd.Cylinders
		d.ActiveGas = dd.ActiveGas
		d.Status = dd.Status
		d.RunTimeMin = dd.RunTimeMin
		d.MaxDepthM = dd.MaxDepthM
		d.SiltLevel = dd.SiltLevel
		d.HeadBumps = dd.HeadBumps
		d.Carrying = dd.Carrying
		d.RateMMin = d.Buoyancy.VelocityMMin()

		// Track depth stats + profile
		d.DepthSum += d.DepthM
		d.DepthCount++
		d.Profile = append(d.Profile, protocol.DepthRecord{
			TimeMin: d.RunTimeMin,
			DepthM:  d.DepthM,
		})

		// Track max PPO2 and END
		if d.ActiveGas < len(d.Cylinders) {
			ppo2 := d.Cylinders[d.ActiveGas].Mix.FO2 * (d.DepthM/10 + 1.0)
			if ppo2 > d.MaxPPO2 {
				d.MaxPPO2 = ppo2
			}
			endM := physiology.END(d.DepthM, d.Cylinders[d.ActiveGas].Mix.FN2)
			if endM > d.MaxENDM {
				d.MaxENDM = endM
			}
		}

		// Track gas consumed
		consumed := gas.ConsumptionLiters(
			gas.DefaultSAC, d.DepthM, e.TurnMin,
			d.Physio.Workload, d.Physio.StressMultiplier(), d.Physio.ColdMultiplier(),
		)
		d.GasConsumed += consumed

		if len(turnResults[i].Events) > 0 {
			tickEvents = append(tickEvents, protocol.TickDiverEvents{
				PlayerID: d.PlayerID,
				Events:   turnResults[i].Events,
			})
		}
		if turnResults[i].Narration != "" {
			narrations = append(narrations, turnResults[i].Narration)
		}
	}

	// Post-loop: handle treasure attach/detach
	e.resolveTreasures(actions)

	narration := ""
	if len(narrations) > 0 {
		narration = narrations[0]
		for _, n := range narrations[1:] {
			narration += " " + n
		}
	}

	return protocol.TickMsg{
		Tick:      e.Tick,
		Divers:    e.AllDiverViews(),
		Events:    tickEvents,
		Narration: narration,
		Treasures: e.TreasureStates(),
	}
}

// resolveTreasures handles attach/detach actions and buddy-carry logic.
func (e *Engine) resolveTreasures(actions map[string]protocol.Action) {
	// Process detach first
	for _, d := range e.Divers {
		act := actions[d.PlayerID]
		if act.Type == protocol.ActionDetach {
			e.detachAll(d)
		}
	}

	// Process attach requests
	for _, d := range e.Divers {
		act := actions[d.PlayerID]
		if act.Type == protocol.ActionAttach {
			e.tryAttach(d)
		}
	}

	// Check buddy-carry separation: if carriers of a buddy treasure are >5m apart, drop it
	for _, t := range e.Treasures {
		if !t.PickedUp || !t.Def.NeedsBuddy || len(t.Carriers) < 2 {
			continue
		}
		// Find carrier positions
		var positions []float64
		for _, cid := range t.Carriers {
			for _, d := range e.Divers {
				if d.PlayerID == cid {
					positions = append(positions, d.PosM)
				}
			}
		}
		if len(positions) >= 2 {
			maxSep := 0.0
			for i := 0; i < len(positions); i++ {
				for j := i + 1; j < len(positions); j++ {
					sep := math.Abs(positions[i] - positions[j])
					if sep > maxSep {
						maxSep = sep
					}
				}
			}
			if maxSep > 5.0 {
				// Drop treasure at midpoint
				midPos := 0.0
				midDepth := 0.0
				for _, cid := range t.Carriers {
					for _, d := range e.Divers {
						if d.PlayerID == cid {
							midPos += d.PosM
							midDepth += d.DepthM
							e.removeCarrying(d, t.Def.ID)
						}
					}
				}
				n := float64(len(t.Carriers))
				t.PosM = midPos / n
				t.DepthM = midDepth / n
				t.PickedUp = false
				t.Carriers = nil
				e.updateCarryWeight()
			}
		}
	}

	// Update carried treasure positions to match carriers
	for _, t := range e.Treasures {
		if !t.PickedUp || len(t.Carriers) == 0 {
			continue
		}
		avgPos := 0.0
		avgDepth := 0.0
		n := 0
		for _, cid := range t.Carriers {
			for _, d := range e.Divers {
				if d.PlayerID == cid {
					avgPos += d.PosM
					avgDepth += d.DepthM
					n++
				}
			}
		}
		if n > 0 {
			t.PosM = avgPos / float64(n)
			t.DepthM = avgDepth / float64(n)
		}
	}
}

func (e *Engine) tryAttach(d *DiverState) {
	// Find nearest treasure within 2m
	var best *TreasureRuntime
	bestDist := math.MaxFloat64

	for _, t := range e.Treasures {
		if t.PickedUp {
			continue
		}
		dx := t.PosM - d.PosM
		dy := t.DepthM - d.DepthM
		dist := math.Sqrt(dx*dx + dy*dy)
		if dist < 4.0 && dist < bestDist {
			best = t
			bestDist = dist
		}
	}

	if best == nil {
		return
	}

	if best.Def.NeedsBuddy {
		// Record attach request
		best.AttachRequests[d.PlayerID] = e.Tick

		// Check if another diver also requested within 10 ticks
		for _, other := range e.Divers {
			if other.PlayerID == d.PlayerID {
				continue
			}
			tick, ok := best.AttachRequests[other.PlayerID]
			if !ok || e.Tick-tick > 10 {
				continue
			}
			// Check other diver is within 3m
			dx := other.PosM - best.PosM
			dy := other.DepthM - best.DepthM
			dist := math.Sqrt(dx*dx + dy*dy)
			if dist > 5.0 {
				continue
			}
			// Both divers attach — split weight
			best.PickedUp = true
			best.Carriers = []string{d.PlayerID, other.PlayerID}
			d.Carrying = append(d.Carrying, best.Def.ID)
			other.Carrying = append(other.Carrying, best.Def.ID)
			e.updateCarryWeight()
			return
		}
		// Waiting for buddy
		return
	}

	// Solo treasure: attach directly
	best.PickedUp = true
	best.Carriers = []string{d.PlayerID}
	d.Carrying = append(d.Carrying, best.Def.ID)
	e.updateCarryWeight()
}

func (e *Engine) detachAll(d *DiverState) {
	for _, tid := range d.Carrying {
		for _, t := range e.Treasures {
			if t.Def.ID == tid {
				e.removeCarrier(t, d.PlayerID)
				if len(t.Carriers) == 0 {
					t.PickedUp = false
					t.PosM = d.PosM
					t.DepthM = d.DepthM
				}
			}
		}
	}
	d.Carrying = nil
	e.updateCarryWeight()
}

func (e *Engine) removeCarrier(t *TreasureRuntime, playerID string) {
	for i, c := range t.Carriers {
		if c == playerID {
			t.Carriers = append(t.Carriers[:i], t.Carriers[i+1:]...)
			return
		}
	}
}

func (e *Engine) removeCarrying(d *DiverState, treasureID string) {
	for i, c := range d.Carrying {
		if c == treasureID {
			d.Carrying = append(d.Carrying[:i], d.Carrying[i+1:]...)
			return
		}
	}
}

// updateCarryWeight recalculates ExtraMassKg on all divers based on what they carry.
func (e *Engine) updateCarryWeight() {
	for _, d := range e.Divers {
		total := 0.0
		for _, tid := range d.Carrying {
			for _, t := range e.Treasures {
				if t.Def.ID == tid {
					// Split weight among carriers
					n := len(t.Carriers)
					if n < 1 {
						n = 1
					}
					total += t.Def.MassKg / float64(n)
				}
			}
		}
		d.Buoyancy.ExtraMassKg = total
	}
}

// TreasureStates returns protocol-visible treasure states.
func (e *Engine) TreasureStates() []protocol.TreasureState {
	if len(e.Treasures) == 0 {
		return nil
	}
	states := make([]protocol.TreasureState, len(e.Treasures))
	for i, t := range e.Treasures {
		states[i] = protocol.TreasureState{
			ID:       t.Def.ID,
			Name:     t.Def.Name,
			PosM:     t.PosM,
			DepthM:   t.DepthM,
			PickedUp: t.PickedUp,
			Carriers: t.Carriers,
			Value:    t.Def.Value,
		}
	}
	return states
}

// AllDiverViews returns client-visible state for all divers.
func (e *Engine) AllDiverViews() []protocol.DiverStateView {
	views := make([]protocol.DiverStateView, len(e.Divers))
	for i, d := range e.Divers {
		views[i] = d.View(e.Site)
	}
	return views
}

// CompletionReason returns a description of why the dive ended.
func (e *Engine) CompletionReason() string {
	allSurfaced := true
	anyDead := false
	for _, d := range e.Divers {
		if d.Status == protocol.StatusDead {
			anyDead = true
		}
		if d.Status != protocol.StatusSurfaced {
			allSurfaced = false
		}
	}
	if anyDead {
		return "emergency"
	}
	if allSurfaced {
		return "surfaced"
	}
	return "abort"
}

// IsComplete returns true if the dive is over (all surfaced, dead, or aborted).
func (e *Engine) IsComplete() bool {
	for _, d := range e.Divers {
		if d.Status != protocol.StatusSurfaced && d.Status != protocol.StatusDead {
			return false
		}
	}
	return true
}

// View returns the client-visible state for a diver.
func (d *DiverState) View(site *environment.Site) protocol.DiverStateView {
	cyls := make([]protocol.CylinderState, len(d.Cylinders))
	for i, c := range d.Cylinders {
		cyls[i] = c.ToProto()
	}

	avgDepth := 0.0
	if d.DepthCount > 0 {
		avgDepth = d.DepthSum / float64(d.DepthCount)
	}

	ppo2 := 0.0
	if d.ActiveGas < len(d.Cylinders) {
		ppo2 = d.Cylinders[d.ActiveGas].Mix.FO2 * (d.DepthM/10 + 1.0)
	}

	ndl, ceiling, tts := 0.0, 0.0, 0.0
	endM := 0.0
	if d.ActiveGas < len(d.Cylinders) {
		mix := d.Cylinders[d.ActiveGas].Mix
		if d.DecoModel != nil {
			ndl = d.DecoModel.NDL(d.DepthM, mix)
			ceiling = d.DecoModel.Ceiling()
			tts = d.DecoModel.TTS(d.DepthM, mix)
		}
		endM = physiology.END(d.DepthM, mix.FN2)
	}

	swimMMin := 0.0
	if d.Swim != nil {
		swimMMin = d.Swim.VelocityMMin()
	}

	// Effective visibility: base visibility reduced by silt
	visM := 0.0
	if site != nil {
		visM = site.VisibilityM * (1.0 - d.SiltLevel*0.8)
	}

	return protocol.DiverStateView{
		PlayerID:     d.PlayerID,
		DisplayName:  d.DisplayName,
		DepthM:       d.DepthM,
		Cylinders:    cyls,
		ActiveGas:    d.ActiveGas,
		PPO2:         ppo2,
		ENDAM:        endM,
		NDLMin:       ndl,
		CeilingM:     ceiling,
		TTSMin:       tts,
		StressPct:    d.Physio.StressPct,
		CNSPct:       d.Physio.CNSPct,
		Narcosis:     protocol.NarcosisSeverity(d.Physio.NarcosisSev),
		ColdPct:      d.Physio.ColdPct,
		FatiguePct:   d.Physio.FatiguePct,
		Workload:     d.Physio.Workload,
		RateMMin:     d.RateMMin,
		WingGasL:     d.Buoyancy.WingGasL,
		WingCapL:     buoyancy.WingCapL,
		BuoyancyKg:   d.Buoyancy.NetBuoyancyKg(d.DepthM),
		PosM:         d.PosM,
		SwimMMin:     swimMMin,
		HeadBumps:    d.HeadBumps,
		Carrying:     d.Carrying,
		SiltLevel:    d.SiltLevel,
		VisibilityM:  visM,
		Status:       d.Status,
		RunTimeMin:   d.RunTimeMin,
		MaxDepthM:    d.MaxDepthM,
		AvgDepthM:    avgDepth,
		GasConsumedL: d.GasConsumed,
	}
}
