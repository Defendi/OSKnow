package presentation

import (
	"encoding/json"
	"net/http"
	"os"
	"strconv"
	"strings"
)

// PublicAuthConfig expõe exclusivamente flags booleanas de provedores de autenticação.
type PublicAuthConfig struct {
	LocalEnabled             bool `json:"local_enabled"`
	LocalRegistrationEnabled bool `json:"local_registration_enabled"`
	GoogleEnabled            bool `json:"google_enabled"`
	LLDAPEnabled             bool `json:"lldap_enabled"`
}

// PublicDefaultsConfig expõe valores padrão seguros para interface e limites.
type PublicDefaultsConfig struct {
	WorkspaceMaxDocuments int    `json:"workspace_max_documents"`
	MaxDocuments          int    `json:"max_documents"`
	MaxImportFileBytes    int64  `json:"max_import_file_bytes"`
	Theme                 string `json:"theme"`
	Locale                string `json:"locale"`
	TrashRetentionDays    int    `json:"trash_retention_days"`
	AuditRetentionDays    int    `json:"audit_retention_days"`
}

// PublicRetentionConfig expõe janelas de retenção configuradas na instância.
type PublicRetentionConfig struct {
	TrashDays int `json:"trash_days"`
	AuditDays int `json:"audit_days"`
}

// PublicConfig representa a whitelist estrita retornada por GET /api/v1/config/public.
// Jamais deve conter senhas, chaves, tokens, strings de conexão ou credenciais internas.
type PublicConfig struct {
	AppName            string                `json:"app_name"`
	AppTagline         string                `json:"app_tagline"`
	LogoLightURL       string                `json:"logo_light_url"`
	LogoDarkURL        string                `json:"logo_dark_url"`
	FaviconURL         string                `json:"favicon_url"`
	SupportURL         string                `json:"support_url"`
	CorporateAuthLabel string                `json:"corporate_auth_label"`
	Auth               PublicAuthConfig      `json:"auth"`
	Defaults           PublicDefaultsConfig  `json:"defaults"`
	Retention          PublicRetentionConfig `json:"retention"`
}

// LoadPublicConfigFromEnv constrói a configuração pública exclusivamente a partir da whitelist de variáveis de ambiente.
func LoadPublicConfigFromEnv() PublicConfig {
	appName := envOrDefault("APP_NAME", "OSKnow")
	appTagline := envOrDefault("APP_TAGLINE", "Open Source Knowledge Platform")
	logoLight := sanitizePublicAssetURL(os.Getenv("APP_LOGO_LIGHT_URL"))
	logoDark := sanitizePublicAssetURL(os.Getenv("APP_LOGO_DARK_URL"))
	favicon := sanitizePublicAssetURL(os.Getenv("APP_FAVICON_URL"))
	if favicon == "" {
		favicon = "/favicon.svg"
	}
	supportURL := sanitizePublicAssetURL(os.Getenv("APP_SUPPORT_URL"))
	corporateLabel := envOrDefault("CORPORATE_AUTH_LABEL", "Conta Corporativa")

	localEnabled := parseBoolEnv("LOCAL_AUTH_ENABLED", true)
	localRegEnabled := parseBoolEnv("LOCAL_REGISTRATION_ENABLED", true)
	googleDefault := strings.TrimSpace(os.Getenv("GOOGLE_CLIENT_ID")) != ""
	googleEnabled := parseBoolEnv("GOOGLE_AUTH_ENABLED", googleDefault)
	lldapDefault := strings.TrimSpace(os.Getenv("LLDAP_URL")) != ""
	lldapEnabled := parseBoolEnv("LLDAP_ENABLED", lldapDefault)

	maxDocs := parseIntEnvDefault("DEFAULT_WORKSPACE_MAX_DOCUMENTS", 100)
	maxImportBytes := parseInt64EnvDefault("MAX_IMPORT_FILE_BYTES", 10*1024*1024)
	theme := strings.ToLower(strings.TrimSpace(os.Getenv("DEFAULT_THEME")))
	if theme != "dark" && theme != "light" {
		theme = "light"
	}
	locale := envOrDefault("DEFAULT_LOCALE", "pt-BR")
	trashDays := parseIntEnvDefault("TRASH_RETENTION_DAYS", 30)
	auditDays := parseIntEnvDefault("AUDIT_RETENTION_DAYS", 90)

	return PublicConfig{
		AppName:            appName,
		AppTagline:         appTagline,
		LogoLightURL:       logoLight,
		LogoDarkURL:        logoDark,
		FaviconURL:         favicon,
		SupportURL:         supportURL,
		CorporateAuthLabel: corporateLabel,
		Auth: PublicAuthConfig{
			LocalEnabled:             localEnabled,
			LocalRegistrationEnabled: localRegEnabled,
			GoogleEnabled:            googleEnabled,
			LLDAPEnabled:             lldapEnabled,
		},
		Defaults: PublicDefaultsConfig{
			WorkspaceMaxDocuments: maxDocs,
			MaxDocuments:          maxDocs,
			MaxImportFileBytes:    maxImportBytes,
			Theme:                 theme,
			Locale:                locale,
			TrashRetentionDays:    trashDays,
			AuditRetentionDays:    auditDays,
		},
		Retention: PublicRetentionConfig{
			TrashDays: trashDays,
			AuditDays: auditDays,
		},
	}
}

// NewPublicConfigHandler expõe GET /api/v1/config/public sem exigir autenticação.
func NewPublicConfigHandler(loader func() PublicConfig) http.HandlerFunc {
	if loader == nil {
		loader = LoadPublicConfigFromEnv
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeJSONError(w, http.StatusMethodNotAllowed, "método não permitido")
			return
		}
		cfg := loader()
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "public, max-age=30")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodHead {
			return
		}
		_ = json.NewEncoder(w).Encode(cfg)
	}
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseBoolEnv(key string, fallback bool) bool {
	raw := strings.TrimSpace(strings.ToLower(os.Getenv(key)))
	switch raw {
	case "true", "1", "yes", "on":
		return true
	case "false", "0", "no", "off":
		return false
	default:
		return fallback
	}
}

func parseIntEnvDefault(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func parseInt64EnvDefault(key string, fallback int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 {
		return fallback
	}
	return v
}

func sanitizePublicAssetURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "http://") || strings.HasPrefix(trimmed, "/") {
		if strings.ContainsAny(trimmed, "\r\n\t \"'<>") {
			return ""
		}
		return trimmed
	}
	return ""
}
