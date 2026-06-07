package config

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// Config holds all configuration for the chatbot server.
type Config struct {
	Port         string
	APIKey       string
	APIBaseURL   string
	APIProvider  string // "anthropic" or "openai-compatible"
	Model        string
	SystemPrompt string
	MaxTokens    int
}

// Load reads configuration from .env file first, then environment variables.
// Environment variables take precedence over .env values.
func Load() (*Config, error) {
	// Try to load .env file (silently skip if not found)
	loadEnvFile(".env")

	apiKey := os.Getenv("API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("API_KEY is required — set it in .env file or as environment variable")
	}

	provider := getEnv("API_PROVIDER", "openai-compatible")
	baseURL := getEnv("API_BASE_URL", "")
	model := getEnv("API_MODEL", "deepseek-chat")

	// Set defaults based on provider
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
		SystemPrompt: getEnv("SYSTEM_PROMPT", "You are a helpful, friendly AI assistant. Answer questions clearly and concisely."),
		MaxTokens:    4096,
	}

	return cfg, nil
}

// loadEnvFile reads a .env file and sets environment variables for each line.
// Lines must be in KEY=VALUE format. Blank lines and # comments are ignored.
// Existing environment variables are not overwritten.
func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return // .env file is optional
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		// Parse KEY=VALUE
		idx := strings.Index(line, "=")
		if idx < 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		value := strings.TrimSpace(line[idx+1:])
		// Remove surrounding quotes if present
		if len(value) >= 2 {
			if (value[0] == '"' && value[len(value)-1] == '"') ||
				(value[0] == '\'' && value[len(value)-1] == '\'') {
				value = value[1 : len(value)-1]
			}
		}
		// Only set if not already in environment
		if os.Getenv(key) == "" {
			os.Setenv(key, value)
		}
	}
}

// getEnv returns the value of an environment variable, or a default if not set.
func getEnv(key, defaultVal string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return defaultVal
}
