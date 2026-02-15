package resolve

// ApplySwim updates the diver's horizontal position using the swim model.
func ApplySwim(swimInput float64, d *DiverData, turnMin float64) {
	if d.Swim == nil {
		return
	}
	if d.Status != "OK" && d.Status != "STRESSED" && d.Status != "IMPAIRED" {
		return
	}

	dt := turnMin * 60.0 // seconds
	dist := d.Swim.Step(swimInput, dt)
	d.PosM += dist

	// Don't allow negative position (before cave entrance)
	if d.PosM < 0 {
		d.PosM = 0
		d.Swim.VelocityMS = 0
	}
}
