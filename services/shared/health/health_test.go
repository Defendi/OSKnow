package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestHandler_Healthy(t *testing.T) {
	h := Handler("core", map[string]DependencyCheck{
		"postgres": func(ctx context.Context) error { return nil },
	}, 500*time.Millisecond)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava HTTP 200, obtido %d", rec.Code)
	}

	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("erro ao decodificar JSON: %v", err)
	}
	if resp.Service != "core" {
		t.Errorf("esperava service=core, obtido %s", resp.Service)
	}
	if resp.Status != StatusHealthy {
		t.Errorf("esperava status=%s, obtido %s", StatusHealthy, resp.Status)
	}
	if resp.Dependencies["postgres"] != "up" {
		t.Errorf("esperava postgres=up, obtido %s", resp.Dependencies["postgres"])
	}
}

func TestHandler_FailClosedOnDependencyError(t *testing.T) {
	h := Handler("auth", map[string]DependencyCheck{
		"postgres": func(ctx context.Context) error {
			return errors.New("connection refused")
		},
	}, 500*time.Millisecond)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava HTTP 503, obtido %d", rec.Code)
	}

	var resp Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("erro ao decodificar JSON: %v", err)
	}
	if resp.Status != StatusUnavailable {
		t.Errorf("esperava status=%s, obtido %s", StatusUnavailable, resp.Status)
	}
	if resp.Dependencies["postgres"] != "down" {
		t.Errorf("esperava postgres=down, obtido %s", resp.Dependencies["postgres"])
	}
}

func TestTCPCheckFromURL_InvalidURL(t *testing.T) {
	if _, err := TCPCheckFromURL("://invalid", "5432"); err == nil {
		t.Fatal("esperava erro para URL inválida")
	}
	if _, err := TCPCheckFromURL("postgres:///db", ""); err == nil {
		t.Fatal("esperava erro para host ausente")
	}
}
