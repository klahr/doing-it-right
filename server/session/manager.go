package session

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
)

const (
	sessionCodeLen     = 6
	reconnectTokenLen  = 32 // bytes
	reconnectGraceSec  = 300
)

// Manager creates and looks up sessions.
type Manager struct {
	mu       sync.RWMutex
	sessions map[string]*Session // code → session
	log      *slog.Logger
}

// NewManager creates a new session manager.
func NewManager(log *slog.Logger) *Manager {
	return &Manager{
		sessions: make(map[string]*Session),
		log:      log,
	}
}

// Create creates a new session with a unique code.
func (m *Manager) Create() (*Session, error) {
	code, err := generateSessionCode()
	if err != nil {
		return nil, fmt.Errorf("generate session code: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Ensure uniqueness (extremely unlikely collision with 6 alphanum chars)
	for m.sessions[code] != nil {
		code, err = generateSessionCode()
		if err != nil {
			return nil, fmt.Errorf("generate session code: %w", err)
		}
	}

	sess := NewSession(code, m.log)
	m.sessions[code] = sess
	m.log.Debug("session created", "code", code)
	return sess, nil
}

// Get returns a session by code, or nil if not found.
func (m *Manager) Get(code string) *Session {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.sessions[strings.ToUpper(code)]
}

// GenerateReconnectToken creates a cryptographically random reconnect token.
func GenerateReconnectToken() (string, error) {
	b := make([]byte, reconnectTokenLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// IsReconnectExpired checks if a disconnected player's grace period has elapsed.
func IsReconnectExpired(disconnectedAt *time.Time) bool {
	if disconnectedAt == nil {
		return false
	}
	return time.Since(*disconnectedAt) > time.Duration(reconnectGraceSec)*time.Second
}

func generateSessionCode() (string, error) {
	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // no I/O/0/1 for clarity
	b := make([]byte, sessionCodeLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = alphabet[int(b[i])%len(alphabet)]
	}
	return string(b), nil
}
