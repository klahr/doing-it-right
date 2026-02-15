package protocol

// CavePoint defines ceiling and floor depths at one horizontal position.
type CavePoint struct {
	PosM     float64 `json:"pos_m"`
	CeilingM float64 `json:"ceiling_m"` // shallowest passable depth
	FloorM   float64 `json:"floor_m"`   // deepest passable depth
}

// CaveMap is a 2D cross-section: horizontal position vs depth.
// Points are sorted by PosM. Between points, ceiling/floor are linearly interpolated.
type CaveMap struct {
	Points []CavePoint `json:"points"`
}

// BoundsAt returns the interpolated ceiling and floor at the given horizontal position.
// Returns (0, 0, false) if posM is outside the cave (before first point or after last).
func (c *CaveMap) BoundsAt(posM float64) (ceiling, floor float64, inside bool) {
	if c == nil || len(c.Points) == 0 {
		return 0, 0, false
	}
	if posM < c.Points[0].PosM || posM > c.Points[len(c.Points)-1].PosM {
		return 0, 0, false
	}
	if len(c.Points) == 1 {
		return c.Points[0].CeilingM, c.Points[0].FloorM, true
	}
	for i := 1; i < len(c.Points); i++ {
		if posM <= c.Points[i].PosM {
			lo := c.Points[i-1]
			hi := c.Points[i]
			if hi.PosM == lo.PosM {
				return lo.CeilingM, lo.FloorM, true
			}
			frac := (posM - lo.PosM) / (hi.PosM - lo.PosM)
			ceiling = lo.CeilingM + frac*(hi.CeilingM-lo.CeilingM)
			floor = lo.FloorM + frac*(hi.FloorM-lo.FloorM)
			return ceiling, floor, true
		}
	}
	last := c.Points[len(c.Points)-1]
	return last.CeilingM, last.FloorM, true
}

// Length returns the total horizontal length of the cave.
func (c *CaveMap) Length() float64 {
	if c == nil || len(c.Points) == 0 {
		return 0
	}
	return c.Points[len(c.Points)-1].PosM - c.Points[0].PosM
}

// Treasure is an object placed in the cave that divers can pick up.
type Treasure struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	PosM       float64 `json:"pos_m"`
	DepthM     float64 `json:"depth_m"`
	MassKg     float64 `json:"mass_kg"`
	Value      int     `json:"value"`
	NeedsBuddy bool    `json:"needs_buddy"`
}

// TreasureState tracks a treasure's current position and pickup status.
type TreasureState struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	PosM     float64  `json:"pos_m"`
	DepthM   float64  `json:"depth_m"`
	PickedUp bool     `json:"picked_up"`
	Carriers []string `json:"carriers,omitempty"`
	Value    int      `json:"value"`
}
