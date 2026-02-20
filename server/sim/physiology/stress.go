package physiology

// State holds all physiology state for one diver.
type State struct {
	StressPct   float64 // 0–100
	CNSPct      float64 // 0–100+
	NarcosisSev int     // 0–3
	ColdPct     float64 // 0–100
	FatiguePct  float64 // 0–100
	Workload    float64 // current multiplier (1.0 = resting)
}

// NewState creates a fresh physiology state.
func NewState() *State {
	return &State{
		Workload: 1.0,
	}
}

// stressDecayRate is the fraction of stress that decays per turn.
const stressDecayRate = 0.02

// AddStress adds stress and clamps to [0, 100].
func (s *State) AddStress(amount float64) {
	s.StressPct += amount
	if s.StressPct > 100 {
		s.StressPct = 100
	}
}

// DecayStress reduces stress by the decay rate per turn.
func (s *State) DecayStress() {
	s.StressPct -= stressDecayRate * 100
	if s.StressPct < 0 {
		s.StressPct = 0
	}
}

// StressMultiplier returns the gas consumption multiplier from stress.
// Ranges from 1.0 (no stress) to 2.0 (max stress).
func (s *State) StressMultiplier() float64 {
	return 1.0 + s.StressPct/100.0
}
