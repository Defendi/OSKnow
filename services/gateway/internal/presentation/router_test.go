package presentation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/osknow/osknow/services/gateway/internal/domain"
	"github.com/osknow/osknow/services/gateway/internal/infrastructure"
	"github.com/osknow/osknow/services/shared/audit"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
)

func TestGatewayHealth_OK(t *testing.T) {
	authSrv := httptest.NewServer(http.NotFoundHandler())
	defer authSrv.Close()
	coreSrv := httptest.NewServer(http.NotFoundHandler())
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		HealthChecks: map[string]health.DependencyCheck{
			"postgres": func(ctx context.Context) error { return nil },
		},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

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
	if rec.Header().Get(HeaderCorrelationID) == "" {
		t.Error("esperava X-Correlation-ID na resposta")
	}
}

func TestGatewayHealth_FailClosed(t *testing.T) {
	router, err := NewRouter(RouterConfig{
		HealthChecks: map[string]health.DependencyCheck{
			"postgres": func(ctx context.Context) error { return errors.New("db down") },
		},
		AuthServiceURL:   "http://auth:8081",
		CoreServiceURL:   "http://core:8082",
		SessionValidator: infrastructure.NewAuthClient("http://auth:8081", time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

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

func TestGateway_PublicAuthProxy_PreservesRedirectAndCookies(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/google/login" {
			t.Fatalf("path inesperado no auth: %s", r.URL.Path)
		}
		if r.Header.Get(HeaderUserID) != "" || r.Header.Get(HeaderTenantID) != "" {
			t.Error("headers de identidade deveriam ter sido removidos no proxy /auth")
		}
		if r.Header.Get(HeaderCorrelationID) == "" {
			t.Error("esperava X-Correlation-ID propagado ao auth")
		}
		http.SetCookie(w, &http.Cookie{
			Name:     "osknow_oauth_state",
			Value:    "state-abc",
			Path:     "/auth",
			HttpOnly: true,
		})
		http.Redirect(w, r, "https://accounts.google.com/o/oauth2/v2/auth?state=state-abc", http.StatusFound)
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.NotFoundHandler())
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/auth/google/login?return_to=/workspaces", nil)
	req.Header.Set(HeaderUserID, "spoofed-user")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("esperava 302 Found, obtido %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); !strings.HasPrefix(loc, "https://accounts.google.com/") {
		t.Errorf("Location não preservada: %q", loc)
	}
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 || cookies[0].Name != "osknow_oauth_state" || cookies[0].Value != "state-abc" {
		t.Errorf("Set-Cookie não preservado: %+v", cookies)
	}
}

func TestGateway_ProtectedAPI_WithoutCookie_Returns401JSON(t *testing.T) {
	coreCalled := false
	authSrv := httptest.NewServer(http.NotFoundHandler())
	defer authSrv.Close()
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if coreCalled {
		t.Fatal("core não deveria ser chamado sem sessão válida")
	}
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 Unauthorized, obtido %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("esperava Content-Type JSON, obtido %q", ct)
	}
}

func TestGateway_HTMLNavigation_WithoutCookie_RedirectsWithSafeReturnTo(t *testing.T) {
	authSrv := httptest.NewServer(http.NotFoundHandler())
	defer authSrv.Close()
	coreSrv := httptest.NewServer(http.NotFoundHandler())
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/workspaces/123?tab=docs", nil)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusFound {
		t.Fatalf("esperava 302 Found, obtido %d", rec.Code)
	}
	loc := rec.Header().Get("Location")
	expected := "/login?return_to=%2Fworkspaces%2F123%3Ftab%3Ddocs"
	if loc != expected {
		t.Fatalf("esperava Location %q, obtido %q", expected, loc)
	}
}

func TestGateway_SanitizeReturnTo_BlocksOpenRedirect(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"/workspaces", "/workspaces"},
		{"/docs/1?v=2", "/docs/1?v=2"},
		{"//evil.com/phish", "/"},
		{"https://evil.com", "/"},
		{"/\\evil.com", "/"},
		{"/ok\r\nSet-Cookie: a=b", "/"},
		{"", "/"},
	}

	for _, tc := range cases {
		if got := SanitizeReturnTo(tc.input); got != tc.want {
			t.Errorf("SanitizeReturnTo(%q) = %q, esperava %q", tc.input, got, tc.want)
		}
	}
}

func TestGateway_AuthenticatedAPI_InjectsContextAndPreventsSpoofing(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/me" {
			t.Fatalf("path inesperado no auth: %s", r.URL.Path)
		}
		cookie, err := r.Cookie(SessionCookieName)
		if err != nil || cookie.Value != "sessao-valida-123" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(domain.SessionInfo{
			User: domain.SessionUser{
				ID:    "usr-autenticado-001",
				Email: "maria@osknow.dev",
				Name:  "Maria",
			},
			Workspace: &domain.SessionWorkspace{
				ID:         "ws-autenticado-999",
				Name:       "Workspace Maria",
				Slug:       "maria",
				IsPersonal: true,
			},
			ExpiresAt: time.Now().Add(time.Hour),
		})
	}))
	defer authSrv.Close()

	var (
		gotUserID        string
		gotTenantID      string
		gotWorkspaceHdr  string
		gotUserEmailHdr  string
		gotCorrelationID string
	)
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = r.Header.Get(HeaderUserID)
		gotTenantID = r.Header.Get(HeaderTenantID)
		gotWorkspaceHdr = r.Header.Get(HeaderWorkspaceID)
		gotUserEmailHdr = r.Header.Get(HeaderUserEmail)
		gotCorrelationID = r.Header.Get(HeaderCorrelationID)

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sessao-valida-123"})
	// Tentativa explícita de spoofing pelo cliente externo:
	req.Header.Set(HeaderUserID, "hacker")
	req.Header.Set(HeaderTenantID, "outro-tenant")
	req.Header.Set(HeaderWorkspaceID, "outro-workspace")
	req.Header.Set(HeaderUserEmail, "hacker@evil.com")
	req.Header.Set(HeaderCorrelationID, "corr-client-1234")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obtido %d (body: %s)", rec.Code, rec.Body.String())
	}
	if gotUserID != "usr-autenticado-001" {
		t.Errorf("X-User-ID spoofing não bloqueado: obtido %q", gotUserID)
	}
	if gotTenantID != "ws-autenticado-999" {
		t.Errorf("X-Tenant-ID spoofing não bloqueado: obtido %q", gotTenantID)
	}
	if gotWorkspaceHdr != "" {
		t.Errorf("X-Workspace-ID deveria ter sido removido, obtido %q", gotWorkspaceHdr)
	}
	if gotUserEmailHdr != "" {
		t.Errorf("X-User-Email deveria ter sido removido, obtido %q", gotUserEmailHdr)
	}
	if gotCorrelationID != "corr-client-1234" {
		t.Errorf("X-Correlation-ID não propagado corretamente: %q", gotCorrelationID)
	}
	if rec.Header().Get(HeaderCorrelationID) != "corr-client-1234" {
		t.Errorf("X-Correlation-ID ausente na resposta: %q", rec.Header().Get(HeaderCorrelationID))
	}
}

func TestGateway_AuthServiceFailure_FailClosed(t *testing.T) {
	coreCalled := false
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "qualquer-token"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if coreCalled {
		t.Fatal("core não deveria ser chamado quando auth falha (fail-closed)")
	}
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503 Service Unavailable em falha do auth, obtido %d", rec.Code)
	}
}

func TestGateway_APIKey_ReadSearchWriteIngestAndGuards(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/api-keys/validate" {
			t.Fatalf("path inesperado no auth: %s", r.URL.Path)
		}
		var req struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Token {
		case "osk_live_readonly":
			_ = json.NewEncoder(w).Encode(domain.APIKeyValidation{
				Valid:           true,
				KeyID:           "key-ro",
				WorkspaceID:     "ws-111",
				CreatedByUserID: "usr-admin-1",
				Scopes:          []string{"read", "write"},
				ReadOnly:        true,
			})
		case "osk_live_ingest":
			_ = json.NewEncoder(w).Encode(domain.APIKeyValidation{
				Valid:           true,
				KeyID:           "key-ing",
				WorkspaceID:     "ws-111",
				CreatedByUserID: "usr-admin-1",
				Scopes:          []string{"read", "ingest"},
				ReadOnly:        false,
			})
		case "osk_live_full":
			_ = json.NewEncoder(w).Encode(domain.APIKeyValidation{
				Valid:           true,
				KeyID:           "key-full",
				WorkspaceID:     "ws-111",
				CreatedByUserID: "usr-admin-1",
				Scopes:          []string{"read", "write", "ingest"},
				ReadOnly:        false,
			})
		case "osk_mcp_123":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer authSrv.Close()

	var (
		coreUserID     string
		coreTenantID   string
		coreAuthMethod string
		searchCalled   bool
		searchAuthMeth string
	)
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreUserID = r.Header.Get(HeaderUserID)
		coreTenantID = r.Header.Get(HeaderTenantID)
		coreAuthMethod = r.Header.Get(HeaderAuthMethod)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer coreSrv.Close()

	searchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		searchCalled = true
		searchAuthMeth = r.Header.Get(HeaderAuthMethod)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"results":[]}`))
	}))
	defer searchSrv.Close()

	client := infrastructure.NewAuthClient(authSrv.URL, time.Second)
	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SearchServiceURL: searchSrv.URL,
		SessionValidator: client,
		APIKeyValidator:  client,
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// 1. Leitura com Authorization: Bearer osk_live_readonly -> 200 e injeta headers
	reqRead := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-111/collections", nil)
	reqRead.Header.Set("Authorization", "Bearer osk_live_readonly")
	reqRead.Header.Set(HeaderAuthMethod, "spoofed")
	recRead := httptest.NewRecorder()
	router.ServeHTTP(recRead, reqRead)
	if recRead.Code != http.StatusOK {
		t.Fatalf("esperava 200 na leitura com API Key, obtido %d: %s", recRead.Code, recRead.Body.String())
	}
	if coreUserID != "usr-admin-1" || coreTenantID != "ws-111" || coreAuthMethod != "api_key" {
		t.Fatalf("headers injetados incorretos: user=%q tenant=%q method=%q", coreUserID, coreTenantID, coreAuthMethod)
	}

	// 2. Busca (POST .../search) com API Key read_only -> permitida no search-service
	reqSearch := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-111/search", nil)
	reqSearch.Header.Set(HeaderAPIKey, "osk_live_readonly")
	recSearch := httptest.NewRecorder()
	router.ServeHTTP(recSearch, reqSearch)
	if recSearch.Code != http.StatusOK || !searchCalled || searchAuthMeth != "api_key" {
		t.Fatalf("esperava 200 no search-service com API Key readonly, obtido %d (called=%v method=%q)", recSearch.Code, searchCalled, searchAuthMeth)
	}

	// 3. Escrita com API Key read_only -> 403 Forbidden
	reqWriteRO := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-111/documents", nil)
	reqWriteRO.Header.Set("Authorization", "Bearer osk_live_readonly")
	recWriteRO := httptest.NewRecorder()
	router.ServeHTTP(recWriteRO, reqWriteRO)
	if recWriteRO.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para escrita em API Key read_only, obtido %d", recWriteRO.Code)
	}

	// 4. Ingestão (/imports) com escopo ingest -> 200 OK; escrita normal (/documents) com apenas ingest -> 403
	reqIngest := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-111/imports", nil)
	reqIngest.Header.Set(HeaderAPIKey, "osk_live_ingest")
	recIngest := httptest.NewRecorder()
	router.ServeHTTP(recIngest, reqIngest)
	if recIngest.Code != http.StatusOK {
		t.Fatalf("esperava 200 para ingestão com escopo ingest, obtido %d", recIngest.Code)
	}

	reqDocNoWrite := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-111/documents", nil)
	reqDocNoWrite.Header.Set(HeaderAPIKey, "osk_live_ingest")
	recDocNoWrite := httptest.NewRecorder()
	router.ServeHTTP(recDocNoWrite, reqDocNoWrite)
	if recDocNoWrite.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para POST /documents sem escopo write, obtido %d", recDocNoWrite.Code)
	}

	// 5. Escrita com escopo write -> 200 OK
	reqWriteFull := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-111/documents", nil)
	reqWriteFull.Header.Set("Authorization", "Bearer osk_live_full")
	recWriteFull := httptest.NewRecorder()
	router.ServeHTTP(recWriteFull, reqWriteFull)
	if recWriteFull.Code != http.StatusOK {
		t.Fatalf("esperava 200 para escrita com escopo write, obtido %d", recWriteFull.Code)
	}

	// 6. Bloqueio cross-tenant -> 403 Forbidden
	reqCross := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-outro/collections", nil)
	reqCross.Header.Set("Authorization", "Bearer osk_live_full")
	recCross := httptest.NewRecorder()
	router.ServeHTTP(recCross, reqCross)
	if recCross.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 cross-tenant, obtido %d", recCross.Code)
	}

	// 7. Rejeição de Token MCP no canal REST -> 403 Forbidden
	reqMCP := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-111/collections", nil)
	reqMCP.Header.Set("Authorization", "Bearer osk_mcp_123")
	recMCP := httptest.NewRecorder()
	router.ServeHTTP(recMCP, reqMCP)
	if recMCP.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para Token MCP no gateway REST, obtido %d", recMCP.Code)
	}

	// 8. Gestão de api-keys/mcp-tokens exige sessão humana (API Key não autoriza) -> 401
	reqMgmt := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-111/api-keys", nil)
	reqMgmt.Header.Set("Authorization", "Bearer osk_live_full")
	recMgmt := httptest.NewRecorder()
	router.ServeHTTP(recMgmt, reqMgmt)
	if recMgmt.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 para gestão de api-keys sem sessão humana, obtido %d", recMgmt.Code)
	}
}

func TestGatewayHealth_FailClosed_DoesNotLeakCredentials(t *testing.T) {
	router, err := NewRouter(RouterConfig{
		HealthChecks: map[string]health.DependencyCheck{
			"postgres": func(ctx context.Context) error {
				return errors.New("failed to connect postgres://osknow_user:super_secret_pw@postgres:5432/osknow")
			},
		},
		AuthServiceURL:   "http://auth:8081",
		CoreServiceURL:   "http://core:8082",
		SessionValidator: infrastructure.NewAuthClient("http://auth:8081", time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503, obtido %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "super_secret_pw") || strings.Contains(body, "postgres://") {
		t.Fatalf("resposta /health vazou credenciais ou string de conexão: %s", body)
	}
}

func TestGateway_WriteGuard_BlocksWritesOnDBFailure(t *testing.T) {
	downstreamCalled := false
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downstreamCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		downstreamCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		HealthChecks: map[string]health.DependencyCheck{
			"postgres": func(ctx context.Context) error { return errors.New("db unavailable") },
		},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/v1/workspaces"},
		{http.MethodPut, "/api/v1/workspaces/1/documents/1"},
		{http.MethodPatch, "/api/v1/workspaces/1/notebooks/1"},
		{http.MethodDelete, "/api/v1/workspaces/1/documents/1"},
		{http.MethodPost, "/auth/register"},
		{http.MethodPost, "/auth/login"},
		{http.MethodPost, "/auth/logout"},
	}

	for _, tc := range cases {
		downstreamCalled = false
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if downstreamCalled {
			t.Fatalf("%s %s: não deveria chamar downstream com banco indisponível", tc.method, tc.path)
		}
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s %s: esperava 503, obtido %d (%s)", tc.method, tc.path, rec.Code, rec.Body.String())
		}
	}
}

func TestGateway_SearchProxy_ForwardsSearchWithInjectedIdentity(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"user":{"id":"usr-123","email":"a@b.com"},"workspace":{"id":"ws-999","name":"WS"}}`))
	}))
	defer authSrv.Close()

	coreCalled := false
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreCalled = true
		w.WriteHeader(http.StatusOK)
	}))
	defer coreSrv.Close()

	searchCalled := false
	searchSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		searchCalled = true
		if r.Header.Get(HeaderUserID) != "usr-123" {
			t.Errorf("esperava X-User-ID=usr-123, obtido %q", r.Header.Get(HeaderUserID))
		}
		if r.Header.Get(HeaderTenantID) != "ws-999" {
			t.Errorf("esperava X-Tenant-ID=ws-999, obtido %q", r.Header.Get(HeaderTenantID))
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer searchSrv.Close()

	router, err := NewRouter(RouterConfig{
		HealthChecks: map[string]health.DependencyCheck{
			"postgres": func(ctx context.Context) error { return nil },
		},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SearchServiceURL: searchSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-999/search?q=teste", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "valid-session"})
	req.Header.Set(HeaderUserID, "spoofed-user")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obtido %d", rec.Code)
	}
	if !searchCalled {
		t.Fatal("esperava encaminhamento para search-service")
	}
	if coreCalled {
		t.Fatal("não esperava chamada ao core para rota de busca")
	}
}

func TestGateway_RoutesWorkspaceCredentialsToAuthAndBlocksInternal(t *testing.T) {
	var authCredCalled bool
	var gotUserID string
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/me":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.SessionInfo{
				User:      domain.SessionUser{ID: "usr-cred-1", Email: "u@osknow.dev"},
				Workspace: &domain.SessionWorkspace{ID: "ws-cred-1"},
				ExpiresAt: time.Now().Add(time.Hour),
			})
		case "/api/v1/workspaces/ws-cred-1/api-keys", "/api/v1/workspaces/ws-cred-1/mcp-tokens":
			authCredCalled = true
			gotUserID = r.Header.Get(HeaderUserID)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/internal/api-keys/validate":
			t.Fatal("rota /internal/* não deveria ser encaminhada pelo gateway")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("core não deveria receber requisição de credenciais (%s)", r.URL.Path)
	}))
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		HealthChecks:     map[string]health.DependencyCheck{"postgres": func(ctx context.Context) error { return nil }},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// 1. /api/v1/workspaces/{ws}/api-keys vai para auth com X-User-ID
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-cred-1/api-keys", nil)
	req1.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "valid"})
	rec1 := httptest.NewRecorder()
	router.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK || !authCredCalled || gotUserID != "usr-cred-1" {
		t.Fatalf("roteamento api-keys falhou: code=%d called=%v user=%q", rec1.Code, authCredCalled, gotUserID)
	}

	// 2. /api/v1/workspaces/{ws}/mcp-tokens vai para auth
	authCredCalled = false
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-cred-1/mcp-tokens", nil)
	req2.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "valid"})
	rec2 := httptest.NewRecorder()
	router.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK || !authCredCalled {
		t.Fatalf("roteamento mcp-tokens falhou: code=%d called=%v", rec2.Code, authCredCalled)
	}

	// 3. /internal/* é bloqueado publicamente (404)
	req3 := httptest.NewRequest(http.MethodPost, "/internal/api-keys/validate", nil)
	rec3 := httptest.NewRecorder()
	router.ServeHTTP(rec3, req3)
	if rec3.Code != http.StatusNotFound {
		t.Fatalf("esperava 404 para /internal/* no gateway, obteve %d", rec3.Code)
	}
}

type recordingAuditPublisher struct {
	mu     sync.Mutex
	events []audit.AuditEvent
}

func (p *recordingAuditPublisher) Publish(ev audit.AuditEvent) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, ev)
}

func (p *recordingAuditPublisher) Ping(context.Context) error { return nil }

func (p *recordingAuditPublisher) Close() error { return nil }

func (p *recordingAuditPublisher) snapshot() []audit.AuditEvent {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]audit.AuditEvent, len(p.events))
	copy(out, p.events)
	return out
}

func TestGateway_RateLimit_IsolatedByWorkspaceAndAPIKey(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/api-keys/validate" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		var req struct {
			Token string `json:"token"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch req.Token {
		case "osk_live_wsA_k1":
			_ = json.NewEncoder(w).Encode(domain.APIKeyValidation{
				Valid: true, KeyID: "key-a1", WorkspaceID: "ws-a", CreatedByUserID: "usr-a1", Scopes: []string{"read"},
			})
		case "osk_live_wsA_k2":
			_ = json.NewEncoder(w).Encode(domain.APIKeyValidation{
				Valid: true, KeyID: "key-a2", WorkspaceID: "ws-a", CreatedByUserID: "usr-a2", Scopes: []string{"read"},
			})
		case "osk_live_wsB_k1":
			_ = json.NewEncoder(w).Encode(domain.APIKeyValidation{
				Valid: true, KeyID: "key-b1", WorkspaceID: "ws-b", CreatedByUserID: "usr-b1", Scopes: []string{"read"},
			})
		default:
			w.WriteHeader(http.StatusUnauthorized)
		}
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer coreSrv.Close()

	auditPub := &recordingAuditPublisher{}
	limiter := infrastructure.NewTokenBucketLimiter(infrastructure.RateLimitConfig{
		WorkspaceRPM:    60,
		WorkspaceBurst:  4,
		CredentialRPM:   60,
		CredentialBurst: 2,
	})
	client := infrastructure.NewAuthClient(authSrv.URL, time.Second)

	router, err := NewRouter(RouterConfig{
		HealthChecks:     map[string]health.DependencyCheck{"postgres": func(ctx context.Context) error { return nil }},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: client,
		APIKeyValidator:  client,
		RateLimiter:      limiter,
		AuditPublisher:   auditPub,
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// Rajada na API Key A1 (burst 2): 2 passam com 200, 3a retorna 429 + Retry-After
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-a/collections", nil)
		req.Header.Set("Authorization", "Bearer osk_live_wsA_k1")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("req %d deveria passar (200), obteve %d", i+1, rec.Code)
		}
		if rec.Header().Get("X-RateLimit-Limit") == "" || rec.Header().Get("X-RateLimit-Remaining") == "" {
			t.Fatalf("headers X-RateLimit-* ausentes na resposta 200")
		}
	}

	reqExcess := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-a/collections", nil)
	reqExcess.Header.Set("Authorization", "Bearer osk_live_wsA_k1")
	recExcess := httptest.NewRecorder()
	router.ServeHTTP(recExcess, reqExcess)
	if recExcess.Code != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 Too Many Requests para API Key A1 excedida, obteve %d", recExcess.Code)
	}
	if recExcess.Header().Get("Retry-After") == "" || recExcess.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Fatalf("headers de rate limit inválidos no 429: Retry-After=%q Remaining=%q",
			recExcess.Header().Get("Retry-After"), recExcess.Header().Get("X-RateLimit-Remaining"))
	}

	// Em paralelo: API Key A2 (mesmo ws-a) e Workspace B (ws-b) operam normalmente
	var wg sync.WaitGroup
	errs := make(chan string, 4)
	for _, tc := range []struct {
		ws    string
		token string
	}{
		{"ws-a", "osk_live_wsA_k2"},
		{"ws-b", "osk_live_wsB_k1"},
		{"ws-b", "osk_live_wsB_k1"},
	} {
		wg.Add(1)
		go func(ws, token string) {
			defer wg.Done()
			req := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/"+ws+"/collections", nil)
			req.Header.Set("Authorization", "Bearer "+token)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				errs <- ws + "/" + token + " falhou com status " + rec.Result().Status
			}
		}(tc.ws, tc.token)
	}
	wg.Wait()
	close(errs)
	for msg := range errs {
		t.Fatal(msg)
	}

	// Verifica auditoria de rate_limit_exceeded
	var foundRateLimitAudit bool
	for _, ev := range auditPub.snapshot() {
		if ev.Action == "rate_limit_exceeded" && ev.Outcome == audit.OutcomeDenied && ev.WorkspaceID == "ws-a" {
			foundRateLimitAudit = true
			break
		}
	}
	if !foundRateLimitAudit {
		t.Fatal("esperava evento de auditoria rate_limit_exceeded com outcome negado para ws-a")
	}
}

func TestGateway_MetricsAndTraceparentPropagation(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/me" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.SessionInfo{
				User:      domain.SessionUser{ID: "u-1", Email: "u@osknow.dev"},
				Workspace: &domain.SessionWorkspace{ID: "ws-1", Name: "WS"},
				ExpiresAt: time.Now().Add(time.Hour),
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer authSrv.Close()

	var upstreamTraceparent, upstreamCorrID string
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamTraceparent = r.Header.Get("traceparent")
		upstreamCorrID = r.Header.Get(HeaderCorrelationID)
		w.WriteHeader(http.StatusOK)
	}))
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// 1. /metrics responde 200 sem exigir sessão
	mReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	mRec := httptest.NewRecorder()
	router.ServeHTTP(mRec, mReq)
	if mRec.Code != http.StatusOK || !strings.Contains(mRec.Body.String(), `service_info{service="gateway"} 1`) {
		t.Fatalf("esperava /metrics 200 com service_info, obtido code=%d body=%s", mRec.Code, mRec.Body.String())
	}

	// 2. Proxy propaga traceparent e X-Correlation-ID para o upstream
	apiReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	apiReq.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-1"})
	apiRec := httptest.NewRecorder()
	router.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusOK {
		t.Fatalf("esperava 200, obtido %d", apiRec.Code)
	}
	if upstreamTraceparent == "" || upstreamCorrID == "" {
		t.Fatalf("esperava traceparent e X-Correlation-ID propagados ao upstream, got tp=%q corr=%q", upstreamTraceparent, upstreamCorrID)
	}
}

func TestGateway_RoutesOpsToManagementAPIWithHumanSession(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/me" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.SessionInfo{
				User:      domain.SessionUser{ID: "admin-uuid-1", Email: "admin@osknow.dev", PlatformRole: "admin"},
				Workspace: &domain.SessionWorkspace{ID: "ws-1", Name: "WS"},
				ExpiresAt: time.Now().Add(time.Hour),
			})
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.NotFoundHandler())
	defer coreSrv.Close()

	var gotUserID string
	mgmtSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotUserID = r.Header.Get(HeaderUserID)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"services":[]}`))
	}))
	defer mgmtSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		ManagementAPIURL: mgmtSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ops/overview", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-admin"})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK em /api/v1/ops/overview, obtido %d (%s)", rec.Code, rec.Body.String())
	}
	if gotUserID != "admin-uuid-1" {
		t.Fatalf("esperava X-User-ID=admin-uuid-1 encaminhado para management-api, obtido %q", gotUserID)
	}
}

func TestGateway_LLDAPRoutesAndPlatformRoleHeaderAntiSpoofing(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/auth/providers":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"google":true,"lldap":true,"local":true}`))
		case "/auth/lldap/login":
			http.SetCookie(w, &http.Cookie{Name: SessionCookieName, Value: "lldap-tok", HttpOnly: true})
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"user":{"id":"u-lldap","platform_role":"admin"}}`))
		case "/auth/me":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.SessionInfo{
				User:      domain.SessionUser{ID: "u-common", Email: "cliente@gotryx.local", AuthProvider: "lldap", PlatformRole: "user"},
				Workspace: &domain.SessionWorkspace{ID: "ws-1", Name: "WS"},
				ExpiresAt: time.Now().Add(time.Hour),
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer authSrv.Close()

	var gotPlatformRole, gotIsAdmin string
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPlatformRole = r.Header.Get(HeaderPlatformRole)
		gotIsAdmin = r.Header.Get(HeaderUserIsAdmin)
		w.WriteHeader(http.StatusOK)
	}))
	defer coreSrv.Close()

	limiter := infrastructure.NewTokenBucketLimiter(infrastructure.RateLimitConfig{
		WorkspaceRPM:    60,
		WorkspaceBurst:  5,
		CredentialRPM:   60,
		CredentialBurst: 2,
	})

	router, err := NewRouter(RouterConfig{
		HealthChecks:     map[string]health.DependencyCheck{"postgres": func(ctx context.Context) error { return nil }},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
		RateLimiter:      limiter,
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// 1. GET /auth/providers
	provReq := httptest.NewRequest(http.MethodGet, "/auth/providers", nil)
	provRec := httptest.NewRecorder()
	router.ServeHTTP(provRec, provReq)
	if provRec.Code != http.StatusOK || !strings.Contains(provRec.Body.String(), `"lldap":true`) {
		t.Fatalf("GET /auth/providers falhou: code=%d body=%s", provRec.Code, provRec.Body.String())
	}

	// 2. POST /auth/lldap/login com rate limiting (2 passam, 3a retorna 429)
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/auth/lldap/login", strings.NewReader(`{"username":"admin.gotryx","password":"x"}`))
		req.RemoteAddr = "10.0.0.10:12345"
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("tentativa %d em /auth/lldap/login deveria passar, obteve %d", i+1, rec.Code)
		}
	}
	reqBlocked := httptest.NewRequest(http.MethodPost, "/auth/lldap/login", strings.NewReader(`{"username":"admin.gotryx","password":"x"}`))
	reqBlocked.RemoteAddr = "10.0.0.10:12345"
	recBlocked := httptest.NewRecorder()
	router.ServeHTTP(recBlocked, reqBlocked)
	if recBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 no rate limit de /auth/lldap/login, obteve %d", recBlocked.Code)
	}

	// 3. Anti-spoofing: cliente comum tentando forjar X-Platform-Role=admin e X-User-Is-Admin=true
	apiReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	apiReq.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-user"})
	apiReq.Header.Set(HeaderPlatformRole, "admin")
	apiReq.Header.Set(HeaderUserIsAdmin, "true")
	apiRec := httptest.NewRecorder()
	router.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obteve %d", apiRec.Code)
	}
	if gotPlatformRole != "user" || gotIsAdmin != "false" {
		t.Fatalf("anti-spoofing falhou: X-Platform-Role=%q X-User-Is-Admin=%q", gotPlatformRole, gotIsAdmin)
	}
}

type captureAuditPublisher struct {
	mu     sync.Mutex
	events []audit.AuditEvent
}

func (c *captureAuditPublisher) Publish(ev audit.AuditEvent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.events = append(c.events, ev)
}

func (c *captureAuditPublisher) Ping(context.Context) error { return nil }
func (c *captureAuditPublisher) Close() error               { return nil }

func TestGateway_RequirePlatformAdmin_BlocksCommonUserAndAPIKeyAndAllowsAdmin(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/auth/me" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		cookie, err := r.Cookie(SessionCookieName)
		if err != nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if cookie.Value == "sess-admin" {
			_ = json.NewEncoder(w).Encode(domain.SessionInfo{
				User:      domain.SessionUser{ID: "admin-1", Email: "admin@gotryx.local", AuthProvider: "lldap", PlatformRole: "admin"},
				Workspace: &domain.SessionWorkspace{ID: "ws-admin", Name: "Admin WS", Role: "Administrador"},
				ExpiresAt: time.Now().Add(time.Hour),
			})
			return
		}
		_ = json.NewEncoder(w).Encode(domain.SessionInfo{
			User:      domain.SessionUser{ID: "user-1", Email: "cliente@gotryx.local", AuthProvider: "lldap", PlatformRole: "user"},
			Workspace: &domain.SessionWorkspace{ID: "ws-user", Name: "User WS", Role: "Administrador"},
			ExpiresAt: time.Now().Add(time.Hour),
		})
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.NotFoundHandler())
	defer coreSrv.Close()

	var mgmtHits int
	var lastRole, lastIsAdmin string
	mgmtSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mgmtHits++
		lastRole = r.Header.Get(HeaderPlatformRole)
		lastIsAdmin = r.Header.Get(HeaderUserIsAdmin)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer mgmtSrv.Close()

	auditCap := &captureAuditPublisher{}
	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		ManagementAPIURL: mgmtSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
		AuditPublisher:   auditCap,
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	protectedPaths := []string{
		"/api/v1/admin/users",
		"/api/v1/admin/quotas",
		"/api/v1/ops/overview",
		"/api/v1/observability/overview",
		"/api/v1/services/health",
	}

	// 1. Sem sessão -> 401
	for _, path := range protectedPaths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("sem sessão em %s: esperava 401, obteve %d", path, rec.Code)
		}
	}

	// 2. API Key sem sessão -> 403 + auditoria negado
	for _, path := range protectedPaths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set(HeaderAPIKey, "osk_live_fakekey1234567890")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("API key em %s: esperava 403, obteve %d", path, rec.Code)
		}
	}

	// 3. Usuário comum (mesmo com spoofing de X-Platform-Role: admin) -> 403 + auditoria negado
	for _, path := range protectedPaths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-user"})
		req.Header.Set(HeaderPlatformRole, "admin")
		req.Header.Set(HeaderUserIsAdmin, "true")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("usuário comum em %s: esperava 403, obteve %d", path, rec.Code)
		}
	}
	if mgmtHits != 0 {
		t.Fatalf("management-api não deveria ter sido chamada por não-admin, hits=%d", mgmtHits)
	}

	deniedCount := 0
	for _, ev := range auditCap.events {
		if ev.Outcome == audit.OutcomeDenied && ev.ResourceType == "admin_rbac" {
			deniedCount++
		}
	}
	if deniedCount < len(protectedPaths)*2 {
		t.Fatalf("esperava ao menos %d eventos de auditoria negados, obteve %d", len(protectedPaths)*2, deniedCount)
	}

	// 4. Administrador global -> 200 OK roteado para management-api
	for _, path := range protectedPaths {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-admin"})
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("admin em %s: esperava 200, obteve %d (%s)", path, rec.Code, rec.Body.String())
		}
	}
	if mgmtHits != len(protectedPaths) {
		t.Fatalf("esperava %d chamadas na management-api, obteve %d", len(protectedPaths), mgmtHits)
	}
	if lastRole != "admin" || lastIsAdmin != "true" {
		t.Fatalf("esperava headers X-Platform-Role=admin e X-User-Is-Admin=true, obteve %q / %q", lastRole, lastIsAdmin)
	}
}

func TestGateway_MeProfileRoutes_RequiresHumanSessionAndProxiesToAuth(t *testing.T) {
	var authHits int
	var lastUserID string
	var lastPath string

	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/auth/me" {
			cookie, err := r.Cookie(SessionCookieName)
			if err != nil || cookie.Value != "sess-user" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"user":{"id":"u-100","email":"u@osknow.local","name":"User","platform_role":"user"},"workspace":{"id":"ws-1","name":"Pessoal","slug":"pessoal","role":"Administrador"}}`))
			return
		}
		authHits++
		lastUserID = r.Header.Get(HeaderUserID)
		lastPath = r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("core não deveria ser chamado para %s", r.URL.Path)
	}))
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// Sem sessão -> 401
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem sessão, obteve %d", recUnauth.Code)
	}

	// Apenas API Key -> 401 (exige sessão humana)
	reqKey := httptest.NewRequest(http.MethodGet, "/api/v1/me", nil)
	reqKey.Header.Set(HeaderAPIKey, "osk_key_123")
	recKey := httptest.NewRecorder()
	router.ServeHTTP(recKey, reqKey)
	if recKey.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 para API Key em /api/v1/me, obteve %d", recKey.Code)
	}

	// Com sessão humana válida -> 200 roteado ao auth com X-User-ID injetado
	reqOK := httptest.NewRequest(http.MethodPatch, "/api/v1/me", strings.NewReader(`{"name":"Novo"}`))
	reqOK.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-user"})
	reqOK.Header.Set(HeaderUserID, "spoofed-id")
	recOK := httptest.NewRecorder()
	router.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("esperava 200 com sessão válida, obteve %d: %s", recOK.Code, recOK.Body.String())
	}
	if authHits != 1 || lastUserID != "u-100" || lastPath != "/api/v1/me" {
		t.Fatalf("proxy /api/v1/me inesperado: hits=%d userID=%q path=%q", authHits, lastUserID, lastPath)
	}
}

func TestGateway_PublicShareRoutes_NoSessionAndNoIndex(t *testing.T) {
	authSrv := httptest.NewServer(http.NotFoundHandler())
	defer authSrv.Close()

	var coreHits int
	var spoofedUserSeen string
	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		coreHits++
		spoofedUserSeen = r.Header.Get(HeaderUserID)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"document":{"title":"Nota Pública"}}`))
	}))
	defer coreSrv.Close()

	webSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html><body>share-spa</body></html>"))
	}))
	defer webSrv.Close()

	router, err := NewRouter(RouterConfig{
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		WebBackofficeURL: webSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
		RateLimiter:      infrastructure.NewTokenBucketLimiter(infrastructure.RateLimitConfig{WorkspaceRPM: 60, WorkspaceBurst: 10, CredentialRPM: 60, CredentialBurst: 10}),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// API pública /api/v1/public/share/{token} sem sessão
	reqAPI := httptest.NewRequest(http.MethodGet, "/api/v1/public/share/token-abc-1234567890", nil)
	reqAPI.Header.Set(HeaderUserID, "spoofed-user")
	recAPI := httptest.NewRecorder()
	router.ServeHTTP(recAPI, reqAPI)
	if recAPI.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK na API pública de share, obteve %d: %s", recAPI.Code, recAPI.Body.String())
	}
	if coreHits != 1 || spoofedUserSeen != "" {
		t.Fatalf("esperava proxy ao core sem X-User-ID, hits=%d user=%q", coreHits, spoofedUserSeen)
	}
	if got := recAPI.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Fatalf("X-Robots-Tag ausente ou incorreto na API pública: %q", got)
	}

	// POST bloqueado em /api/v1/public/share/{token}
	reqPost := httptest.NewRequest(http.MethodPost, "/api/v1/public/share/token-abc-1234567890", nil)
	recPost := httptest.NewRecorder()
	router.ServeHTTP(recPost, reqPost)
	if recPost.Code != http.StatusMethodNotAllowed {
		t.Fatalf("esperava 405 em POST público, obteve %d", recPost.Code)
	}

	// Página pública /share/{token} sem sessão com X-Robots-Tag
	reqPage := httptest.NewRequest(http.MethodGet, "/share/token-abc-1234567890", nil)
	recPage := httptest.NewRecorder()
	router.ServeHTTP(recPage, reqPage)
	if recPage.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK em /share/{token}, obteve %d", recPage.Code)
	}
	if got := recPage.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Fatalf("X-Robots-Tag ausente ou incorreto em /share/{token}: %q", got)
	}
}

func TestGateway_ExtractClientIP_TrustedProxiesAndSpoofing(t *testing.T) {
	trusted := []netip.Prefix{
		netip.MustParsePrefix("127.0.0.0/8"),
		netip.MustParsePrefix("10.0.0.0/8"),
	}

	// 1. RemoteAddr não confiável: ignora X-Forwarded-For e X-Real-IP
	reqUntrusted := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	reqUntrusted.RemoteAddr = "198.51.100.20:44321"
	reqUntrusted.Header.Set("X-Forwarded-For", "203.0.113.99")
	reqUntrusted.Header.Set("X-Real-IP", "203.0.113.88")
	if got := extractClientIP(reqUntrusted, trusted); got != "198.51.100.20" {
		t.Fatalf("RemoteAddr não confiável deveria ignorar XFF/X-Real-IP: obtido %q", got)
	}

	// 2. RemoteAddr confiável com cadeia XFF contendo IP forjado à esquerda: pega o IP imediatamente anterior aos proxies confiáveis
	reqSpoofedChain := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	reqSpoofedChain.RemoteAddr = "10.0.0.5:12345"
	reqSpoofedChain.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.5, 10.0.0.2")
	if got := extractClientIP(reqSpoofedChain, trusted); got != "203.0.113.5" {
		t.Fatalf("esperava 203.0.113.5 da cadeia XFF confiável, obtido %q", got)
	}

	// 3. RemoteAddr confiável com X-Real-IP (sem XFF)
	reqRealIP := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	reqRealIP.RemoteAddr = "127.0.0.1:8080"
	reqRealIP.Header.Set("X-Real-IP", "203.0.113.77")
	if got := extractClientIP(reqRealIP, trusted); got != "203.0.113.77" {
		t.Fatalf("esperava 203.0.113.77 via X-Real-IP confiável, obtido %q", got)
	}

	// 4. Sem trustedProxies configurados: sempre usa RemoteAddr
	reqNoTrusted := httptest.NewRequest(http.MethodPost, "/auth/login", nil)
	reqNoTrusted.RemoteAddr = "127.0.0.1:8080"
	reqNoTrusted.Header.Set("X-Forwarded-For", "203.0.113.99")
	if got := extractClientIP(reqNoTrusted, nil); got != "127.0.0.1" {
		t.Fatalf("sem trustedProxies deveria usar RemoteAddr, obtido %q", got)
	}
}

func TestGateway_PublicAuthAndShareRateLimit_IsolatedByIPAndIncludesRegister(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"document":{}}`))
	}))
	defer coreSrv.Close()

	limiter := infrastructure.NewTokenBucketLimiter(infrastructure.RateLimitConfig{
		WorkspaceRPM:    60,
		WorkspaceBurst:  2, // Se ainda usasse bucket global "auth-public" ou "public-share", o 2º IP seria bloqueado!
		CredentialRPM:   60,
		CredentialBurst: 2,
	})

	router, err := NewRouter(RouterConfig{
		HealthChecks:     map[string]health.DependencyCheck{"postgres": func(ctx context.Context) error { return nil }},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
		RateLimiter:      limiter,
		TrustedProxies:   []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")},
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// 1. POST /auth/register limitado por IP (2 passam, 3a bloqueia com 429)
	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{"email":"a@b.com"}`))
		req.RemoteAddr = "198.51.100.10:1111"
		req.Header.Set("X-Forwarded-For", "203.0.113.1") // IP externo não confiável: XFF deve ser ignorado
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("tentativa %d em /auth/register deveria passar, obteve %d", i+1, rec.Code)
		}
	}
	reqRegBlocked := httptest.NewRequest(http.MethodPost, "/auth/register", strings.NewReader(`{"email":"a@b.com"}`))
	reqRegBlocked.RemoteAddr = "198.51.100.10:2222"
	reqRegBlocked.Header.Set("X-Forwarded-For", "203.0.113.2") // Tentativa de bypass forjando XFF
	recRegBlocked := httptest.NewRecorder()
	router.ServeHTTP(recRegBlocked, reqRegBlocked)
	if recRegBlocked.Code != http.StatusTooManyRequests {
		t.Fatalf("esperava 429 em /auth/register mesmo com XFF forjado, obteve %d", recRegBlocked.Code)
	}

	// 2. Outro IP distinto em POST /auth/login NÃO sofre impacto do primeiro IP (sem bucket global compartilhado)
	for i := 0; i < 2; i++ {
		reqOtherIP := httptest.NewRequest(http.MethodPost, "/auth/login", strings.NewReader(`{"email":"b@b.com"}`))
		reqOtherIP.RemoteAddr = "198.51.100.20:3333"
		recOtherIP := httptest.NewRecorder()
		router.ServeHTTP(recOtherIP, reqOtherIP)
		if recOtherIP.Code != http.StatusOK {
			t.Fatalf("outro IP em /auth/login não deveria ser bloqueado pelo IP anterior (req %d): %d", i+1, recOtherIP.Code)
		}
	}

	// 3. Mesmo isolamento por IP em /api/v1/public/share/*
	for _, ip := range []string{"198.51.100.30:1000", "198.51.100.31:1000"} {
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/public/share/tok-123", nil)
			req.RemoteAddr = ip
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("IP %s req %d em /api/v1/public/share/ deveria passar, obteve %d", ip, i+1, rec.Code)
			}
		}
	}
}

func TestGateway_SecurityHeaders_AppliedGloballyWithoutOverwriting(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		w.WriteHeader(http.StatusOK)
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.NotFoundHandler())
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		HealthChecks:     map[string]health.DependencyCheck{"postgres": func(ctx context.Context) error { return nil }},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	// 1. /health recebe todos os headers de segurança padrão
	reqHealth := httptest.NewRequest(http.MethodGet, "/health", nil)
	recHealth := httptest.NewRecorder()
	router.ServeHTTP(recHealth, reqHealth)

	expectedHeaders := map[string]string{
		"X-Content-Type-Options": "nosniff",
		"X-Frame-Options":        "DENY",
		"Referrer-Policy":        "strict-origin-when-cross-origin",
		"Permissions-Policy":     "camera=(), microphone=(), geolocation=()",
	}
	for k, want := range expectedHeaders {
		if got := recHealth.Header().Get(k); got != want {
			t.Errorf("header %s em /health: esperava %q, obtido %q", k, want, got)
		}
	}

	// 2. Upstream que já define X-Frame-Options não é sobrescrito nem duplicado
	reqAuth := httptest.NewRequest(http.MethodGet, "/auth/providers", nil)
	recAuth := httptest.NewRecorder()
	router.ServeHTTP(recAuth, reqAuth)
	if vals := recAuth.Header().Values("X-Frame-Options"); len(vals) != 1 || vals[0] != "SAMEORIGIN" {
		t.Fatalf("X-Frame-Options do upstream deveria ser preservado sem duplicação, obtido %v", vals)
	}
	if got := recAuth.Header().Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("X-Content-Type-Options deveria ser aplicado, obtido %q", got)
	}
}

func TestGateway_MetricsAuth_ProtectsEndpoint(t *testing.T) {
	authSrv := httptest.NewServer(http.NotFoundHandler())
	defer authSrv.Close()
	coreSrv := httptest.NewServer(http.NotFoundHandler())
	defer coreSrv.Close()

	t.Run("com token configurado exige Bearer válido", func(t *testing.T) {
		router, err := NewRouter(RouterConfig{
			AuthServiceURL:   authSrv.URL,
			CoreServiceURL:   coreSrv.URL,
			SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
			MetricsAuthToken: "super-secret-metrics-token",
		})
		if err != nil {
			t.Fatalf("erro ao criar router: %v", err)
		}

		// Sem header -> 401
		recNoAuth := httptest.NewRecorder()
		router.ServeHTTP(recNoAuth, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if recNoAuth.Code != http.StatusUnauthorized {
			t.Fatalf("esperava 401 sem Authorization, obtido %d", recNoAuth.Code)
		}

		// Token inválido -> 403
		reqWrong := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		reqWrong.Header.Set("Authorization", "Bearer wrong-token")
		recWrong := httptest.NewRecorder()
		router.ServeHTTP(recWrong, reqWrong)
		if recWrong.Code != http.StatusForbidden {
			t.Fatalf("esperava 403 com token inválido, obtido %d", recWrong.Code)
		}

		// Token válido -> 200
		reqOK := httptest.NewRequest(http.MethodGet, "/metrics", nil)
		reqOK.Header.Set("Authorization", "Bearer super-secret-metrics-token")
		recOK := httptest.NewRecorder()
		router.ServeHTTP(recOK, reqOK)
		if recOK.Code != http.StatusOK {
			t.Fatalf("esperava 200 com token válido, obtido %d", recOK.Code)
		}
	})

	t.Run("produção sem METRICS_AUTH_TOKEN falha fechado com 403", func(t *testing.T) {
		t.Setenv("METRICS_AUTH_TOKEN", "")
		router, err := NewRouter(RouterConfig{
			AuthServiceURL:   authSrv.URL,
			CoreServiceURL:   coreSrv.URL,
			SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
			AppEnv:           "production",
		})
		if err != nil {
			t.Fatalf("erro ao criar router: %v", err)
		}

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("esperava 403 em produção sem METRICS_AUTH_TOKEN, obtido %d", rec.Code)
		}
	})
}

func TestGateway_NoDuplicateTraceparentAndCorrelationIDOnProxiedResponses(t *testing.T) {
	authSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simula upstream devolvendo traceparent e X-Correlation-ID na resposta
		w.Header().Set("traceparent", r.Header.Get("traceparent"))
		w.Header().Set(HeaderCorrelationID, r.Header.Get(HeaderCorrelationID))
		if r.URL.Path == "/auth/me" {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(domain.SessionInfo{
				User:      domain.SessionUser{ID: "u-1", Email: "u@osknow.dev"},
				Workspace: &domain.SessionWorkspace{ID: "ws-1", Name: "WS"},
				ExpiresAt: time.Now().Add(time.Hour),
			})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"local":true}`))
	}))
	defer authSrv.Close()

	coreSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("traceparent", r.Header.Get("traceparent"))
		w.Header().Set(HeaderCorrelationID, r.Header.Get(HeaderCorrelationID))
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"workspaces":[]}`))
	}))
	defer coreSrv.Close()

	router, err := NewRouter(RouterConfig{
		HealthChecks:     map[string]health.DependencyCheck{"postgres": func(ctx context.Context) error { return nil }},
		AuthServiceURL:   authSrv.URL,
		CoreServiceURL:   coreSrv.URL,
		SessionValidator: infrastructure.NewAuthClient(authSrv.URL, time.Second),
	})
	if err != nil {
		t.Fatalf("erro ao criar router: %v", err)
	}

	const incomingCorr = "corr-e2e-12345678"
	const incomingTraceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	const incomingTP = "00-" + incomingTraceID + "-00f067aa0ba902b7-01"

	// 1. Rota /auth/* atravessando o proxy reverso
	authReq := httptest.NewRequest(http.MethodGet, "/auth/providers", nil)
	authReq.Header.Set(HeaderCorrelationID, incomingCorr)
	authReq.Header.Set("traceparent", incomingTP)
	authRec := httptest.NewRecorder()
	router.ServeHTTP(authRec, authReq)
	if authRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 em /auth/providers, obtido %d", authRec.Code)
	}
	if vals := authRec.Result().Header.Values("traceparent"); len(vals) != 1 || !strings.HasPrefix(vals[0], "00-"+incomingTraceID+"-") {
		t.Fatalf("esperava exatamente 1 header traceparent preservando trace_id=%q em /auth/providers, obtido %v", incomingTraceID, vals)
	}
	if vals := authRec.Result().Header.Values("x-correlation-id"); len(vals) != 1 || vals[0] != incomingCorr {
		t.Fatalf("esperava exatamente 1 header x-correlation-id=%q em /auth/providers, obtido %v", incomingCorr, vals)
	}

	// 2. Rota /api/* atravessando o proxy reverso
	apiReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil)
	apiReq.AddCookie(&http.Cookie{Name: SessionCookieName, Value: "sess-1"})
	apiReq.Header.Set(HeaderCorrelationID, incomingCorr)
	apiReq.Header.Set("traceparent", incomingTP)
	apiRec := httptest.NewRecorder()
	router.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 em /api/v1/workspaces, obtido %d", apiRec.Code)
	}
	if vals := apiRec.Result().Header.Values("traceparent"); len(vals) != 1 || !strings.HasPrefix(vals[0], "00-"+incomingTraceID+"-") {
		t.Fatalf("esperava exatamente 1 header traceparent preservando trace_id=%q em /api/v1/workspaces, obtido %v", incomingTraceID, vals)
	}
	if vals := apiRec.Result().Header.Values("x-correlation-id"); len(vals) != 1 || vals[0] != incomingCorr {
		t.Fatalf("esperava exatamente 1 header x-correlation-id=%q em /api/v1/workspaces, obtido %v", incomingCorr, vals)
	}

	// 3. Respostas geradas diretamente pelo gateway (/health e 401) mantêm emissão única normal
	healthRec := httptest.NewRecorder()
	router.ServeHTTP(healthRec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if vals := healthRec.Result().Header.Values("traceparent"); len(vals) != 1 {
		t.Fatalf("esperava 1 traceparent em /health, obtido %v", vals)
	}
	if vals := healthRec.Result().Header.Values("x-correlation-id"); len(vals) != 1 {
		t.Fatalf("esperava 1 x-correlation-id em /health, obtido %v", vals)
	}

	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, httptest.NewRequest(http.MethodGet, "/api/v1/workspaces", nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem sessão, obtido %d", unauthRec.Code)
	}
	if vals := unauthRec.Result().Header.Values("traceparent"); len(vals) != 1 {
		t.Fatalf("esperava 1 traceparent em 401, obtido %v", vals)
	}
	if vals := unauthRec.Result().Header.Values("x-correlation-id"); len(vals) != 1 {
		t.Fatalf("esperava 1 x-correlation-id em 401, obtido %v", vals)
	}
}
