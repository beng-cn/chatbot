package session

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// Message 表示一条聊天消息。
type Message struct {
	Role    string `json:"role"`    // "user" 或 "assistant"
	Content string `json:"content"`
}

// Session 保存一个会话的完整对话历史。
type Session struct {
	ID        string    `json:"id"`
	Messages  []Message `json:"messages"`
	CreatedAt time.Time `json:"created_at"`
}

// Store 提供线程安全的内存会话管理。
type Store struct {
	mu       sync.RWMutex
	sessions map[string]*Session
}

// NewStore 创建一个新的内存会话存储。
func NewStore() *Store {
	return &Store{
		sessions: make(map[string]*Session),
	}
}

// NewSession 创建一个新会话并返回。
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

// GetSession 根据 ID 获取会话。如果未找到则返回 nil。
func (s *Store) GetSession(id string) *Session {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.sessions[id]
}

// AddMessage 向会话历史中追加一条消息。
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
