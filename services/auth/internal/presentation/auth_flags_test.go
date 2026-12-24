package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/domain"
)

func TestAuthFlags_Return403WhenDisabled(t *testing.T) {
	stub := &stubAuthUseCases{
		providersFn: func() domain.AuthProvidersStatus {
			return domain.AuthProvidersStatus{
				Google:            false,
				LLDAP:             false,
				Local:             false,
				LocalRegistration: false,
			}
		},
		registerFn: func(_ context.Context, _ application.RegisterInput) (*domain.AuthResult, error) {
			return nil, domain.ErrLocalRegistrationDisabled
		},
		loginFn: func(_ context.Context, _ application.LoginInput) (*domain.AuthResult, error) {
			return nil, domain.ErrLocalAuthDisabled
		},
		loginLLDAPFn: func(_ context.Context, _ application.LLDAPLoginInput) (*domain.AuthResult, error) {
			return nil, domain.ErrLLDAPDisabled
		},
		startGoogleFn: func(_ string) (string, string, time.Time, error) {
			return "", "", time.Time{}, domain.ErrGoogleAuthDisabled
		},
	}

	router := NewRouter(nil, NewAuthHandler(stub, false, nil))

	t.Run("GET /auth/providers reflete flags", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/auth/providers", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("esperava 200, obtido %d", rec.Code)
		}
		var status domain.AuthProvidersStatus
		if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
			t.Fatalf("JSON inválido: %v", err)
		}
		if status.Local || status.LocalRegistration || status.Google || status.LLDAP {
			t.Fatalf("esperava todos false, obtido %+v", status)
		}
	})

	cases := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"POST /auth/register bloqueado", http.MethodPost, "/auth/register", `{"email":"a@b.com","name":"A","password":"Password123"}`},
		{"POST /auth/login bloqueado", http.MethodPost, "/auth/login", `{"email":"a@b.com","password":"Password123"}`},
		{"POST /auth/lldap/login bloqueado", http.MethodPost, "/auth/lldap/login", `{"username":"u","password":"p"}`},
		{"GET /auth/google/login bloqueado", http.MethodGet, "/auth/google/login", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var req *http.Request
			if tc.body != "" {
				req = httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			} else {
				req = httptest.NewRequest(tc.method, tc.path, nil)
			}
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s: esperava 403 Forbidden, obtido %d (%s)", tc.name, rec.Code, rec.Body.String())
			}
		})
	}
}
