package sim

import (
	"fmt"
	"math"
	"strings"
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim/buoyancy"
	"git.sr.ht/~klahr/doing-it-right/server/sim/deco"
	"git.sr.ht/~klahr/doing-it-right/server/sim/environment"
	"git.sr.ht/~klahr/doing-it-right/server/sim/gas"
	"git.sr.ht/~klahr/doing-it-right/server/sim/physiology"
	"git.sr.ht/~klahr/doing-it-right/server/sim/resolve"
)

// DiverState holds the full internal state of a diver during the simulation.
type DiverState struct {
	PlayerID    string
	DisplayName string
	SACRate     float64 // surface air consumption (L/min)
	DepthM      float64
	Cylinders   []gas.Cylinder
	ActiveGas   int
	DecoModel   *deco.Model
	Physio      *physiology.State
	Buoyancy    *buoyancy.Model
	Status      protocol.DiverStatus
	RunTimeMin  float64
	MaxDepthM   float64
	DepthSum    float64 // for avg depth
	DepthCount  int
	GasConsumed float64
	MaxPPO2     float64
	MaxENDM     float64
	Profile     []protocol.DepthRecord
	RateMMin         float64 // current vertical velocity for View() (m/min, positive=descend)
	MaxAscentMMin    float64 // max ascent rate (positive value, m/min)
	MaxDescentMMin   float64 // max descent rate (positive value, m/min)
	ViolationCounts    map[string]protocol.Violation // accumulated violations by event ID
	ActiveViolationIDs map[string]bool               // violations active in the previous tick (for edge detection)
	SafetyStopNeeded bool    // true if the plan included a safety stop
	SafetyStopDurMin float64 // planned safety stop duration (minutes)
	SafetyStopTimeMin float64 // accumulated time in safety zone (3–6m)
	PastMaxDepth      bool    // true once diver has started ascending from max depth area
	Aborted           bool    // true if the diver used the emergency abort action
}

// Engine manages the simulation state for all divers.
type Engine struct {
	Divers    []*DiverState
	Site      *environment.Site
	Tick      int
	TurnMin   float64 // duration of one tick in minutes
	TimeScale int     // speed multiplier (1 = normal); ticker runs N times faster

	mu         sync.Mutex
	wingInputs map[string]float64          // current wing input per player (-1, 0, +1)
	lungInputs map[string]float64          // current lung input per player (-1=exhale, 0=neutral, +1=inhale)
	commands   map[string][]protocol.Action // queued discrete commands per player
}

// NewEngine creates a new sim engine from a plan and player list.
func NewEngine(plan *protocol.DivePlan, scenario *protocol.Scenario, timeScale int, players []protocol.PlayerInfo) *Engine {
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

	// Extract safety stop from plan
	safetyNeeded := false
	safetyDur := 0.0
	if plan != nil {
		for _, seg := range plan.Segments {
			if seg.Type == protocol.SegStop && seg.DepthM >= 3 && seg.DepthM <= 6 {
				safetyNeeded = true
				safetyDur = seg.DurMin
				break
			}
		}
	}

	divers := make([]*DiverState, len(players))
	for i, p := range players {
		cyls := makeCylinders(plan, scenario)
		sacRate := p.SACRate
		if sacRate <= 0 {
			sacRate = protocol.DefaultSACRate
		}
		ds := &DiverState{
			PlayerID:           p.ID,
			DisplayName:        p.DisplayName,
			SACRate:            sacRate,
			DepthM:             0,
			Cylinders:          cyls,
			ActiveGas:          0,
			DecoModel:          deco.NewModel(gfLow, gfHigh),
			Physio:             physiology.NewState(),
			Buoyancy:           makeBuoyancyModel(plan, p.DiverWeightKg),
			Status:             protocol.StatusOK,
			ViolationCounts:    make(map[string]protocol.Violation),
			ActiveViolationIDs: make(map[string]bool),
			SafetyStopNeeded:   safetyNeeded,
			SafetyStopDurMin:   safetyDur,
		}
		divers[i] = ds
	}

	wingInputs := make(map[string]float64, len(players))
	lungInputs := make(map[string]float64, len(players))
	commands := make(map[string][]protocol.Action, len(players))
	for _, p := range players {
		wingInputs[p.ID] = 0
		lungInputs[p.ID] = 0
	}

	ts := timeScale
	if ts < 1 {
		ts = 1
	}

	return &Engine{
		Divers:     divers,
		Site:       site,
		Tick:       0,
		TurnMin:    turnMin,
		TimeScale:  ts,
		wingInputs: wingInputs,
		lungInputs: lungInputs,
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

func makeBuoyancyModel(plan *protocol.DivePlan, diverMassKg float64) *buoyancy.Model {
	gear := protocol.DefaultGearPreset()
	weightbeltKg := 0.0
	backplateInWaterKg := 0.0
	if plan != nil {
		if plan.Gear.ID != "" {
			gear = plan.Gear
		}
		weightbeltKg = plan.WeightbeltKg
		backplateInWaterKg = plan.ResolveBackplateInWaterKg()
	}
	wingCapL := gear.WingCapL
	if plan != nil {
		wingCapL = plan.ResolveWingCapacityL()
	}
	return buoyancy.NewModelWithGear(gear, wingCapL, diverMassKg, weightbeltKg, backplateInWaterKg)
}

// SetWingInput updates the current wing input for a player.
func (e *Engine) SetWingInput(playerID string, input float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.wingInputs[playerID] = input
}

// SetLungInput updates the current lung input for a player.
// -1 = exhale, 0 = return to neutral, +1 = inhale.
func (e *Engine) SetLungInput(playerID string, input float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.lungInputs[playerID] = input
}

// QueueCommand queues a discrete command (gas switch, DSMB, abort) for a player.
func (e *Engine) QueueCommand(playerID string, action protocol.Action) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.commands[playerID] = append(e.commands[playerID], action)
}

// StepResult holds per-tick events and narration (without the expensive view).
type StepResult struct {
	Events    []protocol.TickDiverEvents
	Narration string
}

// Step processes one tick of simulation without computing client views.
// Use this for high-speed testing; call AllDiverViews() separately when needed.
func (e *Engine) Step() StepResult {
	e.Tick++

	// Snapshot inputs under lock
	e.mu.Lock()
	wingInputs := make(map[string]float64, len(e.wingInputs))
	for k, v := range e.wingInputs {
		wingInputs[k] = v
	}
	lungInputs := make(map[string]float64, len(e.lungInputs))
	for k, v := range e.lungInputs {
		lungInputs[k] = v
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
			SACRate:    d.SACRate,
			Cylinders:  d.Cylinders,
			ActiveGas:  d.ActiveGas,
			DecoModel:  d.DecoModel,
			Physio:     d.Physio,
			Buoyancy:   d.Buoyancy,
			Status:     d.Status,
			RunTimeMin: d.RunTimeMin,
			MaxDepthM:  d.MaxDepthM,
		}
	}

	ctx := &resolve.TurnContext{
		TurnNumber: e.Tick,
		TurnMin:    e.TurnMin,
		Actions:    actions,
		LungInputs: lungInputs,
		Site:       e.Site,
	}

	turnResults := resolve.ResolveTurn(ctx, diverData)

	// Copy results back to engine state
	var narrations []string
	var tickEvents []protocol.TickDiverEvents

	for i, d := range e.Divers {
		dd := &diverData[i]
		prevStatus := d.Status
		d.DepthM = dd.DepthM
		d.Cylinders = dd.Cylinders
		d.ActiveGas = dd.ActiveGas
		d.Status = dd.Status
		d.RunTimeMin = dd.RunTimeMin
		d.MaxDepthM = dd.MaxDepthM
		d.Aborted = d.Aborted || dd.Aborted
		d.RateMMin = d.Buoyancy.VelocityMMin()

		// Only track stats for divers that were active this tick
		active := prevStatus != protocol.StatusSurfaced && prevStatus != protocol.StatusDead
		if active {
			// Track max rates
			rate := d.RateMMin
			if rate < 0 { // ascending (negative = up)
				absRate := math.Abs(rate)
				if absRate > d.MaxAscentMMin {
					d.MaxAscentMMin = absRate
				}
				if absRate > 9.0 {
					turnResults[i].Events = append(turnResults[i].Events, protocol.Event{
						ID:          "ascent_violation",
						Description: fmt.Sprintf("Ascent rate %.0f m/min exceeds 9 m/min", absRate),
						Severity:    protocol.SeverityDanger,
					})
				}
			} else if rate > d.MaxDescentMMin {
				d.MaxDescentMMin = rate
			}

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
				d.SACRate, d.DepthM, e.TurnMin,
				d.Physio.Workload, d.Physio.StressMultiplier(), d.Physio.ColdMultiplier(),
			)
			d.GasConsumed += consumed

			// Track safety stop: accumulate time in 3–6m zone once ascending from depth
			if d.SafetyStopNeeded {
				if d.DepthM < d.MaxDepthM*0.8 {
					d.PastMaxDepth = true
				}
				if d.PastMaxDepth && d.DepthM >= 3.0 && d.DepthM <= 6.0 {
					d.SafetyStopTimeMin += e.TurnMin
				}
			}
		}

		// Track violations: only count when a violation starts (not active in previous tick)
		currentViolations := make(map[string]bool)
		for _, ev := range turnResults[i].Events {
			if ev.Severity == protocol.SeverityWarning || ev.Severity == protocol.SeverityDanger || ev.Severity == protocol.SeverityCritical {
				currentViolations[ev.ID] = true
				if !d.ActiveViolationIDs[ev.ID] {
					v := d.ViolationCounts[ev.ID]
					v.ID = ev.ID
					v.Description = ev.Description
					v.Severity = ev.Severity
					v.Count++
					d.ViolationCounts[ev.ID] = v
				}
			}
		}
		d.ActiveViolationIDs = currentViolations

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

	return StepResult{
		Events:    tickEvents,
		Narration: strings.Join(narrations, " "),
	}
}

// ResolveTick processes one tick of simulation and returns a TickMsg with full views.
func (e *Engine) ResolveTick() protocol.TickMsg {
	result := e.Step()
	return protocol.TickMsg{
		Tick:      e.Tick,
		Divers:    e.AllDiverViews(),
		Events:    result.Events,
		Narration: result.Narration,
	}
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
// Only valid to call after IsComplete() returns true.
func (e *Engine) CompletionReason() string {
	for _, d := range e.Divers {
		if d.Status == protocol.StatusDead {
			return "emergency"
		}
		if d.Aborted {
			return "abort"
		}
	}
	return "surfaced"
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
	ndl, ceiling, tts := 0.0, 0.0, 0.0
	endM := 0.0
	if d.ActiveGas < len(d.Cylinders) {
		mix := d.Cylinders[d.ActiveGas].Mix
		ppo2 = mix.FO2 * (d.DepthM/10 + 1.0)
		if d.DecoModel != nil {
			ndl = d.DecoModel.NDL(d.DepthM, mix)
			ceiling = d.DecoModel.Ceiling()
			tts = d.DecoModel.TTS(d.DepthM, mix)
		}
		endM = physiology.END(d.DepthM, mix.FN2)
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
		WingCapL:     d.Buoyancy.Gear.WingCapL,
		LungVolL:     d.Buoyancy.LungVolL,
		BuoyancyKg:        d.Buoyancy.NetBuoyancyKg(d.DepthM),
		SafetyStopDurMin:  d.SafetyStopDurMin,
		SafetyStopTimeMin: d.SafetyStopTimeMin,
		Status:            d.Status,
		RunTimeMin:   d.RunTimeMin,
		MaxDepthM:    d.MaxDepthM,
		AvgDepthM:    avgDepth,
		GasConsumedL: d.GasConsumed,
	}
}
