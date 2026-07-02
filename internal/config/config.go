package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	APIKey     string
	BaseURL    string
	Model      string
	MaxRetries int
	TimeoutSec int
}

func Load() (*Config, error) {
	cfg := &Config{
		BaseURL:    getEnv("LLM_BASE_URL", "https://api.deepseek.com"),
		Model:      getEnv("LLM_MODEL", "deepseek-chat"),
		MaxRetries: getEnvInt("LLM_MAX_RETRIES", 3),
		TimeoutSec: getEnvInt("LLM_TIMEOUT_SEC", 120),
	}

	cfg.APIKey = os.Getenv("LLM_API_KEY")
	if cfg.APIKey == "" {
		return nil, fmt.Errorf("LLM_API_KEY environment variable is required")
	}

	return cfg, nil
}

func getEnv(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func getEnvInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultVal
}
