package transport

import (
	"net/http"

	"github.com/coder/websocket"
)

// AcceptOptions configures WebSocket upgrade behavior.
var AcceptOptions = &websocket.AcceptOptions{
	// Allow all origins for development. Tighten in production.
	InsecureSkipVerify: true,
}

// Accept upgrades an HTTP request to a WebSocket connection.
func Accept(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	ws, err := websocket.Accept(w, r, AcceptOptions)
	if err != nil {
		return nil, err
	}
	return NewConn(ws), nil
}
