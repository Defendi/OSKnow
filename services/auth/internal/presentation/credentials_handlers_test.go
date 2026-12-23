package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/auth/internal/application"
	"github.com/osknow/osknow/services/auth/internal/domain"
)

type stubCredentialsUseCases struct {
	createAPIKeyFn   func(ctx context.Context, input application.CreateAPIKeyInput) (*domain.APIKeyCreated, error)
	listAPIKeysFn    func(ctx context.Context, workspaceID, userID string) ([]domain.APIKey, error)
	rotateAPIKeyFn   func(ctx context.Context, workspaceID, userID, keyID string) (*domain.APIKeyCreated, error)
	revokeAPIKeyFn   func(ctx context.Context, workspaceID, userID, keyID string) error
	validateAPIKeyFn func(ctx context.Context, rawToken string) (*domain.APIKeyValidation, error)

	createMCPFn   func(ctx context.Context, input application.CreateMCPTokenInput) (*domain.MCPTokenCreated, error)
	listMCPFn     func(ctx context.Context, workspaceID, userID string) ([]domain.MCPToken, error)
	rotateMCPFn   func(ctx context.Context, workspaceID, userID, tokenID string) (*domain.MCPTokenCreated, error)
	revokeMCPFn   func(ctx context.Context, workspaceID, userID, tokenID string) error
	validateMCPFn func(ctx context.Context, rawToken string) (*domain.MCPTokenValidation, error)
}

func (s *stubCredentialsUseCases) CreateAPIKey(ctx context.Context, input application.CreateAPIKeyInput) (*domain.APIKeyCreated, error) {
	return s.createAPIKeyFn(ctx, input)
}
func (s *stubCredentialsUseCases) ListAPIKeys(ctx context.Context, workspaceID, userID string) ([]domain.APIKey, error) {
	return s.listAPIKeysFn(ctx, workspaceID, userID)
}
func (s *stubCredentialsUseCases) RotateAPIKey(ctx context.Context, workspaceID, userID, keyID string) (*domain.APIKeyCreated, error) {
	return s.rotateAPIKeyFn(ctx, workspaceID, userID, keyID)
}
func (s *stubCredentialsUseCases) RevokeAPIKey(ctx context.Context, workspaceID, userID, keyID string) error {
	return s.revokeAPIKeyFn(ctx, workspaceID, userID, keyID)
}
func (s *stubCredentialsUseCases) ValidateAPIKey(ctx context.Context, rawToken string) (*domain.APIKeyValidation, error) {
	return s.validateAPIKeyFn(ctx, rawToken)
}
func (s *stubCredentialsUseCases) CreateMCPToken(ctx context.Context, input application.CreateMCPTokenInput) (*domain.MCPTokenCreated, error) {
	return s.createMCPFn(ctx, input)
}
func (s *stubCredentialsUseCases) ListMCPTokens(ctx context.Context, workspaceID, userID string) ([]domain.MCPToken, error) {
	return s.listMCPFn(ctx, workspaceID, userID)
}
func (s *stubCredentialsUseCases) RotateMCPToken(ctx context.Context, workspaceID, userID, tokenID string) (*domain.MCPTokenCreated, error) {
	return s.rotateMCPFn(ctx, workspaceID, userID, tokenID)
}
func (s *stubCredentialsUseCases) RevokeMCPToken(ctx context.Context, workspaceID, userID, tokenID string) error {
	return s.revokeMCPFn(ctx, workspaceID, userID, tokenID)
}
func (s *stubCredentialsUseCases) ValidateMCPToken(ctx context.Context, rawToken string) (*domain.MCPTokenValidation, error) {
	return s.validateMCPFn(ctx, rawToken)
}

func TestCredentialsHandlers_RoutesAndChannelRejection(t *testing.T) {
	stub := &stubCredentialsUseCases{
		createAPIKeyFn: func(_ context.Context, input application.CreateAPIKeyInput) (*domain.APIKeyCreated, error) {
			return &domain.APIKeyCreated{
				APIKey: domain.APIKey{ID: "ak-1", WorkspaceID: input.WorkspaceID, Name: input.Name, KeyPrefix: "osk_live_1234567"},
				Secret: "osk_live_1234567890secret",
			}, nil
		},
		listAPIKeysFn: func(_ context.Context, workspaceID, _ string) ([]domain.APIKey, error) {
			return []domain.APIKey{{ID: "ak-1", WorkspaceID: workspaceID, KeyPrefix: "osk_live_1234567"}}, nil
		},
		validateAPIKeyFn: func(_ context.Context, rawToken string) (*domain.APIKeyValidation, error) {
			if rawToken == "osk_mcp_wrong" {
				return nil, domain.ErrChannelMismatch
			}
			return &domain.APIKeyValidation{Valid: true, KeyID: "ak-1", WorkspaceID: "ws-1"}, nil
		},
		validateMCPFn: func(_ context.Context, rawToken string) (*domain.MCPTokenValidation, error) {
			if rawToken == "osk_live_wrong" {
				return nil, domain.ErrChannelMismatch
			}
			return &domain.MCPTokenValidation{Valid: true, TokenID: "mcp-1", WorkspaceID: "ws-1", ReadOnly: true}, nil
		},
	}

	router := NewRouter(nil, nil, NewCredentialsHandler(stub, nil))

	// Sem X-User-ID -> 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/api-keys", nil)
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem X-User-ID, obteve %d", unauthRec.Code)
	}

	// POST /api/v1/workspaces/ws-1/api-keys -> 201 com segredo único
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/ws-1/api-keys", bytes.NewBufferString(`{"name":"CI"}`))
	createReq.Header.Set("X-User-ID", "user-1")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("esperava 201, obteve %d (%s)", createRec.Code, createRec.Body.String())
	}
	var createdResp domain.APIKeyCreated
	if err := json.Unmarshal(createRec.Body.Bytes(), &createdResp); err != nil || createdResp.Secret == "" {
		t.Fatalf("resposta de criação inválida: %s", createRec.Body.String())
	}

	// POST /internal/api-keys/validate com token MCP -> 403
	valReq := httptest.NewRequest(http.MethodPost, "/internal/api-keys/validate", bytes.NewBufferString(`{"token":"osk_mcp_wrong"}`))
	valRec := httptest.NewRecorder()
	router.ServeHTTP(valRec, valReq)
	if valRec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para canal cruzado, obteve %d", valRec.Code)
	}

	// POST /internal/mcp-tokens/validate com API Key -> 403
	valMCPReq := httptest.NewRequest(http.MethodPost, "/internal/mcp-tokens/validate", bytes.NewBufferString(`{"token":"osk_live_wrong"}`))
	valMCPRec := httptest.NewRecorder()
	router.ServeHTTP(valMCPRec, valMCPReq)
	if valMCPRec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para API Key no canal MCP, obteve %d", valMCPRec.Code)
	}
}
