package protocol

// EventSeverity classifies how dangerous an event is.
type EventSeverity string

const (
	SeverityInfo    EventSeverity = "INFO"
	SeverityWarning EventSeverity = "WARNING"
	SeverityDanger  EventSeverity = "DANGER"
	SeverityCritical EventSeverity = "CRITICAL"
)

// Event represents something that happened during a turn.
type Event struct {
	ID          string        `json:"id"`
	Description string        `json:"description"`
	Severity    EventSeverity `json:"severity"`
	Effects     []string      `json:"effects,omitempty"`
}

// Violation summarizes a repeated event across a dive.
type Violation struct {
	ID          string        `json:"id"`
	Description string        `json:"description"`
	Severity    EventSeverity `json:"severity"`
	Count       int           `json:"count"`
}
