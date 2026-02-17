package protocol

// Phase represents the current game phase.
type Phase string

const (
	PhasePlanning Phase = "PLANNING"
	PhaseDiving   Phase = "DIVING"
	PhaseDebrief  Phase = "DEBRIEF"
)
