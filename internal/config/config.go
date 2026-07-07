package config

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	APIKey      string
	BaseURL     string
	Model       string
	MaxRetries  int
	TimeoutSec  int
	DatabaseURL string
}

// loadEnvFile reads a .env file from the current directory and sets env vars.
// Lines must be KEY=VALUE format. Blank lines and # comments are skipped.
func loadEnvFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		// 不覆盖已设置的环境变量
		if os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
	return scanner.Err()
}

func Load() (*Config, error) {
	// 尝试加载 .env 文件（忽略文件不存在的错误）
	_ = loadEnvFile(".env")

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
