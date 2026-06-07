package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"chatbot/service"
	"chatbot/session"
)

// ChatHandler handles chat API requests.
type ChatHandler struct {
	sessions  *session.Store
	aiSvc     *service.AIService
}

// NewChatHandler creates a new ChatHandler.
func NewChatHandler(s *session.Store, svc *service.AIService) *ChatHandler {
	return &ChatHandler{
		sessions: s,
		aiSvc:    svc,
	}
}

// chatRequest is the JSON body for a chat API request.
type chatRequest struct {
	Message   string `json:"message"`
	SessionID string `json:"session_id,omitempty"`
}

// sseEvent represents a Server-Sent Event.
type sseEvent struct {
	Type      string `json:"type"`
	Content   string `json:"content,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

// HandleChat handles POST /api/chat — the main streaming chat endpoint.
func (h *ChatHandler) HandleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	// Parse request body
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	// Validate message
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		http.Error(w, "Message is required", http.StatusBadRequest)
		return
	}
	if len(req.Message) > 4000 {
		http.Error(w, "Message too long (max 4000 characters)", http.StatusBadRequest)
		return
	}

	// Get or create session
	sessID := req.SessionID
	if sessID != "" {
		sessID = strings.TrimSpace(sessID)
	}
	if sessID == "" {
		sessID = r.Header.Get("X-Session-Id")
	}

	var sess *session.Session
	if sessID != "" {
		sess = h.sessions.GetSession(sessID)
	}
	if sess == nil {
		sess = h.sessions.NewSession()
		sessID = sess.ID
	}

	// Add user message to session
	h.sessions.AddMessage(sessID, "user", req.Message)

	// Build message list for API
	messages := make([]service.Message, len(sess.Messages))
	for i, m := range sess.Messages {
		messages[i] = service.Message{
			Role:    m.Role,
			Content: m.Content,
		}
	}

	// Set up SSE headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Session-Id", sessID)
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming not supported", http.StatusInternalServerError)
		return
	}

	// Stream AI response
	events, err := h.aiSvc.StreamChat(messages)
	if err != nil {
		log.Printf("Error starting AI stream: %v", err)
		writeSSE(w, flusher, sseEvent{Type: "error", Error: fmt.Sprintf("API error: %v", err)})
		return
	}

	var fullResponse strings.Builder

	for event := range events {
		switch event.Type {
		case "delta":
			fullResponse.WriteString(event.Content)
			writeSSE(w, flusher, sseEvent{Type: "delta", Content: event.Content})
		case "error":
			log.Printf("API streaming error: %s", event.Error)
			writeSSE(w, flusher, sseEvent{Type: "error", Error: event.Error})
			return
		case "done":
			// Save full assistant response to session
			if fullResponse.Len() > 0 {
				h.sessions.AddMessage(sessID, "assistant", fullResponse.String())
			}
			writeSSE(w, flusher, sseEvent{Type: "done", SessionID: sessID})
			return
		}
	}
}

// HandleHealth handles GET /api/health — health check endpoint.
func (h *ChatHandler) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

// CORSMiddleware wraps a handler with basic CORS support.
func CORSMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Session-Id")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// LoggingMiddleware logs each HTTP request with method, path, and duration.
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %v", r.Method, r.URL.Path, time.Since(start))
	})
}

// writeSSE writes a single SSE event to the response writer and flushes.
func writeSSE(w http.ResponseWriter, flusher http.Flusher, event sseEvent) {
	data, _ := json.Marshal(event)
	fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()
}
