package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/osknow/osknow/services/gateway/internal/domain"
)

func TestAuthClient_ValidateSession_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/me" {
			t.Fatalf("esperava /auth/me, obtido %s", r.URL.Path)
		}
		if r.Header.Get("X-Correlation-ID") != "corr-12345678" {
			t.Errorf("X-Correlation-ID não propagado: %q", r.Header.Get("X-Correlation-ID"))
		}
		cookie, err := r.Cookie("osknow_session")
		if err != nil || cookie.Value != "valid-token" {
			t.Fatalf("cookie de sessão não encaminhado: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.SessionInfo{
			User: domain.SessionUser{
				ID:    "user-1",
				Email: "ana@osknow.dev",
				Name:  "Ana",
			},
			Workspace: &domain.SessionWorkspace{
				ID:         "ws-1",
				Name:       "Personal",
				Slug:       "personal",
				IsPersonal: true,
			},
			ExpiresAt: time.Now().Add(time.Hour),
		})
	}))
	defer srv.Close()

	client := NewAuthClient(srv.URL, time.Second)
	info, err := client.ValidateSession(context.Background(), "valid-token", "corr-12345678")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if info.User.ID != "user-1" || info.Workspace == nil || info.Workspace.ID != "ws-1" {
		t.Fatalf("dados de sessão inesperados: %+v", info)
	}
}

func TestAuthClient_ValidateSession_Unauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	client := NewAuthClient(srv.URL, time.Second)
	_, err := client.ValidateSession(context.Background(), "invalid-token", "corr-12345678")
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("esperava ErrUnauthorized, obtido %v", err)
	}
}

func TestAuthClient_ValidateSession_EmptyToken(t *testing.T) {
	client := NewAuthClient("http://127.0.0.1:1", time.Second)
	_, err := client.ValidateSession(context.Background(), "   ", "corr-12345678")
	if !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("esperava ErrUnauthorized para token vazio, obtido %v", err)
	}
}

func TestAuthClient_ValidateSession_AuthUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	client := NewAuthClient(srv.URL, time.Second)
	_, err := client.ValidateSession(context.Background(), "valid-token", "corr-12345678")
	if !errors.Is(err, domain.ErrAuthUnavailable) {
		t.Fatalf("esperava ErrAuthUnavailable para 500, obtido %v", err)
	}

	srv.Close()
	_, err = client.ValidateSession(context.Background(), "valid-token", "corr-12345678")
	if !errors.Is(err, domain.ErrAuthUnavailable) {
		t.Fatalf("esperava ErrAuthUnavailable para conexão recusada, obtido %v", err)
	}
}
