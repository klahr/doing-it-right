package transport

import (
	"context"
	"fmt"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Handler processes a received envelope and returns an error if processing fails.
type Handler func(ctx context.Context, env protocol.Envelope) error

// Router dispatches envelopes to registered handlers by message type.
type Router struct {
	handlers map[string]Handler
	fallback Handler
}

// NewRouter creates a new message router.
func NewRouter() *Router {
	return &Router{
		handlers: make(map[string]Handler),
	}
}

// On registers a handler for a specific message type.
func (r *Router) On(msgType string, h Handler) {
	r.handlers[msgType] = h
}

// OnFallback registers a handler for unrecognized message types.
func (r *Router) OnFallback(h Handler) {
	r.fallback = h
}

// Dispatch routes an envelope to the appropriate handler.
func (r *Router) Dispatch(ctx context.Context, env protocol.Envelope) error {
	h, ok := r.handlers[env.Type]
	if !ok {
		if r.fallback != nil {
			return r.fallback(ctx, env)
		}
		return fmt.Errorf("unhandled message type: %s", env.Type)
	}
	return h(ctx, env)
}
