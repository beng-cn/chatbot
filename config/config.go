package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Config 包含聊天机器人服务器的所有配置项。
type Config struct {
	Port         string
	APIKey       string
	APIBaseURL   string
	APIProvider  string // "anthropic" 或 "openai-compatible"
	Model        string
	SystemPrompt string
	MaxTokens    int
}

// Load 先从 .env 文件读取配置，再从环境变量读取。环境变量优先级高于 .env 文件。
func Load() (*Config, error) {
	// 尝试加载 .env 文件（文件不存在则静默跳过）
	loadEnvFile(".env")

	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("API_KEY 未设置 — 请在 .env 文件或环境变量中配置")
	}

	provider := getEnv("API_PROVIDER", "openai-compatible")
	baseURL := getEnv("API_BASE_URL", "")
	model := getEnv("API_MODEL", "deepseek-chat")

	// 根据 provider 设置默认值
	if baseURL == "" {
		switch provider {
		case "anthropic":
			baseURL = "https://api.anthropic.com/v1/messages"
		case "openai-compatible":
			baseURL = "https://api.deepseek.com"
		}
	}
	if model == "" {
		switch provider {
		case "anthropic":
			model = "claude-sonnet-4-6"
		case "openai-compatible":
			model = "deepseek-chat"
		}
	}

	cfg := &Config{
		Port:         getEnv("PORT", "8080"),
		APIKey:       apiKey,
		APIBaseURL:   baseURL,
		APIProvider:  provider,
		Model:        model,
		SystemPrompt: getEnv("SYSTEM_PROMPT", "你是一个乐于助人、友好的 AI 助手。请清晰简洁地回答问题。"),
		MaxTokens:    4096,
	}

	return cfg, nil
}

// loadEnvFile 读取 .env 文件，将每一行的 KEY=VALUE 设置为环境变量。
// 空行和 # 开头的注释行会被忽略。已存在的环境变量不会被覆盖。
func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return // .env 文件是可选的
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// 解析 KEY=VALUE
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		// 移除首尾引号（如果有）
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		// 仅在环境变量不存在时设置
		if os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}

// getEnv 返回环境变量的值，如果未设置则返回默认值。
func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
