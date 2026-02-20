package physiology

// fatigueRate is the base fatigue increase per minute.
const fatigueRate = 0.003

// UpdateFatigue accumulates fatigue based on time and workload.
func (s *State) UpdateFatigue(timeMin float64) {
	s.FatiguePct += fatigueRate * 100 * timeMin * s.Workload
	if s.FatiguePct > 100 {
		s.FatiguePct = 100
	}
}
