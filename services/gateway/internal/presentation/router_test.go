package presentation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
)

func TestGatewayHealth_OK(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return nil },
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obtido %d", rec.Code)
	}

	var resp health.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if resp.Service != "gateway" || resp.Status != health.StatusHealthy {
		t.Errorf("resposta inesperada: %+v", resp)
	}
}

func TestGatewayHealth_FailClosed(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return errors.New("db down") },
	})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, obtido %d", rec.Code)
	}
}

func TestGatewayConfig_FailClosed(t *testing.T) {
	t.Setenv("PORT", "8080")
	t.Setenv("DATABASE_URL", "")
	t.Setenv("AUTH_SERVICE_URL", "http://auth:8081")
	t.Setenv("CORE_SERVICE_URL", "http://core:8082")
	t.Setenv("SESSION_SECRET", "secret")

	_, err := config.LoadServiceConfig("gateway", []string{"DATABASE_URL", "AUTH_SERVICE_URL", "CORE_SERVICE_URL", "SESSION_SECRET"})
	if err == nil {
		t.Fatal("esperava falha fail-closed quando DATABASE_URL está ausente")
	}
}
