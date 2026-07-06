package db

import (
	"testing"

	"muilAgent/internal/config"
)

func TestNewMySQL_InvalidDSN(t *testing.T) {
	cfg := &config.Config{
		DatabaseURL: "invalid:invalid@tcp(999.999.999.999:3306)/nonexistent?charset=utf8mb4&parseTime=True",
	}
	_, err := NewMySQL(cfg)
	if err == nil {
		t.Fatal("expected error for invalid DSN")
	}
}
