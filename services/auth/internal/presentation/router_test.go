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
	registerFn       func(ctx context.Context, input application.RegisterInput) (*domain.AuthResult, error)
	loginFn          func(ctx context.Context, input application.LoginInput) (*domain.AuthResult, error)
	loginLLDAPFn     func(ctx context.Context, input application.LLDAPLoginInput) (*domain.AuthResult, error)
	providersFn      func() domain.AuthProvidersStatus
	logoutFn         func(ctx context.Context, rawToken string) error
	getSessionFn     func(ctx context.Context, rawToken string) (*domain.SessionInfo, error)
	startGoogleFn    func(returnTo string) (string, string, time.Time, error)
	completeGoogleFn func(ctx context.Context, queryState, cookieValue, code, oauthError, userAgent, ipAddress string) (*domain.AuthResult, string, error)
}

func (s *stubAuthUseCases) Register(ctx context.Context, input application.RegisterInput) (*domain.AuthResult, error) {
	return s.registerFn(ctx, input)
}

func (s *stubAuthUseCases) Login(ctx context.Context, input application.LoginInput) (*domain.AuthResult, error) {
	return s.loginFn(ctx, input)
}

func (s *stubAuthUseCases) LoginLLDAP(ctx context.Context, input application.LLDAPLoginInput) (*domain.AuthResult, error) {
	if s.loginLLDAPFn != nil {
		return s.loginLLDAPFn(ctx, input)
	}
	return nil, domain.ErrLLDAPDisabled
}

func (s *stubAuthUseCases) ProvidersStatus() domain.AuthProvidersStatus {
	if s.providersFn != nil {
		return s.providersFn()
	}
	return domain.AuthProvidersStatus{Google: true, LLDAP: true, Local: true}
}

func (s *stubAuthUseCases) Logout(ctx context.Context, rawToken string) error {
	return s.logoutFn(ctx, rawToken)
}

func (s *stubAuthUseCases) GetSession(ctx context.Context, rawToken string) (*domain.SessionInfo, error) {
	return s.getSessionFn(ctx, rawToken)
}

func (s *stubAuthUseCases) StartGoogleLogin(returnTo string) (string, string, time.Time, error) {
	return s.startGoogleFn(returnTo)
}

func (s *stubAuthUseCases) CompleteGoogleLogin(ctx context.Context, queryState, cookieValue, code, oauthError, userAgent, ipAddress string) (*domain.AuthResult, string, error) {
	return s.completeGoogleFn(ctx, queryState, cookieValue, code, oauthError, userAgent, ipAddress)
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

func TestGoogleOAuthHandlers_LoginAndCallback(t *testing.T) {
	exp := time.Now().UTC().Add(10 * time.Minute)
	stub := &stubAuthUseCases{
		startGoogleFn: func(returnTo string) (string, string, time.Time, error) {
			return "https://accounts.google.com/o/oauth2/v2/auth?state=st-1", "signed-state-cookie", exp, nil
		},
		completeGoogleFn: func(_ context.Context, queryState, cookieValue, code, oauthError, _, _ string) (*domain.AuthResult, string, error) {
			if queryState == "bad-state" || cookieValue == "" {
				return nil, "/", domain.ErrOAuthStateInvalid
			}
			if code == "unverified" {
				return nil, "/", domain.ErrEmailNotVerified
			}
			return &domain.AuthResult{
				User:      domain.User{ID: "u-sso", Email: "sso@osknow.dev"},
				Workspace: domain.Workspace{ID: "ws-sso", IsPersonal: true, Role: "Administrador"},
				RawToken:  "sso-session-token",
				ExpiresAt: time.Now().UTC().Add(24 * time.Hour),
			}, "/docs", nil
		},
	}

	router := NewRouter(nil, NewAuthHandler(stub, true, nil))

	// 1. GET /auth/google/login -> 302 + cookie osknow_oauth_state HttpOnly+Secure+SameSite=Lax
	loginReq := httptest.NewRequest(http.MethodGet, "/auth/google/login?return_to=/docs", nil)
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)

	if loginRec.Code != http.StatusFound {
		t.Fatalf("esperava 302 Found em /auth/google/login, obteve %d", loginRec.Code)
	}
	stateCookies := loginRec.Result().Cookies()
	if len(stateCookies) != 1 || stateCookies[0].Name != oauthStateCookieName || !stateCookies[0].HttpOnly || !stateCookies[0].Secure || stateCookies[0].SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie de state OAuth inválido: %+v", stateCookies)
	}

	// 2. GET /auth/google/callback com state inválido -> 400
	badReq := httptest.NewRequest(http.MethodGet, "/auth/google/callback?state=bad-state&code=ok", nil)
	badReq.AddCookie(&http.Cookie{Name: oauthStateCookieName, Value: "signed-state-cookie"})
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para state inválido, obteve %d", badRec.Code)
	}

	// 3. GET /auth/google/callback com email não verificado -> 403
	unvReq := httptest.NewRequest(http.MethodGet, "/auth/google/callback?state=st-1&code=unverified", nil)
	unvReq.AddCookie(&http.Cookie{Name: oauthStateCookieName, Value: "signed-state-cookie"})
	unvRec := httptest.NewRecorder()
	router.ServeHTTP(unvRec, unvReq)
	if unvRec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para email_verified=false, obteve %d", unvRec.Code)
	}

	// 4. GET /auth/google/callback válido -> 302 para /docs + osknow_session HttpOnly+Secure+SameSite=Lax
	cbReq := httptest.NewRequest(http.MethodGet, "/auth/google/callback?state=st-1&code=valid", nil)
	cbReq.AddCookie(&http.Cookie{Name: oauthStateCookieName, Value: "signed-state-cookie"})
	cbRec := httptest.NewRecorder()
	router.ServeHTTP(cbRec, cbReq)

	if cbRec.Code != http.StatusFound || cbRec.Header().Get("Location") != "/docs" {
		t.Fatalf("esperava redirect 302 para /docs, obteve code=%d loc=%q", cbRec.Code, cbRec.Header().Get("Location"))
	}
	var sessionCookie *http.Cookie
	for _, c := range cbRec.Result().Cookies() {
		if c.Name == sessionCookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil || sessionCookie.Value != "sso-session-token" || !sessionCookie.HttpOnly || !sessionCookie.Secure || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("cookie de sessão OAuth inválido: %+v", sessionCookie)
	}
}

func TestAuthHealth_FailClosed_DoesNotLeakCredentials(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error {
			return errors.New("dial error postgres://auth_user:top_secret_pw@postgres:5432/osknow")
		},
	}, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, obtido %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "top_secret_pw") || strings.Contains(body, "postgres://") {
		t.Fatalf("resposta /health vazou credenciais ou string de conexão: %s", body)
	}
}

func TestAuth_WriteGuard_BlocksWritesOnDBFailure(t *testing.T) {
	useCaseCalled := false
	stub := &stubAuthUseCases{
		registerFn: func(_ context.Context, _ application.RegisterInput) (*domain.AuthResult, error) {
			useCaseCalled = true
			return nil, nil
		},
		loginFn: func(_ context.Context, _ application.LoginInput) (*domain.AuthResult, error) {
			useCaseCalled = true
			return nil, nil
		},
		logoutFn: func(_ context.Context, _ string) error {
			useCaseCalled = true
			return nil
		},
	}

	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(ctx context.Context) error { return errors.New("db down") },
	}, NewAuthHandler(stub, true, nil))

	for _, path := range []string{"/auth/register", "/auth/login", "/auth/lldap/login", "/auth/logout"} {
		useCaseCalled = false
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(`{}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if useCaseCalled {
			t.Fatalf("POST %s: caso de uso não deveria ser executado com banco indisponível", path)
		}
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("POST %s: esperava 503, obtido %d (%s)", path, rec.Code, rec.Body.String())
		}
	}
}

func TestLLDAPLoginAndProvidersHandlers(t *testing.T) {
	expires := time.Now().UTC().Add(24 * time.Hour)
	stub := &stubAuthUseCases{
		providersFn: func() domain.AuthProvidersStatus {
			return domain.AuthProvidersStatus{Google: true, LLDAP: true, Local: true}
		},
		loginLLDAPFn: func(_ context.Context, input application.LLDAPLoginInput) (*domain.AuthResult, error) {
			if input.Password == "" {
				return nil, domain.ErrInvalidInput
			}
			switch input.Username {
			case "admin.gotryx":
				return &domain.AuthResult{
					User: domain.User{
						ID:           "u-admin",
						Email:        "admin@gotryx.local",
						Name:         "Admin GoTryx",
						AuthProvider: "lldap",
						PlatformRole: "admin",
						IsActive:     true,
					},
					Workspace: domain.Workspace{ID: "ws-1", Name: "Workspace Admin", IsPersonal: true, Role: "Administrador"},
					RawToken:  "lldap-session-token",
					ExpiresAt: expires,
				}, nil
			case "inactive.gotryx":
				return nil, domain.ErrAccountInactive
			case "down.gotryx":
				return nil, domain.ErrLLDAPUnavailable
			default:
				return nil, domain.ErrInvalidCredentials
			}
		},
	}

	router := NewRouter(nil, NewAuthHandler(stub, true, nil))

	// GET /auth/providers
	provReq := httptest.NewRequest(http.MethodGet, "/auth/providers", nil)
	provRec := httptest.NewRecorder()
	router.ServeHTTP(provRec, provReq)
	if provRec.Code != http.StatusOK || !strings.Contains(provRec.Body.String(), `"lldap":true`) {
		t.Fatalf("GET /auth/providers inesperado: code=%d body=%s", provRec.Code, provRec.Body.String())
	}

	// POST /auth/lldap/login sucesso admin
	okReq := httptest.NewRequest(http.MethodPost, "/auth/lldap/login", bytes.NewBufferString(`{"username":"admin.gotryx","password":"Admin@123456"}`))
	okRec := httptest.NewRecorder()
	router.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obteve %d (%s)", okRec.Code, okRec.Body.String())
	}
	if !strings.Contains(okRec.Body.String(), `"platform_role":"admin"`) {
		t.Fatalf("esperava platform_role=admin no payload: %s", okRec.Body.String())
	}
	if len(okRec.Result().Cookies()) != 1 || okRec.Result().Cookies()[0].Name != sessionCookieName {
		t.Fatalf("esperava cookie osknow_session no login LLDAP")
	}

	// POST /auth/lldap/login senha vazia -> 400
	emptyReq := httptest.NewRequest(http.MethodPost, "/auth/lldap/login", bytes.NewBufferString(`{"username":"admin.gotryx","password":""}`))
	emptyRec := httptest.NewRecorder()
	router.ServeHTTP(emptyRec, emptyReq)
	if emptyRec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para senha vazia, obteve %d", emptyRec.Code)
	}

	// POST /auth/lldap/login credenciais inválidas -> 401 genérico
	badReq := httptest.NewRequest(http.MethodPost, "/auth/lldap/login", bytes.NewBufferString(`{"username":"unknown","password":"wrong"}`))
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusUnauthorized || !strings.Contains(badRec.Body.String(), "Usuário ou senha inválidos") {
		t.Fatalf("esperava 401 genérico, obteve %d (%s)", badRec.Code, badRec.Body.String())
	}

	// POST /auth/lldap/login conta desativada -> 403 sem cookie
	inactReq := httptest.NewRequest(http.MethodPost, "/auth/lldap/login", bytes.NewBufferString(`{"username":"inactive.gotryx","password":"ok"}`))
	inactRec := httptest.NewRecorder()
	router.ServeHTTP(inactRec, inactReq)
	if inactRec.Code != http.StatusForbidden || len(inactRec.Result().Cookies()) != 0 {
		t.Fatalf("esperava 403 sem cookie para conta inativa, obteve %d cookies=%d", inactRec.Code, len(inactRec.Result().Cookies()))
	}

	// POST /auth/lldap/login LLDAP indisponível -> 503
	downReq := httptest.NewRequest(http.MethodPost, "/auth/lldap/login", bytes.NewBufferString(`{"username":"down.gotryx","password":"ok"}`))
	downRec := httptest.NewRecorder()
	router.ServeHTTP(downRec, downReq)
	if downRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503 para LLDAP indisponível, obteve %d", downRec.Code)
	}
}
