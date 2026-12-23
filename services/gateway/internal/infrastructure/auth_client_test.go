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

func TestAuthClient_ValidateAPIKey_SuccessAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/api-keys/validate" || r.Method != http.MethodPost {
			t.Fatalf("requisição inesperada: %s %s", r.Method, r.URL.Path)
		}
		var req struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("JSON inválido: %v", err)
		}
		switch req.Token {
		case "osk_live_valid":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.APIKeyValidation{
				Valid:           true,
				KeyID:           "key-1",
				WorkspaceID:     "ws-1",
				CreatedByUserID: "usr-1",
				Scopes:          []string{"read", "write"},
				ReadOnly:        false,
			})
		case "osk_mcp_forbidden":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer srv.Close()

	client := NewAuthClient(srv.URL, time.Second)

	val, err := client.ValidateAPIKey(context.Background(), "osk_live_valid", "corr-12345678")
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if !val.Valid || val.WorkspaceID != "ws-1" || val.CreatedByUserID != "usr-1" {
		t.Fatalf("validação inesperada: %+v", val)
	}

	if _, err := client.ValidateAPIKey(context.Background(), "osk_mcp_forbidden", "corr-12345678"); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para token MCP, obtido %v", err)
	}

	if _, err := client.ValidateAPIKey(context.Background(), "osk_live_revoked", "corr-12345678"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("esperava ErrUnauthorized para key inválida, obtido %v", err)
	}
}
