package physiology

// CNS oxygen clock accumulation based on NOAA limits.
// PPO2 → time limit (minutes) for CNS to reach 100%.
// We interpolate linearly between known PPO2/time-limit pairs.

type cnsEntry struct {
	ppo2     float64
	limitMin float64
}

var cnsTable = []cnsEntry{
	{0.60, 720},
	{0.70, 570},
	{0.80, 450},
	{0.90, 360},
	{1.00, 300},
	{1.10, 240},
	{1.20, 210},
	{1.30, 180},
	{1.40, 150},
	{1.50, 120},
	{1.60, 45},
}

// cnsRate returns the CNS% accumulated per minute at the given PPO2.
func cnsRate(ppo2 float64) float64 {
	if ppo2 <= 0.50 {
		return 0
	}

	// Find bounding entries
	for i := 1; i < len(cnsTable); i++ {
		if ppo2 <= cnsTable[i].ppo2 {
			// Interpolate
			low := cnsTable[i-1]
			high := cnsTable[i]
			frac := (ppo2 - low.ppo2) / (high.ppo2 - low.ppo2)
			limitMin := low.limitMin + frac*(high.limitMin-low.limitMin)
			if limitMin <= 0 {
				return 100
			}
			return 100.0 / limitMin
		}
	}
	// Above table max (PPO2 > 1.6): extrapolate aggressively.
	// At PPO2 1.6 the limit is 45 min. Above that, halve the limit
	// for every 0.2 PPO2 increase — seizure comes fast at extreme PPO2.
	last := cnsTable[len(cnsTable)-1]
	excess := (ppo2 - last.ppo2) / 0.2
	limitMin := last.limitMin / (1.0 + excess)
	if limitMin < 1 {
		limitMin = 1
	}
	return 100.0 / limitMin
}

// UpdateCNS accumulates CNS for the given time at the given PPO2.
func (s *State) UpdateCNS(ppo2, timeMin float64) {
	rate := cnsRate(ppo2)
	s.CNSPct += rate * timeMin
}
