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
)

const (
	sessionCookieName = "osknow_session"
	maxJSONBodyBytes  = 1 << 20 // 1 MiB
)

// AuthUseCases define a interface de casos de uso consumida pelos handlers HTTP.
type AuthUseCases interface {
	Register(ctx context.Context, input application.RegisterInput) (*domain.AuthResult, error)
	Login(ctx context.Context, input application.LoginInput) (*domain.AuthResult, error)
	Logout(ctx context.Context, rawToken string) error
	GetSession(ctx context.Context, rawToken string) (*domain.SessionInfo, error)
}

// AuthHandler expõe os endpoints HTTP de autenticação local e sessão.
type AuthHandler struct {
	service      AuthUseCases
	cookieSecure bool
	logger       *slog.Logger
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
	}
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
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrEmailAlreadyExists):
		writeError(w, http.StatusConflict, "e-mail já cadastrado")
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

func readSessionCookie(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(cookie.Value)
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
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
