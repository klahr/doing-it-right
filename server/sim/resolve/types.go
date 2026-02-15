package resolve

import (
	"git.sr.ht/~klahr/doing-it-right/protocol"
	"git.sr.ht/~klahr/doing-it-right/server/sim/buoyancy"
	"git.sr.ht/~klahr/doing-it-right/server/sim/deco"
	"git.sr.ht/~klahr/doing-it-right/server/sim/gas"
	"git.sr.ht/~klahr/doing-it-right/server/sim/physiology"
	"git.sr.ht/~klahr/doing-it-right/server/sim/swim"
)

// DiverData is a mutable reference to a diver's state used during resolution.
type DiverData struct {
	PlayerID    string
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
	SiltLevel   float64  // 0–1
	HeadBumps   int      // collision counter
	Carrying    []string // treasure IDs being carried
}
