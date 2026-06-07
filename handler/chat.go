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

// ChatHandler 处理聊天 API 请求。
type ChatHandler struct {
	sessions *session.Store
	aiSvc    *service.AIService
}

// NewChatHandler 创建一个新的 ChatHandler。
func NewChatHandler(s *session.Store, svc *service.AIService) *ChatHandler {
	return &ChatHandler{
		sessions: s,
		aiSvc:    svc,
	}
}

// chatRequest 是聊天 API 请求的 JSON 体。
type chatRequest struct {
	Message   string `json:"message"`
	SessionID string `json:"session_id,omitempty"`
}

// sseEvent 表示一个服务器推送事件（Server-Sent Event）。
type sseEvent struct {
	Type      string `json:"type"`
	Content   string `json:"content,omitempty"`
	SessionID string `json:"session_id,omitempty"`
	Error     string `json:"error,omitempty"`
}

// HandleChat 处理 POST /api/chat —— 主要的流式聊天端点。
func (h *ChatHandler) HandleChat(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "仅支持 POST 方法", http.StatusMethodNotAllowed)
		return
	}

	// 解析请求体
	var req chatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "请求体格式无效", http.StatusBadRequest)
		return
	}

	// 校验消息
	req.Message = strings.TrimSpace(req.Message)
	if req.Message == "" {
		http.Error(w, "消息不能为空", http.StatusBadRequest)
		return
	}
	if len(req.Message) > 4000 {
		http.Error(w, "消息过长（最多 4000 个字符）", http.StatusBadRequest)
		return
	}

	// 获取或创建会话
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

	// 将用户消息保存到会话
	h.sessions.AddMessage(sessID, "user", req.Message)

	// 构建发送给 API 的消息列表
	messages := make([]service.Message, len(sess.Messages))
	for i, m := range sess.Messages {
		messages[i] = service.Message{
			Role:    m.Role,
			Content: m.Content,
		}
	}

	// 设置 SSE 响应头
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Session-Id", sessID)
	w.Header().Set("Access-Control-Allow-Origin", "*")

	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "当前连接不支持流式传输", http.StatusInternalServerError)
		return
	}

	// 流式获取 AI 回复
	events, err := h.aiSvc.StreamChat(messages)
	if err != nil {
		log.Printf("启动 AI 流式响应失败: %v", err)
		writeSSE(w, flusher, sseEvent{Type: "error", Error: fmt.Sprintf("API 错误: %v", err)})
		return
	}

	var fullResponse strings.Builder

	for event := range events {
		switch event.Type {
		case "delta":
			fullResponse.WriteString(event.Content)
			writeSSE(w, flusher, sseEvent{Type: "delta", Content: event.Content})
		case "error":
			log.Printf("API 流式传输错误: %s", event.Error)
			writeSSE(w, flusher, sseEvent{Type: "error", Error: event.Error})
			return
		case "done":
			// 将完整的助手回复保存到会话
			if fullResponse.Len() > 0 {
				h.sessions.AddMessage(sessID, "assistant", fullResponse.String())
			}
			writeSSE(w, flusher, sseEvent{Type: "done", SessionID: sessID})
			return
		}
	}
}

// HandleHealth 处理 GET /api/health —— 健康检查端点。
func (h *ChatHandler) HandleHealth(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"status": "ok",
		"time":   time.Now().UTC().Format(time.RFC3339),
	})
}

// CORSMiddleware 为 handler 添加基本的 CORS 支持。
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

// LoggingMiddleware 记录每个 HTTP 请求的方法、路径和耗时。
func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		log.Printf("%s %s %v", r.Method, r.URL.Path, time.Since(start))
	})
}

// writeSSE 将单个 SSE 事件写入响应并刷新缓冲区。
func writeSSE(w http.ResponseWriter, flusher http.Flusher, event sseEvent) {
	data, _ := json.Marshal(event)
	fmt.Fprintf(w, "data: %s\n\n", data)
	flusher.Flush()
}
