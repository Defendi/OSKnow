package presentation

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

// CredentialsUseCases define os casos de uso de API Keys e Tokens MCP para os handlers HTTP.
type CredentialsUseCases interface {
	CreateAPIKey(ctx context.Context, input application.CreateAPIKeyInput) (*domain.APIKeyCreated, error)
	ListAPIKeys(ctx context.Context, workspaceID, userID string) ([]domain.APIKey, error)
	RotateAPIKey(ctx context.Context, workspaceID, userID, keyID string) (*domain.APIKeyCreated, error)
	RevokeAPIKey(ctx context.Context, workspaceID, userID, keyID string) error
	ValidateAPIKey(ctx context.Context, rawToken string) (*domain.APIKeyValidation, error)

	CreateMCPToken(ctx context.Context, input application.CreateMCPTokenInput) (*domain.MCPTokenCreated, error)
	ListMCPTokens(ctx context.Context, workspaceID, userID string) ([]domain.MCPToken, error)
	RotateMCPToken(ctx context.Context, workspaceID, userID, tokenID string) (*domain.MCPTokenCreated, error)
	RevokeMCPToken(ctx context.Context, workspaceID, userID, tokenID string) error
	ValidateMCPToken(ctx context.Context, rawToken string) (*domain.MCPTokenValidation, error)
}

// CredentialsHandler expõe endpoints de gestão e validação de API Keys e Tokens MCP.
type CredentialsHandler struct {
	service  CredentialsUseCases
	logger   *slog.Logger
	auditPub audit.Publisher
}

// NewCredentialsHandler instancia o handler HTTP de credenciais programáticas.
func NewCredentialsHandler(service CredentialsUseCases, logger *slog.Logger) *CredentialsHandler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &CredentialsHandler{
		service:  service,
		logger:   logger,
		auditPub: audit.NoopPublisher{},
	}
}

// WithAuditPublisher configura o publicador assíncrono de eventos de auditoria.
func (h *CredentialsHandler) WithAuditPublisher(pub audit.Publisher) *CredentialsHandler {
	if pub != nil {
		h.auditPub = pub
	}
	return h
}

type createAPIKeyRequest struct {
	Name      string     `json:"name"`
	Scopes    []string   `json:"scopes"`
	ReadOnly  bool       `json:"read_only"`
	ExpiresAt *time.Time `json:"expires_at"`
}

type createMCPTokenRequest struct {
	Name      string                `json:"name"`
	Scopes    domain.MCPTokenScopes `json:"scopes"`
	ReadOnly  *bool                 `json:"read_only"`
	ExpiresAt *time.Time            `json:"expires_at"`
}

type validateTokenRequest struct {
	Token string `json:"token"`
}

// CreateAPIKey processa POST /api/v1/workspaces/{ws}/api-keys.
func (h *CredentialsHandler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}
	wsID := strings.TrimSpace(r.PathValue("ws"))

	var req createAPIKeyRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	created, err := h.service.CreateAPIKey(r.Context(), application.CreateAPIKeyInput{
		WorkspaceID: wsID,
		UserID:      userID,
		Name:        req.Name,
		Scopes:      req.Scopes,
		ReadOnly:    req.ReadOnly,
		ExpiresAt:   req.ExpiresAt,
	})
	if err != nil {
		h.publishCredentialAudit(r, wsID, userID, "", "api_key", "", "api_key.create", err)
		h.handleCredentialError(w, err, "create_api_key")
		return
	}

	h.publishCredentialAudit(r, wsID, userID, created.APIKey.KeyPrefix, "api_key", created.APIKey.ID, "api_key.create", nil)
	h.logger.Info("api_key_created", "workspace_id", wsID, "user_id", userID, "key_id", created.APIKey.ID, "key_prefix", created.APIKey.KeyPrefix)
	writeJSON(w, http.StatusCreated, created)
}

// ListAPIKeys processa GET /api/v1/workspaces/{ws}/api-keys.
func (h *CredentialsHandler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}
	wsID := strings.TrimSpace(r.PathValue("ws"))

	keys, err := h.service.ListAPIKeys(r.Context(), wsID, userID)
	if err != nil {
		h.handleCredentialError(w, err, "list_api_keys")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"api_keys": keys})
}

// RotateAPIKey processa POST /api/v1/workspaces/{ws}/api-keys/{id}/rotate.
func (h *CredentialsHandler) RotateAPIKey(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}
	wsID := strings.TrimSpace(r.PathValue("ws"))
	keyID := strings.TrimSpace(r.PathValue("id"))

	rotated, err := h.service.RotateAPIKey(r.Context(), wsID, userID, keyID)
	if err != nil {
		h.publishCredentialAudit(r, wsID, userID, "", "api_key", keyID, "api_key.rotate", err)
		h.handleCredentialError(w, err, "rotate_api_key")
		return
	}

	h.publishCredentialAudit(r, wsID, userID, rotated.APIKey.KeyPrefix, "api_key", rotated.APIKey.ID, "api_key.rotate", nil)
	h.logger.Info("api_key_rotated", "workspace_id", wsID, "user_id", userID, "previous_key_id", keyID, "new_key_id", rotated.APIKey.ID)
	writeJSON(w, http.StatusOK, rotated)
}

// RevokeAPIKey processa DELETE /api/v1/workspaces/{ws}/api-keys/{id} e POST .../revoke.
func (h *CredentialsHandler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}
	wsID := strings.TrimSpace(r.PathValue("ws"))
	keyID := strings.TrimSpace(r.PathValue("id"))

	if err := h.service.RevokeAPIKey(r.Context(), wsID, userID, keyID); err != nil {
		h.publishCredentialAudit(r, wsID, userID, "", "api_key", keyID, "api_key.revoke", err)
		h.handleCredentialError(w, err, "revoke_api_key")
		return
	}

	h.publishCredentialAudit(r, wsID, userID, "", "api_key", keyID, "api_key.revoke", nil)
	h.logger.Info("api_key_revoked", "workspace_id", wsID, "user_id", userID, "key_id", keyID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

// CreateMCPToken processa POST /api/v1/workspaces/{ws}/mcp-tokens.
func (h *CredentialsHandler) CreateMCPToken(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}
	wsID := strings.TrimSpace(r.PathValue("ws"))

	var req createMCPTokenRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	created, err := h.service.CreateMCPToken(r.Context(), application.CreateMCPTokenInput{
		WorkspaceID: wsID,
		UserID:      userID,
		Name:        req.Name,
		Scopes:      req.Scopes,
		ReadOnly:    req.ReadOnly,
		ExpiresAt:   req.ExpiresAt,
	})
	if err != nil {
		h.publishCredentialAudit(r, wsID, userID, "", "mcp_token", "", "mcp_token.create", err)
		h.handleCredentialError(w, err, "create_mcp_token")
		return
	}

	h.publishCredentialAudit(r, wsID, userID, created.MCPToken.TokenPrefix, "mcp_token", created.MCPToken.ID, "mcp_token.create", nil)
	h.logger.Info("mcp_token_created", "workspace_id", wsID, "user_id", userID, "token_id", created.MCPToken.ID, "token_prefix", created.MCPToken.TokenPrefix)
	writeJSON(w, http.StatusCreated, created)
}

// ListMCPTokens processa GET /api/v1/workspaces/{ws}/mcp-tokens.
func (h *CredentialsHandler) ListMCPTokens(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}
	wsID := strings.TrimSpace(r.PathValue("ws"))

	tokens, err := h.service.ListMCPTokens(r.Context(), wsID, userID)
	if err != nil {
		h.handleCredentialError(w, err, "list_mcp_tokens")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"mcp_tokens": tokens})
}

// RotateMCPToken processa POST /api/v1/workspaces/{ws}/mcp-tokens/{id}/rotate.
func (h *CredentialsHandler) RotateMCPToken(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}
	wsID := strings.TrimSpace(r.PathValue("ws"))
	tokenID := strings.TrimSpace(r.PathValue("id"))

	rotated, err := h.service.RotateMCPToken(r.Context(), wsID, userID, tokenID)
	if err != nil {
		h.publishCredentialAudit(r, wsID, userID, "", "mcp_token", tokenID, "mcp_token.rotate", err)
		h.handleCredentialError(w, err, "rotate_mcp_token")
		return
	}

	h.publishCredentialAudit(r, wsID, userID, rotated.MCPToken.TokenPrefix, "mcp_token", rotated.MCPToken.ID, "mcp_token.rotate", nil)
	h.logger.Info("mcp_token_rotated", "workspace_id", wsID, "user_id", userID, "previous_token_id", tokenID, "new_token_id", rotated.MCPToken.ID)
	writeJSON(w, http.StatusOK, rotated)
}

// RevokeMCPToken processa DELETE /api/v1/workspaces/{ws}/mcp-tokens/{id} e POST .../revoke.
func (h *CredentialsHandler) RevokeMCPToken(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	if userID == "" {
		writeError(w, http.StatusUnauthorized, "usuário não autenticado")
		return
	}
	wsID := strings.TrimSpace(r.PathValue("ws"))
	tokenID := strings.TrimSpace(r.PathValue("id"))

	if err := h.service.RevokeMCPToken(r.Context(), wsID, userID, tokenID); err != nil {
		h.publishCredentialAudit(r, wsID, userID, "", "mcp_token", tokenID, "mcp_token.revoke", err)
		h.handleCredentialError(w, err, "revoke_mcp_token")
		return
	}

	h.publishCredentialAudit(r, wsID, userID, "", "mcp_token", tokenID, "mcp_token.revoke", nil)
	h.logger.Info("mcp_token_revoked", "workspace_id", wsID, "user_id", userID, "token_id", tokenID)
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

// ValidateAPIKey processa POST /internal/api-keys/validate.
func (h *CredentialsHandler) ValidateAPIKey(w http.ResponseWriter, r *http.Request) {
	token, ok := extractTokenFromValidateRequest(w, r)
	if !ok {
		return
	}

	val, err := h.service.ValidateAPIKey(r.Context(), token)
	if err != nil {
		h.handleCredentialError(w, err, "validate_api_key")
		return
	}
	writeJSON(w, http.StatusOK, val)
}

// ValidateMCPToken processa POST /internal/mcp-tokens/validate.
func (h *CredentialsHandler) ValidateMCPToken(w http.ResponseWriter, r *http.Request) {
	token, ok := extractTokenFromValidateRequest(w, r)
	if !ok {
		return
	}

	val, err := h.service.ValidateMCPToken(r.Context(), token)
	if err != nil {
		h.handleCredentialError(w, err, "validate_mcp_token")
		return
	}
	writeJSON(w, http.StatusOK, val)
}

func extractTokenFromValidateRequest(w http.ResponseWriter, r *http.Request) (string, bool) {
	if authz := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authz), "bearer ") {
		if tok := strings.TrimSpace(authz[7:]); tok != "" && r.ContentLength == 0 {
			return tok, true
		}
	}

	var req validateTokenRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return "", false
	}
	return req.Token, true
}

func (h *CredentialsHandler) handleCredentialError(w http.ResponseWriter, err error, operation string) {
	switch {
	case errors.Is(err, domain.ErrInvalidInput):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, "credencial inválida, revogada ou expirada")
	case errors.Is(err, domain.ErrChannelMismatch):
		h.logger.Warn("credential_channel_mismatch", "operation", operation)
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, "permissão insuficiente no workspace")
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "credencial não encontrada")
	default:
		h.logger.Error("credential_internal_error", "operation", operation, "error", err)
		writeError(w, http.StatusInternalServerError, "erro interno de credenciais")
	}
}

func (h *CredentialsHandler) publishCredentialAudit(r *http.Request, workspaceID, userID, prefix, resType, resID, action string, err error) {
	if strings.TrimSpace(workspaceID) == "" {
		return
	}
	outcome := audit.OutcomeSuccess
	if err != nil {
		if errors.Is(err, domain.ErrForbidden) || errors.Is(err, domain.ErrUnauthorized) || errors.Is(err, domain.ErrChannelMismatch) {
			outcome = audit.OutcomeDenied
		} else {
			outcome = audit.OutcomeError
		}
	}
	h.auditPub.Publish(audit.AuditEvent{
		WorkspaceID:      workspaceID,
		ActorType:        audit.ActorHuman,
		ActorID:          userID,
		CredentialPrefix: prefix,
		ResourceType:     resType,
		ResourceID:       resID,
		Action:           action,
		Outcome:          outcome,
		CorrelationID:    r.Header.Get("X-Correlation-ID"),
	})
}
