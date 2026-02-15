package store

import (
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// ReplayLog stores an append-only sequence of tick results for debrief/replay.
type ReplayLog struct {
	mu    sync.Mutex
	ticks []protocol.TickMsg
}

// NewReplayLog creates an empty replay log.
func NewReplayLog() *ReplayLog {
	return &ReplayLog{}
}

// Append adds a tick result to the log.
func (r *ReplayLog) Append(result protocol.TickMsg) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.ticks = append(r.ticks, result)
}

// Ticks returns a copy of all recorded tick results.
func (r *ReplayLog) Ticks() []protocol.TickMsg {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]protocol.TickMsg, len(r.ticks))
	copy(out, r.ticks)
	return out
}

// Len returns the number of recorded ticks.
func (r *ReplayLog) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.ticks)
}
