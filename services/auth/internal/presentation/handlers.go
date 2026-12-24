package presentation

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

const (
	sessionCookieName    = "osknow_session"
	oauthStateCookieName = "osknow_oauth_state"
	maxJSONBodyBytes     = 1 << 20 // 1 MiB
)

// AuthUseCases define a interface de casos de uso consumida pelos handlers HTTP.
type AuthUseCases interface {
	Register(ctx context.Context, input application.RegisterInput) (*domain.AuthResult, error)
	Login(ctx context.Context, input application.LoginInput) (*domain.AuthResult, error)
	LoginLLDAP(ctx context.Context, input application.LLDAPLoginInput) (*domain.AuthResult, error)
	ProvidersStatus() domain.AuthProvidersStatus
	Logout(ctx context.Context, rawToken string) error
	GetSession(ctx context.Context, rawToken string) (*domain.SessionInfo, error)
	StartGoogleLogin(returnTo string) (authURL string, stateCookieValue string, expiresAt time.Time, err error)
	CompleteGoogleLogin(ctx context.Context, queryState, cookieValue, code, oauthError, userAgent, ipAddress string) (*domain.AuthResult, string, error)
}

// AuthHandler expõe os endpoints HTTP de autenticação local e sessão.
type AuthHandler struct {
	service        AuthUseCases
	profileHandler *ProfileHandler
	cookieSecure   bool
	logger         *slog.Logger
	auditPub       audit.Publisher
}

// NewAuthHandler instancia o handler HTTP de autenticação.
func NewAuthHandler(service AuthUseCases, cookieSecure bool, logger *slog.Logger) *AuthHandler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &AuthHandler{
		service:      service,
		cookieSecure: cookieSecure,
		logger:       logger,
		auditPub:     audit.NoopPublisher{},
	}
}

// WithAuditPublisher configura o publicador assíncrono de eventos de auditoria.
func (h *AuthHandler) WithAuditPublisher(pub audit.Publisher) *AuthHandler {
	if pub != nil {
		h.auditPub = pub
	}
	return h
}

// WithProfileHandler associa o handler de perfil pessoal (/api/v1/me*) ao roteamento de autenticação.
func (h *AuthHandler) WithProfileHandler(ph *ProfileHandler) *AuthHandler {
	h.profileHandler = ph
	return h
}

// ProfileHandler retorna o handler de perfil pessoal associado, se configurado.
func (h *AuthHandler) ProfileHandler() *ProfileHandler {
	return h.profileHandler
}

type registerRequest struct {
	Email    string `json:"email"`
	Name     string `json:"name"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type lldapLoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type authResponse struct {
	User      domain.User      `json:"user"`
	Workspace domain.Workspace `json:"workspace"`
}

type errorResponse struct {
	Error string `json:"error"`
}

// Register processa POST /auth/register.
func (h *AuthHandler) Register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}

	var req registerRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	result, err := h.service.Register(r.Context(), application.RegisterInput{
		Email:     req.Email,
		Name:      req.Name,
		Password:  req.Password,
		UserAgent: r.UserAgent(),
		IPAddress: extractClientIP(r),
	})
	if err != nil {
		h.handleAuthError(w, err, "register")
		return
	}

	h.setSessionCookie(w, result.RawToken, result.ExpiresAt)
	h.logger.Info("user_registered", "user_id", result.User.ID, "workspace_id", result.Workspace.ID)
	h.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:   result.Workspace.ID,
		ActorType:     audit.ActorHuman,
		ActorID:       result.User.ID,
		ResourceType:  "session",
		Action:        "auth.register",
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
	})

	writeJSON(w, http.StatusCreated, authResponse{
		User:      result.User,
		Workspace: result.Workspace,
	})
}

// Login processa POST /auth/login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}

	var req loginRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	result, err := h.service.Login(r.Context(), application.LoginInput{
		Email:     req.Email,
		Password:  req.Password,
		UserAgent: r.UserAgent(),
		IPAddress: extractClientIP(r),
	})
	if err != nil {
		h.handleAuthError(w, err, "login")
		return
	}

	h.setSessionCookie(w, result.RawToken, result.ExpiresAt)
	h.logger.Info("login_succeeded", "user_id", result.User.ID, "workspace_id", result.Workspace.ID)
	h.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:   result.Workspace.ID,
		ActorType:     audit.ActorHuman,
		ActorID:       result.User.ID,
		ResourceType:  "session",
		Action:        "auth.login_local",
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
	})

	writeJSON(w, http.StatusOK, authResponse{
		User:      result.User,
		Workspace: result.Workspace,
	})
}

// Providers processa GET /auth/providers informando quais provedores de login estão habilitados.
func (h *AuthHandler) Providers(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}
	writeJSON(w, http.StatusOK, h.service.ProvidersStatus())
}

// LLDAPLogin processa POST /auth/lldap/login autenticando via diretório LLDAP (2-step bind + JIT).
func (h *AuthHandler) LLDAPLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}

	var req lldapLoginRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	result, err := h.service.LoginLLDAP(r.Context(), application.LLDAPLoginInput{
		Username:  req.Username,
		Password:  req.Password,
		UserAgent: r.UserAgent(),
		IPAddress: extractClientIP(r),
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInput):
			writeError(w, http.StatusBadRequest, "usuário e senha são obrigatórios")
		case errors.Is(err, domain.ErrInvalidCredentials):
			h.logger.Warn("lldap_login_failed")
			writeError(w, http.StatusUnauthorized, "Usuário ou senha inválidos")
		case errors.Is(err, domain.ErrAccountInactive):
			h.logger.Warn("lldap_login_account_inactive")
			writeError(w, http.StatusForbidden, "Conta desativada pelo administrador")
		case errors.Is(err, domain.ErrLLDAPDisabled):
			writeError(w, http.StatusForbidden, "Autenticação LLDAP não habilitada")
		case errors.Is(err, domain.ErrLLDAPUnavailable):
			h.logger.Error("lldap_unavailable")
			writeError(w, http.StatusServiceUnavailable, "Diretório LLDAP temporariamente indisponível")
		default:
			h.logger.Error("lldap_login_internal_error", "error", err)
			writeError(w, http.StatusInternalServerError, "erro interno de autenticação")
		}
		return
	}

	h.setSessionCookie(w, result.RawToken, result.ExpiresAt)
	h.logger.Info(
		"lldap_login_succeeded",
		"user_id", result.User.ID,
		"workspace_id", result.Workspace.ID,
		"platform_role", result.User.PlatformRole,
	)
	h.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:   result.Workspace.ID,
		ActorType:     audit.ActorHuman,
		ActorID:       result.User.ID,
		ResourceType:  "session",
		Action:        "auth.login_lldap",
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
		Metadata: map[string]any{
			"provider":      "lldap",
			"platform_role": result.User.PlatformRole,
		},
	})

	writeJSON(w, http.StatusOK, authResponse{
		User:      result.User,
		Workspace: result.Workspace,
	})
}

// Logout processa POST /auth/logout.
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}

	rawToken := readSessionCookie(r)
	if err := h.service.Logout(r.Context(), rawToken); err != nil {
		h.logger.Error("logout_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "erro interno ao encerrar sessão")
		return
	}

	h.clearSessionCookie(w)
	h.logger.Info("logout_succeeded")
	writeJSON(w, http.StatusOK, map[string]string{"status": "logged_out"})
}

// Me processa GET /auth/me e GET /auth/session.
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}

	rawToken := readSessionCookie(r)
	info, err := h.service.GetSession(r.Context(), rawToken)
	if err != nil {
		if errors.Is(err, domain.ErrUnauthorized) {
			writeError(w, http.StatusUnauthorized, "sessão inválida ou expirada")
			return
		}
		h.logger.Error("session_lookup_failed", "error", err)
		writeError(w, http.StatusInternalServerError, "erro interno ao validar sessão")
		return
	}

	writeJSON(w, http.StatusOK, info)
}

// GoogleLogin processa GET /auth/google/login iniciando o fluxo OAuth 2.0 / OIDC.
func (h *AuthHandler) GoogleLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}

	returnTo := r.URL.Query().Get("return_to")
	if returnTo == "" {
		returnTo = r.URL.Query().Get("redirect_to")
	}

	authURL, stateCookie, expiresAt, err := h.service.StartGoogleLogin(returnTo)
	if err != nil {
		if errors.Is(err, domain.ErrGoogleAuthDisabled) {
			writeError(w, http.StatusForbidden, "autenticação Google desabilitada")
			return
		}
		h.logger.Error("oauth_start_failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "autenticação Google indisponível")
		return
	}

	h.setOAuthStateCookie(w, stateCookie, expiresAt)
	http.Redirect(w, r, authURL, http.StatusFound)
}

// GoogleCallback processa GET /auth/google/callback validando state, email_verified=true e emitindo sessão.
func (h *AuthHandler) GoogleCallback(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "método não permitido")
		return
	}

	q := r.URL.Query()
	stateCookie := readCookieValue(r, oauthStateCookieName)
	h.clearOAuthStateCookie(w)

	result, returnTo, err := h.service.CompleteGoogleLogin(
		r.Context(),
		q.Get("state"),
		stateCookie,
		q.Get("code"),
		q.Get("error"),
		r.UserAgent(),
		extractClientIP(r),
	)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrGoogleAuthDisabled):
			writeError(w, http.StatusForbidden, "autenticação Google desabilitada")
		case errors.Is(err, domain.ErrOAuthCancelled):
			h.logger.Warn("oauth_cancelled")
			writeError(w, http.StatusUnauthorized, "autenticação Google cancelada ou negada")
		case errors.Is(err, domain.ErrOAuthStateInvalid):
			h.logger.Warn("oauth_state_invalid")
			writeError(w, http.StatusBadRequest, "estado OAuth inválido ou expirado")
		case errors.Is(err, domain.ErrEmailNotVerified):
			h.logger.Warn("oauth_email_not_verified")
			writeError(w, http.StatusForbidden, "conta Google sem e-mail verificado")
		case errors.Is(err, domain.ErrAccountInactive):
			h.logger.Warn("oauth_account_inactive")
			writeError(w, http.StatusForbidden, "Conta desativada pelo administrador")
		case errors.Is(err, domain.ErrInvalidCredentials):
			writeError(w, http.StatusUnauthorized, "credenciais inválidas")
		case errors.Is(err, domain.ErrOAuthExchangeFailed):
			h.logger.Error("oauth_exchange_failed", "error", err)
			writeError(w, http.StatusBadGateway, "falha ao validar autenticação com provedor Google")
		default:
			h.logger.Error("oauth_callback_internal_error", "error", err)
			writeError(w, http.StatusInternalServerError, "erro interno de autenticação")
		}
		return
	}

	h.setSessionCookie(w, result.RawToken, result.ExpiresAt)
	h.logger.Info("oauth_login_succeeded", "user_id", result.User.ID, "workspace_id", result.Workspace.ID, "provider", "google")
	h.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:   result.Workspace.ID,
		ActorType:     audit.ActorHuman,
		ActorID:       result.User.ID,
		ResourceType:  "session",
		Action:        "auth.login_google",
		Outcome:       audit.OutcomeSuccess,
		CorrelationID: r.Header.Get("X-Correlation-ID"),
		Metadata:      map[string]any{"provider": "google"},
	})
	http.Redirect(w, r, returnTo, http.StatusFound)
}

func (h *AuthHandler) handleAuthError(w http.ResponseWriter, err error, operation string) {
	var rateErr *domain.RateLimitError
	if errors.As(err, &rateErr) {
		retrySeconds := int(math.Ceil(rateErr.RetryAfter.Seconds()))
		if retrySeconds < 1 {
			retrySeconds = 1
		}
		w.Header().Set("Retry-After", strconv.Itoa(retrySeconds))
		h.logger.Warn("login_rate_limited", "operation", operation, "retry_after_s", retrySeconds)
		writeError(w, http.StatusTooManyRequests, "muitas tentativas de login; tente novamente mais tarde")
		return
	}

	switch {
	case errors.Is(err, domain.ErrLocalAuthDisabled):
		writeError(w, http.StatusForbidden, "autenticação local desabilitada")
	case errors.Is(err, domain.ErrLocalRegistrationDisabled):
		writeError(w, http.StatusForbidden, "cadastro local desabilitado")
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrEmailAlreadyExists):
		writeError(w, http.StatusConflict, "e-mail já cadastrado")
	case errors.Is(err, domain.ErrAccountInactive):
		h.logger.Warn("login_account_inactive", "operation", operation)
		writeError(w, http.StatusForbidden, "Conta desativada pelo administrador")
	case errors.Is(err, domain.ErrInvalidCredentials):
		h.logger.Warn("login_failed", "operation", operation)
		writeError(w, http.StatusUnauthorized, "credenciais inválidas")
	default:
		h.logger.Error("auth_internal_error", "operation", operation, "error", err)
		writeError(w, http.StatusInternalServerError, "erro interno de autenticação")
	}
}

func (h *AuthHandler) setSessionCookie(w http.ResponseWriter, rawToken string, expiresAt time.Time) {
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/",
		Expires:  expiresAt.UTC(),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *AuthHandler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *AuthHandler) setOAuthStateCookie(w http.ResponseWriter, value string, expiresAt time.Time) {
	maxAge := int(time.Until(expiresAt).Seconds())
	if maxAge < 0 {
		maxAge = 0
	}
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    value,
		Path:     "/auth",
		Expires:  expiresAt.UTC(),
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *AuthHandler) clearOAuthStateCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     oauthStateCookieName,
		Value:    "",
		Path:     "/auth",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   h.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func readSessionCookie(r *http.Request) string {
	return readCookieValue(r, sessionCookieName)
}

func readCookieValue(r *http.Request, name string) string {
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(cookie.Value)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	return decodeJSONBodyWithLimit(w, r, dst, maxJSONBodyBytes)
}

func decodeJSONBodyWithLimit(w http.ResponseWriter, r *http.Request, dst any, maxBytes int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("corpo JSON contém dados extras")
	}
	return nil
}

func extractClientIP(r *http.Request) string {
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}
