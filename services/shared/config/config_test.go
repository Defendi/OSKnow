package config

import (
	"strings"
	"testing"
)

func TestLoadServiceConfig_FailClosedOnMissingEnv(t *testing.T) {
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("SESSION_SECRET", "")

	_, err := LoadServiceConfig("gateway", []string{"DATABASE_URL", "SESSION_SECRET"})
	if err == nil {
		t.Fatal("esperava erro ao iniciar sem variáveis obrigatórias, mas retornou nil")
	}

	msg := err.Error()
	for _, key := range []string{"PORT", "DATABASE_URL", "SESSION_SECRET"} {
		if !strings.Contains(msg, key) {
			t.Errorf("mensagem de erro deveria mencionar %s, obtido: %s", key, msg)
		}
	}
}

func TestLoadServiceConfig_FailClosedOnInvalidPort(t *testing.T) {
	t.Setenv("PORT", "99999")
	t.Setenv("DATABASE_URL", "postgres://user:pass@postgres:5432/osknow?sslmode=disable")

	_, err := LoadServiceConfig("core", []string{"DATABASE_URL"})
	if err == nil {
		t.Fatal("esperava erro para PORT fora do intervalo, mas retornou nil")
	}
}

func TestLoadServiceConfig_Success(t *testing.T) {
	t.Setenv("PORT", "8082")
	t.Setenv("DATABASE_URL", "postgres://user:pass@postgres:5432/osknow?sslmode=disable")
	t.Setenv("APP_ENV", "test")
	t.Setenv("LOG_LEVEL", "debug")

	cfg, err := LoadServiceConfig("core", []string{"DATABASE_URL"})
	if err != nil {
		t.Fatalf("não esperava erro, obtido: %v", err)
	}

	if cfg.Port != 8082 {
		t.Errorf("esperava Port 8082, obtido %d", cfg.Port)
	}
	if cfg.AppEnv != "test" {
		t.Errorf("esperava AppEnv test, obtido %s", cfg.AppEnv)
	}
	if cfg.LogLevel != "DEBUG" {
		t.Errorf("esperava LogLevel DEBUG, obtido %s", cfg.LogLevel)
	}
	if cfg.Require("DATABASE_URL") == "" {
		t.Error("esperava DATABASE_URL preenchida em cfg.Values")
	}
}
