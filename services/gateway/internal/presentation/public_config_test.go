package presentation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/gateway/internal/infrastructure"
)

func TestPublicConfig_ZeroSecretsAndWhitelist(t *testing.T) {
	// Injeta segredos reais no ambiente para garantir que NUNCA vazam no JSON público.
	t.Setenv("DATABASE_URL", "postgres://user:super_secret_db_pw@postgres:5432/osknow")
	t.Setenv("SESSION_SECRET", "ultra_secret_session_key_123")
	t.Setenv("LLDAP_BIND_PASSWORD", "lldap_secret_bind_pw")
	t.Setenv("WEBHOOK_SECRET_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("GOOGLE_CLIENT_SECRET", "google_secret_xyz")

	t.Setenv("APP_NAME", "MinhaBase")
	t.Setenv("APP_TAGLINE", "Conhecimento Corporativo")
	t.Setenv("APP_LOGO_LIGHT_URL", "https://cdn.minhabase.local/logo-light.svg")
	t.Setenv("APP_LOGO_DARK_URL", "https://cdn.minhabase.local/logo-dark.svg")
	t.Setenv("APP_FAVICON_URL", "https://cdn.minhabase.local/favicon.ico")
	t.Setenv("APP_SUPPORT_URL", "https://suporte.minhabase.local")
	t.Setenv("CORPORATE_AUTH_LABEL", "SSO Corporativo")
	t.Setenv("LOCAL_AUTH_ENABLED", "true")
	t.Setenv("LOCAL_REGISTRATION_ENABLED", "false")
	t.Setenv("GOOGLE_AUTH_ENABLED", "false")
	t.Setenv("LLDAP_ENABLED", "true")
	t.Setenv("DEFAULT_WORKSPACE_MAX_DOCUMENTS", "250")
	t.Setenv("DEFAULT_THEME", "dark")
	t.Setenv("DEFAULT_LOCALE", "en-US")
	t.Setenv("TRASH_RETENTION_DAYS", "45")
	t.Setenv("AUDIT_RETENTION_DAYS", "180")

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

	req := httptest.NewRequest(http.MethodGet, "/api/v1/config/public", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK sem autenticação, obtido %d: %s", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age=30") {
		t.Errorf("esperava Cache-Control public, max-age=30, obtido %q", cc)
	}

	rawBody := rec.Body.String()
	forbiddenSubstrings := []string{
		"super_secret_db_pw",
		"ultra_secret_session_key_123",
		"lldap_secret_bind_pw",
		"0123456789abcdef0123456789abcdef",
		"google_secret_xyz",
		"password",
		"secret",
		"token",
		"database",
	}
	lowerBody := strings.ToLower(rawBody)
	for _, forbidden := range forbiddenSubstrings {
		if strings.Contains(lowerBody, forbidden) {
			t.Fatalf("vazamento detectado em /api/v1/config/public (%q): %s", forbidden, rawBody)
		}
	}

	var parsed PublicConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if parsed.AppName != "MinhaBase" {
		t.Errorf("app_name inesperado: %q", parsed.AppName)
	}
	if parsed.CorporateAuthLabel != "SSO Corporativo" {
		t.Errorf("corporate_auth_label inesperado: %q", parsed.CorporateAuthLabel)
	}
	if parsed.Auth.LocalRegistrationEnabled {
		t.Errorf("esperava local_registration_enabled=false")
	}
	if !parsed.Auth.LLDAPEnabled {
		t.Errorf("esperava lldap_enabled=true")
	}
	if parsed.Defaults.WorkspaceMaxDocuments != 250 || parsed.Defaults.MaxDocuments != 250 {
		t.Errorf("esperava max_documents=250, obtido %+v", parsed.Defaults)
	}
	if parsed.Defaults.Theme != "dark" || parsed.Defaults.Locale != "en-US" {
		t.Errorf("tema/locale inesperados: %+v", parsed.Defaults)
	}
	if parsed.Retention.TrashDays != 45 || parsed.Retention.AuditDays != 180 {
		t.Errorf("retenção inesperada: %+v", parsed.Retention)
	}
}

func TestPublicConfig_SanitizesUnsafeAssetURL(t *testing.T) {
	t.Setenv("APP_LOGO_LIGHT_URL", "javascript:alert(1)")
	t.Setenv("APP_SUPPORT_URL", "data:text/html,<script>alert(1)</script>")

	cfg := LoadPublicConfigFromEnv()
	if cfg.LogoLightURL != "" {
		t.Errorf("esperava URL javascript: sanitizada, obtido %q", cfg.LogoLightURL)
	}
	if cfg.SupportURL != "" {
		t.Errorf("esperava URL data: sanitizada, obtido %q", cfg.SupportURL)
	}
	if cfg.CorporateAuthLabel != "Conta Corporativa" {
		t.Errorf("esperava default Conta Corporativa, obtido %q", cfg.CorporateAuthLabel)
	}
}
