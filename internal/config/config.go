package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	APIKey      string
	BaseURL     string
	Model       string
	MaxRetries  int
	TimeoutSec  int
	DatabaseURL string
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

	cfg.DatabaseURL = os.Getenv("DATABASE_URL")
	if cfg.DatabaseURL == "" {
		cfg.DatabaseURL = "root:root@tcp(127.0.0.1:3306)/recruit_agent?charset=utf8mb4&parseTime=True&loc=Local"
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
