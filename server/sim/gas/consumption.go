package gas

// DefaultSAC is the default surface air consumption rate in liters per minute.
const DefaultSAC = 15.0

// Pamb returns the ambient pressure in bar at the given depth.
func Pamb(depthM float64) float64 {
	return depthM/10.0 + 1.0
}

// ConsumptionBar calculates gas consumption in bar for a turn.
// gas_used_bar = (SAC × Pamb × turnMin × workload × stress × cold) / cylVolL
func ConsumptionBar(sacLMin, depthM, turnMin, workload, stressMult, coldMult, cylVolL float64) float64 {
	if cylVolL <= 0 {
		return 0
	}
	pamb := Pamb(depthM)
	return (sacLMin * pamb * turnMin * workload * stressMult * coldMult) / cylVolL
}

// ConsumptionLiters calculates gas consumed in liters at surface pressure.
func ConsumptionLiters(sacLMin, depthM, turnMin, workload, stressMult, coldMult float64) float64 {
	pamb := Pamb(depthM)
	return sacLMin * pamb * turnMin * workload * stressMult * coldMult
}
