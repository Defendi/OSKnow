package application

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/auth/internal/domain"
	"github.com/osknow/osknow/services/auth/internal/infrastructure"
)

type memoryCredentialsRepo struct {
	roles     map[string]string
	apiKeys   map[string]*domain.APIKey
	apiByHash map[string]*domain.APIKey
	mcpTokens map[string]*domain.MCPToken
	mcpByHash map[string]*domain.MCPToken
	effective map[string]domain.MCPTokenScopes
	seq       int
}

func newMemoryCredentialsRepo() *memoryCredentialsRepo {
	return &memoryCredentialsRepo{
		roles:     make(map[string]string),
		apiKeys:   make(map[string]*domain.APIKey),
		apiByHash: make(map[string]*domain.APIKey),
		mcpTokens: make(map[string]*domain.MCPToken),
		mcpByHash: make(map[string]*domain.MCPToken),
		effective: make(map[string]domain.MCPTokenScopes),
	}
}

func (m *memoryCredentialsRepo) nextID(prefix string) string {
	m.seq++
	return prefix + "-" + string(rune('0'+m.seq))
}

func (m *memoryCredentialsRepo) GetWorkspaceMemberRole(_ context.Context, workspaceID, userID string) (string, error) {
	return m.roles[workspaceID+":"+userID], nil
}

func (m *memoryCredentialsRepo) CreateAPIKey(_ context.Context, params domain.CreateAPIKeyParams) (*domain.APIKey, error) {
	k := &domain.APIKey{
		ID:              m.nextID("ak"),
		WorkspaceID:     params.WorkspaceID,
		CreatedByUserID: params.CreatedByUserID,
		Name:            params.Name,
		KeyPrefix:       params.KeyPrefix,
		Scopes:          params.Scopes,
		ReadOnly:        params.ReadOnly,
		ExpiresAt:       params.ExpiresAt,
		CreatedAt:       time.Now().UTC(),
	}
	m.apiKeys[k.ID] = k
	m.apiByHash[params.SecretHash] = k
	return k, nil
}

func (m *memoryCredentialsRepo) ListAPIKeys(_ context.Context, workspaceID string) ([]domain.APIKey, error) {
	var out []domain.APIKey
	for _, k := range m.apiKeys {
		if k.WorkspaceID == workspaceID {
			out = append(out, *k)
		}
	}
	return out, nil
}

func (m *memoryCredentialsRepo) RotateAPIKey(_ context.Context, workspaceID, keyID, newPrefix, newHash string, rotatedAt time.Time) (*domain.APIKey, error) {
	old, ok := m.apiKeys[keyID]
	if !ok || old.WorkspaceID != workspaceID || old.RevokedAt != nil {
		return nil, domain.ErrNotFound
	}
	t := rotatedAt
	old.RevokedAt = &t
	return m.CreateAPIKey(context.Background(), domain.CreateAPIKeyParams{
		WorkspaceID:     workspaceID,
		CreatedByUserID: old.CreatedByUserID,
		Name:            old.Name,
		KeyPrefix:       newPrefix,
		SecretHash:      newHash,
		Scopes:          old.Scopes,
		ReadOnly:        old.ReadOnly,
		ExpiresAt:       old.ExpiresAt,
	})
}

func (m *memoryCredentialsRepo) RevokeAPIKey(_ context.Context, workspaceID, keyID string, revokedAt time.Time) error {
	k, ok := m.apiKeys[keyID]
	if !ok || k.WorkspaceID != workspaceID || k.RevokedAt != nil {
		return domain.ErrNotFound
	}
	t := revokedAt
	k.RevokedAt = &t
	return nil
}

func (m *memoryCredentialsRepo) ValidateAPIKey(_ context.Context, secretHash string, now time.Time) (*domain.APIKeyValidation, error) {
	k, ok := m.apiByHash[secretHash]
	if !ok || k.RevokedAt != nil || (k.ExpiresAt != nil && !k.ExpiresAt.After(now)) {
		return nil, nil
	}
	t := now
	k.LastUsedAt = &t
	return &domain.APIKeyValidation{
		Valid:       true,
		KeyID:       k.ID,
		WorkspaceID: k.WorkspaceID,
		Scopes:      k.Scopes,
		ReadOnly:    k.ReadOnly,
	}, nil
}

func (m *memoryCredentialsRepo) CreateMCPToken(_ context.Context, params domain.CreateMCPTokenParams) (*domain.MCPToken, error) {
	tok := &domain.MCPToken{
		ID:          m.nextID("mcp"),
		WorkspaceID: params.WorkspaceID,
		UserID:      params.UserID,
		Name:        params.Name,
		TokenPrefix: params.TokenPrefix,
		Scopes:      params.Scopes,
		ReadOnly:    params.ReadOnly,
		ExpiresAt:   params.ExpiresAt,
		CreatedAt:   time.Now().UTC(),
	}
	m.mcpTokens[tok.ID] = tok
	m.mcpByHash[params.SecretHash] = tok
	return tok, nil
}

func (m *memoryCredentialsRepo) ListMCPTokens(_ context.Context, workspaceID, userID string) ([]domain.MCPToken, error) {
	var out []domain.MCPToken
	for _, tok := range m.mcpTokens {
		if tok.WorkspaceID == workspaceID && tok.UserID == userID {
			out = append(out, *tok)
		}
	}
	return out, nil
}

func (m *memoryCredentialsRepo) RotateMCPToken(_ context.Context, workspaceID, userID, tokenID, newPrefix, newHash string, rotatedAt time.Time) (*domain.MCPToken, error) {
	old, ok := m.mcpTokens[tokenID]
	if !ok || old.WorkspaceID != workspaceID || old.UserID != userID || old.RevokedAt != nil {
		return nil, domain.ErrNotFound
	}
	t := rotatedAt
	old.RevokedAt = &t
	return m.CreateMCPToken(context.Background(), domain.CreateMCPTokenParams{
		WorkspaceID: workspaceID,
		UserID:      userID,
		Name:        old.Name,
		TokenPrefix: newPrefix,
		SecretHash:  newHash,
		Scopes:      old.Scopes,
		ReadOnly:    old.ReadOnly,
		ExpiresAt:   old.ExpiresAt,
	})
}

func (m *memoryCredentialsRepo) RevokeMCPToken(_ context.Context, workspaceID, userID, tokenID string, revokedAt time.Time) error {
	tok, ok := m.mcpTokens[tokenID]
	if !ok || tok.WorkspaceID != workspaceID || tok.UserID != userID || tok.RevokedAt != nil {
		return domain.ErrNotFound
	}
	t := revokedAt
	tok.RevokedAt = &t
	return nil
}

func (m *memoryCredentialsRepo) ValidateMCPToken(_ context.Context, secretHash string, now time.Time) (*domain.MCPTokenValidation, error) {
	tok, ok := m.mcpByHash[secretHash]
	if !ok || tok.RevokedAt != nil || (tok.ExpiresAt != nil && !tok.ExpiresAt.After(now)) {
		return nil, nil
	}
	role := m.roles[tok.WorkspaceID+":"+tok.UserID]
	if role == "" {
		return nil, nil
	}
	t := now
	tok.LastUsedAt = &t
	eff := tok.Scopes
	if custom, exists := m.effective[tok.ID]; exists {
		eff = custom
	}
	return &domain.MCPTokenValidation{
		Valid:           true,
		TokenID:         tok.ID,
		WorkspaceID:     tok.WorkspaceID,
		UserID:          tok.UserID,
		Role:            role,
		ReadOnly:        tok.ReadOnly,
		DeclaredScopes:  tok.Scopes,
		EffectiveScopes: eff,
	}, nil
}

func TestCredentialsService_APIKeyLifecycleAndChannelIsolation(t *testing.T) {
	repo := newMemoryCredentialsRepo()
	repo.roles["ws-1:admin-1"] = "Administrador"
	repo.roles["ws-1:member-1"] = "Membro"

	svc := NewCredentialsService(repo, infrastructure.NewSecureTokenGenerator())
	ctx := context.Background()

	// Membro comum não pode criar API Key
	_, err := svc.CreateAPIKey(ctx, CreateAPIKeyInput{
		WorkspaceID: "ws-1",
		UserID:      "member-1",
		Name:        "Tentativa Membro",
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para Membro, obteve %v", err)
	}

	// Administrador cria API Key -> segredo com prefixo osk_live_
	created, err := svc.CreateAPIKey(ctx, CreateAPIKeyInput{
		WorkspaceID: "ws-1",
		UserID:      "admin-1",
		Name:        "Integração CI",
		Scopes:      []string{"knowledge:read"},
	})
	if err != nil {
		t.Fatalf("falha ao criar API Key: %v", err)
	}
	if !strings.HasPrefix(created.Secret, domain.APIKeyPrefix) {
		t.Fatalf("segredo deveria começar com %q, obteve %q", domain.APIKeyPrefix, created.Secret)
	}
	if created.APIKey.KeyPrefix != created.Secret[:credentialPrefixLen] {
		t.Errorf("prefixo mascarado inesperado: %q", created.APIKey.KeyPrefix)
	}

	// Validação REST funciona e rejeita Token MCP no canal REST
	val, err := svc.ValidateAPIKey(ctx, created.Secret)
	if err != nil || !val.Valid || val.WorkspaceID != "ws-1" {
		t.Fatalf("validação de API Key falhou: val=%+v err=%v", val, err)
	}

	// API Key não pode ser usada no canal MCP
	if _, err := svc.ValidateMCPToken(ctx, created.Secret); !errors.Is(err, domain.ErrChannelMismatch) {
		t.Fatalf("esperava ErrChannelMismatch ao usar API Key no canal MCP, obteve %v", err)
	}

	// Rotação revoga a anterior e gera novo segredo
	rotated, err := svc.RotateAPIKey(ctx, "ws-1", "admin-1", created.APIKey.ID)
	if err != nil {
		t.Fatalf("falha ao rotacionar API Key: %v", err)
	}
	if rotated.Secret == created.Secret {
		t.Fatal("rotação deve gerar novo segredo")
	}
	if _, err := svc.ValidateAPIKey(ctx, created.Secret); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("chave antiga deveria estar revogada, obteve %v", err)
	}
	if val2, err := svc.ValidateAPIKey(ctx, rotated.Secret); err != nil || !val2.Valid {
		t.Fatalf("nova chave deveria ser válida, obteve val=%+v err=%v", val2, err)
	}

	// Revogação
	if err := svc.RevokeAPIKey(ctx, "ws-1", "admin-1", rotated.APIKey.ID); err != nil {
		t.Fatalf("falha ao revogar API Key: %v", err)
	}
	if _, err := svc.ValidateAPIKey(ctx, rotated.Secret); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("chave revogada deveria retornar ErrUnauthorized, obteve %v", err)
	}
}

func TestCredentialsService_MCPTokenDefaultsAndChannelIsolation(t *testing.T) {
	repo := newMemoryCredentialsRepo()
	repo.roles["ws-1:member-1"] = "Membro"

	svc := NewCredentialsService(repo, infrastructure.NewSecureTokenGenerator())
	ctx := context.Background()

	// Criação de Token MCP sem ReadOnly explícito -> default true
	created, err := svc.CreateMCPToken(ctx, CreateMCPTokenInput{
		WorkspaceID: "ws-1",
		UserID:      "member-1",
		Name:        "Agente Leitor",
		Scopes: domain.MCPTokenScopes{
			NotebookIDs: []string{"nb-1"},
		},
	})
	if err != nil {
		t.Fatalf("falha ao criar Token MCP: %v", err)
	}
	if !strings.HasPrefix(created.Secret, domain.MCPTokenPrefix) {
		t.Fatalf("segredo MCP deveria começar com %q", domain.MCPTokenPrefix)
	}
	if !created.MCPToken.ReadOnly {
		t.Fatal("Token MCP deve ser read_only=true por padrão")
	}

	// Token MCP rejeitado no canal REST
	if _, err := svc.ValidateAPIKey(ctx, created.Secret); !errors.Is(err, domain.ErrChannelMismatch) {
		t.Fatalf("esperava ErrChannelMismatch ao usar Token MCP no canal REST, obteve %v", err)
	}

	// Validação no canal MCP funciona
	val, err := svc.ValidateMCPToken(ctx, created.Secret)
	if err != nil || !val.Valid || !val.ReadOnly {
		t.Fatalf("validação MCP falhou: val=%+v err=%v", val, err)
	}

	// Se usuário perde vínculo no workspace, validação falha imediatamente
	delete(repo.roles, "ws-1:member-1")
	if _, err := svc.ValidateMCPToken(ctx, created.Secret); !errors.Is(err, domain.ErrUnauthorized) {
		t.Fatalf("esperava ErrUnauthorized após remoção do membro, obteve %v", err)
	}
}
