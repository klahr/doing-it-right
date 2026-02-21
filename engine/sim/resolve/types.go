package resolve

import (
	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/engine/sim/buoyancy"
	"git.sr.ht/~klahr/doing-it-right/engine/sim/deco"
	"git.sr.ht/~klahr/doing-it-right/engine/sim/gas"
	"git.sr.ht/~klahr/doing-it-right/engine/sim/physiology"
)

// DiverData is a mutable reference to a diver's state used during resolution.
type DiverData struct {
	PlayerID   string
	DepthM     float64
	SACRate    float64 // surface air consumption (L/min)
	Cylinders  []gas.Cylinder
	ActiveGas  int
	DecoModel  *deco.Model
	Physio     *physiology.State
	Buoyancy   *buoyancy.Model
	Status     protocol.DiverStatus
	RunTimeMin float64
	MaxDepthM  float64
	Aborted    bool
}
