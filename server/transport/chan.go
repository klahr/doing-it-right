package transport

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Sender is the transport-agnostic interface for sending messages to a client.
type Sender interface {
	WriteMessage(ctx context.Context, msgType string, payload any) error
	WriteEnvelope(ctx context.Context, env protocol.Envelope) error
	WriteError(ctx context.Context, code, message string) error
}

// ParsePayload unmarshals the envelope payload into the given type.
func ParsePayload[T any](env protocol.Envelope) (T, error) {
	var v T
	err := json.Unmarshal(env.Payload, &v)
	return v, err
}

// ErrChanClosed is returned by Recv when the channel has been closed.
var ErrChanClosed = errors.New("channel connection closed")

// ChanConn is an in-process Sender backed by a buffered channel.
// The TUI uses it instead of a WebSocket when the server is embedded.
type ChanConn struct {
	ch     chan protocol.Envelope
	mu     sync.Mutex
	closed bool
}

// NewChanConn creates a ChanConn with the given buffer size.
func NewChanConn(bufSize int) *ChanConn {
	return &ChanConn{
		ch: make(chan protocol.Envelope, bufSize),
	}
}

// WriteMessage marshals a payload into an envelope and sends it on the channel.
func (c *ChanConn) WriteMessage(ctx context.Context, msgType string, payload any) error {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		return err
	}
	return c.WriteEnvelope(ctx, env)
}

// WriteEnvelope sends a pre-built envelope on the channel.
func (c *ChanConn) WriteEnvelope(ctx context.Context, env protocol.Envelope) error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return ErrChanClosed
	}
	ch := c.ch
	c.mu.Unlock()

	select {
	case ch <- env:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// WriteError sends an error message on the channel.
func (c *ChanConn) WriteError(ctx context.Context, code, message string) error {
	return c.WriteMessage(ctx, protocol.TypeError, protocol.ErrorMsg{
		Code:    code,
		Message: message,
	})
}

// Recv blocks until an envelope arrives or the context is cancelled.
func (c *ChanConn) Recv(ctx context.Context) (protocol.Envelope, error) {
	select {
	case env, ok := <-c.ch:
		if !ok {
			return protocol.Envelope{}, ErrChanClosed
		}
		return env, nil
	case <-ctx.Done():
		return protocol.Envelope{}, ctx.Err()
	}
}

// Close closes the channel. Subsequent Recv calls return ErrChanClosed.
func (c *ChanConn) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.closed {
		c.closed = true
		close(c.ch)
	}
}
