package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/domain"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
)

type stubAuthUseCases struct {
	registerFn   func(ctx context.Context, input application.RegisterInput) (*domain.AuthResult, error)
	loginFn      func(ctx context.Context, input application.LoginInput) (*domain.AuthResult, error)
	logoutFn     func(ctx context.Context, rawToken string) error
	getSessionFn func(ctx context.Context, rawToken string) (*domain.SessionInfo, error)
}

func (s *stubAuthUseCases) Register(ctx context.Context, input application.RegisterInput) (*domain.AuthResult, error) {
	return s.registerFn(ctx, input)
}

func (s *stubAuthUseCases) Login(ctx context.Context, input application.LoginInput) (*domain.AuthResult, error) {
	return s.loginFn(ctx, input)
}

func (s *stubAuthUseCases) Logout(ctx context.Context, rawToken string) error {
	return s.logoutFn(ctx, rawToken)
}

func (s *stubAuthUseCases) GetSession(ctx context.Context, rawToken string) (*domain.SessionInfo, error) {
	return s.getSessionFn(ctx, rawToken)
}

func TestAuthHealth_OK(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return nil },
	}, nil)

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
	if resp.Service != "auth" || resp.Status != health.StatusHealthy {
		t.Errorf("resposta inesperada: %+v", resp)
	}
}

func TestAuthHealth_FailClosed(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return errors.New("db down") },
	}, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, obtido %d", rec.Code)
	}
}

func TestAuthConfig_FailClosed(t *testing.T) {
	t.Setenv("PORT", "8081")
	t.Setenv("DATABASE_URL", "postgres://user:pass@postgres:5432/osknow?sslmode=disable")
	t.Setenv("GOOGLE_CLIENT_ID", "")
	t.Setenv("GOOGLE_CLIENT_SECRET", "secret")
	t.Setenv("GOOGLE_REDIRECT_URI", "http://localhost:8080/auth/google/callback")
	t.Setenv("SESSION_SECRET", "secret")

	_, err := config.LoadServiceConfig("auth", []string{
		"DATABASE_URL",
		"GOOGLE_CLIENT_ID",
		"GOOGLE_CLIENT_SECRET",
		"GOOGLE_REDIRECT_URI",
		"SESSION_SECRET",
	})
	if err == nil {
		t.Fatal("esperava falha fail-closed quando GOOGLE_CLIENT_ID está ausente")
	}
}

func TestRegisterHandler_SetsSecureHttpOnlySameSiteCookie(t *testing.T) {
	expires := time.Now().UTC().Add(24 * time.Hour)
	stub := &stubAuthUseCases{
		registerFn: func(_ context.Context, input application.RegisterInput) (*domain.AuthResult, error) {
			return &domain.AuthResult{
				User: domain.User{
					ID:    "user-1",
					Email: input.Email,
					Name:  input.Name,
				},
				Workspace: domain.Workspace{
					ID:         "ws-1",
					Name:       "Workspace de Maria",
					Slug:       "maria-1234",
					IsPersonal: true,
					Role:       "Administrador",
				},
				RawToken:  "raw-opaque-token",
				ExpiresAt: expires,
			}, nil
		},
	}

	router := NewRouter(nil, NewAuthHandler(stub, true, nil))
	body := bytes.NewBufferString(`{"email":"maria@osknow.dev","name":"Maria","password":"Password123"}`)
	req := httptest.NewRequest(http.MethodPost, "/auth/register", body)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("esperava 201 Created, obteve %d (%s)", rec.Code, rec.Body.String())
	}

	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("esperava 1 cookie, obteve %d", len(cookies))
	}
	c := cookies[0]
	if c.Name != sessionCookieName || c.Value != "raw-opaque-token" {
		t.Errorf("cookie inesperado: %+v", c)
	}
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
		t.Errorf("atributos de segurança do cookie incorretos: HttpOnly=%v Secure=%v SameSite=%v", c.HttpOnly, c.Secure, c.SameSite)
	}
	if strings.Contains(rec.Body.String(), "raw-opaque-token") {
		t.Fatal("token bruto não deve aparecer no body JSON")
	}
}

func TestLoginHandler_InvalidCredentialsAndRateLimit(t *testing.T) {
	stub := &stubAuthUseCases{
		loginFn: func(_ context.Context, input application.LoginInput) (*domain.AuthResult, error) {
			if input.Email == "locked@osknow.dev" {
				return nil, &domain.RateLimitError{RetryAfter: 60 * time.Second}
			}
			return nil, domain.ErrInvalidCredentials
		},
	}

	router := NewRouter(nil, NewAuthHandler(stub, true, nil))

	// Credenciais inválidas -> 401 genérico
	req := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewBufferString(`{"email":"user@osknow.dev","password":"bad"}`))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401, obteve %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "credenciais inválidas") {
		t.Errorf("mensagem deveria ser genérica, obteve %s", rec.Body.String())
	}

	// Rate limit -> 429 + Retry-After
	reqLocked := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewBufferString(`{"email":"locked@osknow.dev","password":"bad"}`))
	recLocked := httptest.NewRecorder()
	router.ServeHTTP(recLocked, reqLocked)

	if recLocked.Code != http.StatusTooManyRequests {
		t.Fatalf("esperava 429, obteve %d", recLocked.Code)
	}
	if recLocked.Header().Get("Retry-After") != "60" {
		t.Errorf("esperava Retry-After=60, obteve %q", recLocked.Header().Get("Retry-After"))
	}
}

func TestLogoutAndMeHandlers(t *testing.T) {
	revoked := false
	stub := &stubAuthUseCases{
		logoutFn: func(_ context.Context, rawToken string) error {
			if rawToken == "tok-1" {
				revoked = true
			}
			return nil
		},
		getSessionFn: func(_ context.Context, rawToken string) (*domain.SessionInfo, error) {
			if rawToken == "tok-1" && !revoked {
				return &domain.SessionInfo{
					User: domain.User{ID: "u-1", Email: "u@osknow.dev", Name: "User"},
				}, nil
			}
			return nil, domain.ErrUnauthorized
		},
	}

	router := NewRouter(nil, NewAuthHandler(stub, true, nil))

	// GET /auth/me com cookie válido
	meReq := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	meReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "tok-1"})
	meRec := httptest.NewRecorder()
	router.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 em /auth/me, obteve %d", meRec.Code)
	}

	// POST /auth/logout revoga e limpa cookie
	outReq := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	outReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "tok-1"})
	outRec := httptest.NewRecorder()
	router.ServeHTTP(outRec, outReq)
	if outRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 em /auth/logout, obteve %d", outRec.Code)
	}
	cookies := outRec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].MaxAge >= 0 {
		t.Fatalf("esperava cookie expirado no logout, obteve %+v", cookies)
	}

	// GET /auth/me após logout -> 401
	meAfterReq := httptest.NewRequest(http.MethodGet, "/auth/me", nil)
	meAfterReq.AddCookie(&http.Cookie{Name: sessionCookieName, Value: "tok-1"})
	meAfterRec := httptest.NewRecorder()
	router.ServeHTTP(meAfterRec, meAfterReq)
	if meAfterRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 após logout, obteve %d", meAfterRec.Code)
	}
}
