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

func TestWriteGuard_AllowsWritesWhenHealthy(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusCreated)
	})

	guard := WriteGuard(func(ctx context.Context) error { return nil })(next)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		called = false
		req := httptest.NewRequest(method, "/api/v1/items", nil)
		rec := httptest.NewRecorder()
		guard.ServeHTTP(rec, req)

		if !called {
			t.Fatalf("%s: esperava chamada ao handler quando saudável", method)
		}
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s: esperava HTTP 201, obtido %d", method, rec.Code)
		}
	}
}

func TestWriteGuard_BlocksWritesOnFailureAndAllowsReads(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	guard := WriteGuard(func(ctx context.Context) error {
		return errors.New("postgres://secret:pass@db:5432/osknow connection refused")
	})(next)

	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
		called = false
		req := httptest.NewRequest(method, "/api/v1/items", nil)
		rec := httptest.NewRecorder()
		guard.ServeHTTP(rec, req)

		if called {
			t.Fatalf("%s: handler não deveria ser chamado com banco indisponível", method)
		}
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s: esperava HTTP 503, obtido %d", method, rec.Code)
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("%s: JSON inválido: %v", method, err)
		}
		if body["error"] != "serviço temporariamente indisponível" {
			t.Fatalf("%s: mensagem inesperada: %q", method, body["error"])
		}
	}

	// Leitura GET deve passar sem ser bloqueada pelo WriteGuard.
	called = false
	getReq := httptest.NewRequest(http.MethodGet, "/api/v1/items", nil)
	getRec := httptest.NewRecorder()
	guard.ServeHTTP(getRec, getReq)
	if !called || getRec.Code != http.StatusOK {
		t.Fatalf("GET: esperava passagem pelo WriteGuard com 200 OK, called=%v code=%d", called, getRec.Code)
	}
}
