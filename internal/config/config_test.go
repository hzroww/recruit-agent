package config

import (
	"os"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	// 设置 API Key 以确保 Load() 成功，清除其他环境变量以测试默认值
	os.Setenv("LLM_API_KEY", "sk-dummy")
	os.Unsetenv("LLM_BASE_URL")
	os.Unsetenv("LLM_MODEL")
	defer os.Unsetenv("LLM_API_KEY")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Model != "deepseek-chat" {
		t.Errorf("expected default model deepseek-chat, got %s", cfg.Model)
	}
	if cfg.MaxRetries != 3 {
		t.Errorf("expected default max_retries 3, got %d", cfg.MaxRetries)
	}
}

func TestLoadFromEnv(t *testing.T) {
	os.Setenv("LLM_API_KEY", "sk-test")
	os.Setenv("LLM_MODEL", "gpt-4")
	defer os.Unsetenv("LLM_API_KEY")
	defer os.Unsetenv("LLM_MODEL")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.APIKey != "sk-test" {
		t.Errorf("expected API key sk-test, got %s", cfg.APIKey)
	}
	if cfg.Model != "gpt-4" {
		t.Errorf("expected model gpt-4, got %s", cfg.Model)
	}
}

func TestLoadMissingAPIKey(t *testing.T) {
	os.Unsetenv("LLM_API_KEY")
	_, err := Load()
	if err == nil {
		t.Fatal("expected error for missing API key, got nil")
	}
}
