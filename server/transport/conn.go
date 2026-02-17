package transport

import (
	"context"
	"encoding/json"
	"sync"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Sender is the transport-agnostic interface for sending messages to a client.
// Both *Conn (WebSocket) and *ChanConn (in-process channel) satisfy it.
type Sender interface {
	WriteMessage(ctx context.Context, msgType string, payload any) error
	WriteEnvelope(ctx context.Context, env protocol.Envelope) error
	WriteError(ctx context.Context, code, message string) error
}

// Conn wraps a WebSocket connection with JSON read/write helpers.
type Conn struct {
	ws     *websocket.Conn
	mu     sync.Mutex // protects writes
	closed bool
}

// NewConn wraps an accepted WebSocket connection.
func NewConn(ws *websocket.Conn) *Conn {
	return &Conn{ws: ws}
}

// ReadEnvelope reads a single JSON envelope from the connection.
func (c *Conn) ReadEnvelope(ctx context.Context) (protocol.Envelope, error) {
	var env protocol.Envelope
	err := wsjson.Read(ctx, c.ws, &env)
	return env, err
}

// WriteMessage marshals a payload into an envelope and sends it.
func (c *Conn) WriteMessage(ctx context.Context, msgType string, payload any) error {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return context.Canceled
	}
	return wsjson.Write(ctx, c.ws, env)
}

// WriteEnvelope sends a pre-built envelope.
func (c *Conn) WriteEnvelope(ctx context.Context, env protocol.Envelope) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return context.Canceled
	}
	return wsjson.Write(ctx, c.ws, env)
}

// WriteError sends an error message.
func (c *Conn) WriteError(ctx context.Context, code, message string) error {
	return c.WriteMessage(ctx, protocol.TypeError, protocol.ErrorMsg{
		Code:    code,
		Message: message,
	})
}

// Close closes the underlying WebSocket connection.
func (c *Conn) Close(status websocket.StatusCode, reason string) error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return c.ws.Close(status, reason)
}

// ParsePayload unmarshals the envelope payload into the given type.
func ParsePayload[T any](env protocol.Envelope) (T, error) {
	var v T
	err := json.Unmarshal(env.Payload, &v)
	return v, err
}
