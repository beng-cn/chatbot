package session

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// Message represents a single chat message.
type Message struct {
	Role    string `json:"role"`    // "user" or "assistant"
	Content string `json:"content"`
}

// Session holds the full conversation history for a chat session.
type Session struct {
	ID        string    `json:"id"`
	Messages  []Message `json:"messages"`
	CreatedAt time.Time `json:"created_at"`
}

// Store provides thread-safe, in-memory session management.
type Store struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

// NewStore creates a new in-memory session store.
func NewStore() *Store {
	return &Store{
		sessions: make(map[string]*Session),
	}
}

// NewSession creates a new session and returns it.
func (s *Store) NewSession() *Session {
	s.mu.Lock()
	defer s.mu.Unlock()

	sess := &Session{
		ID:        uuid.New().String(),
		Messages:  make([]Message, 0),
		CreatedAt: time.Now(),
	}
	s.sessions[sess.ID] = sess
	return sess
}

// GetSession retrieves a session by ID. Returns nil if not found.
func (s *Store) GetSession(id string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[id]
}

// AddMessage appends a message to the session's history.
func (s *Store) AddMessage(sessionID, role, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if sess, ok := s.sessions[sessionID]; ok {
		sess.Messages = append(sess.Messages, Message{
			Role:    role,
			Content: content,
		})
	}
}
