package net

import (
	"context"
	"sync"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"

	"git.sr.ht/~klahr/doing-it-right/protocol"
)

// Client manages a WebSocket connection to the game server.
type Client struct {
	mu   sync.Mutex
	ws   *websocket.Conn
	addr string
}

// New creates a new client (not yet connected).
func New(addr string) *Client {
	return &Client{addr: addr}
}

// Dial connects to the server's WebSocket endpoint.
func (c *Client) Dial(ctx context.Context) error {
	ws, _, err := websocket.Dial(ctx, c.addr, nil)
	if err != nil {
		return err
	}
	ws.SetReadLimit(1 << 20) // 1 MiB — debrief with depth profiles can be large
	c.mu.Lock()
	c.ws = ws
	c.mu.Unlock()
	return nil
}

// Send sends a typed message to the server.
func (c *Client) Send(ctx context.Context, msgType string, payload any) error {
	env, err := protocol.MakeEnvelope(msgType, payload)
	if err != nil {
		return err
	}
	c.mu.Lock()
	ws := c.ws
	c.mu.Unlock()
	if ws == nil {
		return context.Canceled
	}
	return wsjson.Write(ctx, ws, env)
}

// Recv reads a single envelope from the server. Blocks until a message arrives.
func (c *Client) Recv(ctx context.Context) (protocol.Envelope, error) {
	c.mu.Lock()
	ws := c.ws
	c.mu.Unlock()
	var env protocol.Envelope
	if ws == nil {
		return env, context.Canceled
	}
	err := wsjson.Read(ctx, ws, &env)
	return env, err
}

// Close closes the connection.
func (c *Client) Close() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ws != nil {
		c.ws.Close(websocket.StatusNormalClosure, "bye")
		c.ws = nil
	}
}
