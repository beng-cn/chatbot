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

// Message 表示发送给 AI API 的一条聊天消息。
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// DeltaEvent 表示流式响应中的单个文本增量。
type DeltaEvent struct {
	Type    string `json:"type"`    // "delta"、"done"、"error"
	Content string `json:"content"` // 文本块（delta 事件时使用）
	Error   string `json:"error,omitempty"`
}

// AIService 负责与 AI API 的通信（支持 Anthropic 及 OpenAI 兼容接口）。
type AIService struct {
	apiKey   string
	baseURL  string
	provider string // "anthropic" 或 "openai-compatible"
	model    string
	system   string
	client   *http.Client
}

// NewAIService 创建一个新的 AI API 客户端。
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

// StreamChat 将消息发送给 AI API，并通过 channel 流式返回文本增量。
func (s *AIService) StreamChat(messages []Message) (<-chan DeltaEvent, error) {
	switch s.provider {
	case "anthropic":
		return s.streamAnthropic(messages)
	case "openai-compatible":
		return s.streamOpenAICompatible(messages)
	default:
		return nil, fmt.Errorf("未知的 API provider: %s", s.provider)
	}
}

// ===== Anthropic（原生 Messages API）=====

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
		return nil, fmt.Errorf("请求序列化失败: %w", err)
	}

	req, err := http.NewRequest("POST", s.baseURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", s.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")
	req.Header.Set("Accept", "text/event-stream")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("发送请求失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("API 返回状态码 %d: %s", resp.StatusCode, string(body))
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

// ===== OpenAI 兼容 API（DeepSeek 等）=====

type openAIRequest struct {
	Model     string          `json:"model"`
	Messages  []openAIMessage `json:"messages"`
	Stream    bool            `json:"stream"`
	MaxTokens int             `json:"max_tokens,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

func (s *AIService) streamOpenAICompatible(messages []Message) (<-chan DeltaEvent, error) {
	// 构建包含系统提示词的消息列表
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
		return nil, fmt.Errorf("请求序列化失败: %w", err)
	}

	// 拼接 URL：baseURL + /v1/chat/completions
	endpoint := strings.TrimRight(s.baseURL, "/") + "/v1/chat/completions"

	req, err := http.NewRequest("POST", endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.apiKey)
	req.Header.Set("Accept", "text/event-stream")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("发送请求失败: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("API 返回状态码 %d: %s", resp.StatusCode, string(body))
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

			// OpenAI 兼容流式格式：
			// {"choices":[{"delta":{"content":"你好"},"index":0}]}
			if choices, ok := event["choices"].([]interface{}); ok && len(choices) > 0 {
				choice := choices[0].(map[string]interface{})

				// 检查 finish_reason
				if finishReason, ok := choice["finish_reason"].(string); ok && finishReason != "" {
					// 流结束，但在此之前可能还有最后一个内容增量
					if delta, ok := choice["delta"].(map[string]interface{}); ok {
						if content, ok := delta["content"].(string); ok && content != "" {
							events <- DeltaEvent{Type: "delta", Content: content}
						}
					}
					events <- DeltaEvent{Type: "done"}
					return
				}

				// 提取内容增量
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
