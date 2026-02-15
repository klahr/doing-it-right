package protocol

// Phase represents the current game phase.
type Phase string

const (
	PhaseLobby   Phase = "LOBBY"
	PhasePlanning Phase = "PLANNING"
	PhaseDiving   Phase = "DIVING"
	PhaseDebrief  Phase = "DEBRIEF"
)
