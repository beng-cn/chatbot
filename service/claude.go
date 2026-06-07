package service

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Message represents a chat message for the AI API.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// DeltaEvent represents a single text delta from the streaming response.
type DeltaEvent struct {
	Type    string `json:"type"`    // "delta", "done", "error"
	Content string `json:"content"` // text chunk (for delta events)
	Error   string `json:"error,omitempty"`
}

// AIService handles communication with AI APIs (Anthropic & OpenAI-compatible).
type AIService struct {
	apiKey   string
	baseURL  string
	provider string // "anthropic" or "openai-compatible"
	model    string
	system   string
	client   *http.Client
}

// NewAIService creates a new AI API client.
func NewAIService(apiKey, baseURL, provider, model, systemPrompt string) *AIService {
	return &AIService{
		apiKey:   apiKey,
		baseURL:  baseURL,
		provider: provider,
		model:    model,
		system:   systemPrompt,
		client:   &http.Client{},
	}
}

// StreamChat sends messages to the AI API and streams text deltas back through a channel.
func (s *AIService) StreamChat(messages []Message) (<-chan DeltaEvent, error) {
	switch s.provider {
	case "anthropic":
		return s.streamAnthropic(messages)
	case "openai-compatible":
		return s.streamOpenAICompatible(messages)
	default:
		return nil, fmt.Errorf("unknown API provider: %s", s.provider)
	}
}

// ===== Anthropic (native Messages API) =====

type anthropicRequest struct {
	Model     string    `json:"model"`
	MaxTokens int       `json:"max_tokens"`
	Stream    bool      `json:"stream"`
	System    string    `json:"system,omitempty"`
	Messages  []Message `json:"messages"`
}

func (s *AIService) streamAnthropic(messages []Message) (<-chan DeltaEvent, error) {
	reqBody := anthropicRequest{
		Model:     s.model,
		MaxTokens: 4096,
		Stream:    true,
		System:    s.system,
		Messages:  messages,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	req, err := http.NewRequest("POST", s.baseURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", s.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
	}

	events := make(chan DeltaEvent, 100)

	go func() {
		defer resp.Body.Close()
		defer close(events)

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				events <- DeltaEvent{Type: "done"}
				return
			}

			var event map[string]interface{}
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				continue
			}

			if eventType, ok := event["type"].(string); ok {
				switch eventType {
				case "error":
					errMsg := ""
					if errObj, ok := event["error"].(map[string]interface{}); ok {
						if msg, ok := errObj["message"].(string); ok {
							errMsg = msg
						}
					}
					events <- DeltaEvent{Type: "error", Error: errMsg}
					return
				case "content_block_delta":
					if delta, ok := event["delta"].(map[string]interface{}); ok {
						if text, ok := delta["text"].(string); ok {
							events <- DeltaEvent{Type: "delta", Content: text}
						}
					}
				case "message_stop":
					events <- DeltaEvent{Type: "done"}
					return
				}
			}
		}
		events <- DeltaEvent{Type: "done"}
	}()

	return events, nil
}

// ===== OpenAI-compatible API (DeepSeek, etc.) =====

type openAIRequest struct {
	Model     string    `json:"model"`
	Messages  []openAIMessage `json:"messages"`
	Stream    bool      `json:"stream"`
	MaxTokens int       `json:"max_tokens,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (s *AIService) streamOpenAICompatible(messages []Message) (<-chan DeltaEvent, error) {
	// Build messages with system prompt
	apiMessages := []openAIMessage{
		{Role: "system", Content: s.system},
	}
	for _, m := range messages {
		apiMessages = append(apiMessages, openAIMessage{
			Role:    m.Role,
			Content: m.Content,
		})
	}

	reqBody := openAIRequest{
		Model:     s.model,
		Messages:  apiMessages,
		Stream:    true,
		MaxTokens: 4096,
	}

	bodyBytes, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal request: %w", err)
	}

	// Build URL: baseURL + /v1/chat/completions (or just baseURL/chat/completions for some)
	endpoint := strings.TrimRight(s.baseURL, "/") + "/v1/chat/completions"

	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to send request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("API returned status %d: %s", resp.StatusCode, string(body))
	}

	events := make(chan DeltaEvent, 100)

	go func() {
		defer resp.Body.Close()
		defer close(events)

		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			data := strings.TrimPrefix(line, "data: ")
			if data == "[DONE]" {
				events <- DeltaEvent{Type: "done"}
				return
			}

			var event map[string]interface{}
			if err := json.Unmarshal([]byte(data), &event); err != nil {
				continue
			}

			// OpenAI-compatible streaming format:
			// {"choices":[{"delta":{"content":"Hello"},"index":0}]}
			if choices, ok := event["choices"].([]interface{}); ok && len(choices) > 0 {
				choice := choices[0].(map[string]interface{})

				// Check finish_reason
				if finishReason, ok := choice["finish_reason"].(string); ok && finishReason != "" {
					// Stream is done — but there might be a final content delta before this
					if delta, ok := choice["delta"].(map[string]interface{}); ok {
						if content, ok := delta["content"].(string); ok && content != "" {
							events <- DeltaEvent{Type: "delta", Content: content}
						}
					}
					events <- DeltaEvent{Type: "done"}
					return
				}

				// Extract content delta
				if delta, ok := choice["delta"].(map[string]interface{}); ok {
					if content, ok := delta["content"].(string); ok && content != "" {
						events <- DeltaEvent{Type: "delta", Content: content}
					}
				}
			}
		}
		events <- DeltaEvent{Type: "done"}
	}()

	return events, nil
}
