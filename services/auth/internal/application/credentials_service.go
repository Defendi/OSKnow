package application

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/osknow/osknow/services/auth/internal/domain"
)

const (
	credentialRandomBytes = 32
	credentialPrefixLen   = 16
	maxCredentialNameLen  = 120
)

// CreateAPIKeyInput agrupa os dados para emissão de uma API Key de Workspace.
type CreateAPIKeyInput struct {
	WorkspaceID string
	UserID      string
	Name        string
	Scopes      []string
	ReadOnly    bool
	ExpiresAt   *time.Time
}

// CreateMCPTokenInput agrupa os dados para emissão de um Token MCP de Usuário/Workspace.
type CreateMCPTokenInput struct {
	WorkspaceID string
	UserID      string
	Name        string
	Scopes      domain.MCPTokenScopes
	ReadOnly    *bool
	ExpiresAt   *time.Time
}

// CredentialsService orquestra gestão e validação segregada de API Keys e Tokens MCP.
type CredentialsService struct {
	repo   domain.CredentialsRepository
	tokens domain.TokenGenerator
	now    func() time.Time
}

// NewCredentialsService cria uma instância de CredentialsService.
func NewCredentialsService(repo domain.CredentialsRepository, tokens domain.TokenGenerator) *CredentialsService {
	return &CredentialsService{
		repo:   repo,
		tokens: tokens,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

// WithClock sobrescreve o relógio para testes determinísticos.
func (s *CredentialsService) WithClock(now func() time.Time) *CredentialsService {
	if now != nil {
		s.now = now
	}
	return s
}

// CreateAPIKey cria uma API Key REST (restrita a Administrador) e retorna o segredo bruto uma única vez.
func (s *CredentialsService) CreateAPIKey(ctx context.Context, input CreateAPIKeyInput) (*domain.APIKeyCreated, error) {
	if err := s.requireWorkspaceAdmin(ctx, input.WorkspaceID, input.UserID); err != nil {
		return nil, err
	}

	name, err := validateCredentialName(input.Name)
	if err != nil {
		return nil, err
	}
	if err := s.validateExpiresAt(input.ExpiresAt); err != nil {
		return nil, err
	}

	secret, prefix, hash, err := s.generatePrefixedSecret(domain.APIKeyPrefix)
	if err != nil {
		return nil, err
	}

	key, err := s.repo.CreateAPIKey(ctx, domain.CreateAPIKeyParams{
		WorkspaceID:     strings.TrimSpace(input.WorkspaceID),
		CreatedByUserID: strings.TrimSpace(input.UserID),
		Name:            name,
		KeyPrefix:       prefix,
		SecretHash:      hash,
		Scopes:          sanitizeStringSlice(input.Scopes),
		ReadOnly:        input.ReadOnly,
		ExpiresAt:       input.ExpiresAt,
	})
	if err != nil {
		return nil, err
	}

	return &domain.APIKeyCreated{
		APIKey: *key,
		Secret: secret,
	}, nil
}

// ListAPIKeys lista os metadados das API Keys do workspace (apenas Administrador).
func (s *CredentialsService) ListAPIKeys(ctx context.Context, workspaceID, userID string) ([]domain.APIKey, error) {
	if err := s.requireWorkspaceAdmin(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	return s.repo.ListAPIKeys(ctx, strings.TrimSpace(workspaceID))
}

// RotateAPIKey revoga a API Key atual e gera um novo segredo exibido uma única vez.
func (s *CredentialsService) RotateAPIKey(ctx context.Context, workspaceID, userID, keyID string) (*domain.APIKeyCreated, error) {
	if err := s.requireWorkspaceAdmin(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(keyID) == "" {
		return nil, fmt.Errorf("%w: identificador da API Key obrigatório", domain.ErrInvalidInput)
	}

	secret, prefix, hash, err := s.generatePrefixedSecret(domain.APIKeyPrefix)
	if err != nil {
		return nil, err
	}

	next, err := s.repo.RotateAPIKey(ctx, strings.TrimSpace(workspaceID), strings.TrimSpace(keyID), prefix, hash, s.now())
	if err != nil {
		return nil, err
	}

	return &domain.APIKeyCreated{
		APIKey: *next,
		Secret: secret,
	}, nil
}

// RevokeAPIKey revoga imediatamente uma API Key do workspace (apenas Administrador).
func (s *CredentialsService) RevokeAPIKey(ctx context.Context, workspaceID, userID, keyID string) error {
	if err := s.requireWorkspaceAdmin(ctx, workspaceID, userID); err != nil {
		return err
	}
	if strings.TrimSpace(keyID) == "" {
		return fmt.Errorf("%w: identificador da API Key obrigatório", domain.ErrInvalidInput)
	}
	return s.repo.RevokeAPIKey(ctx, strings.TrimSpace(workspaceID), strings.TrimSpace(keyID), s.now())
}

// ValidateAPIKey valida uma API Key do canal REST e rejeita explicitamente Tokens MCP.
func (s *CredentialsService) ValidateAPIKey(ctx context.Context, rawToken string) (*domain.APIKeyValidation, error) {
	token := strings.TrimSpace(rawToken)
	if token == "" {
		return nil, domain.ErrUnauthorized
	}
	if strings.HasPrefix(token, domain.MCPTokenPrefix) {
		return nil, fmt.Errorf("%w: token MCP não é permitido no canal REST", domain.ErrChannelMismatch)
	}
	if !strings.HasPrefix(token, domain.APIKeyPrefix) && !strings.HasPrefix(token, domain.LegacyAPIKeyPrefix) {
		return nil, domain.ErrUnauthorized
	}

	hash := s.tokens.Hash(token)
	val, err := s.repo.ValidateAPIKey(ctx, hash, s.now())
	if err != nil {
		return nil, err
	}
	if val == nil {
		return nil, domain.ErrUnauthorized
	}
	return val, nil
}

// CreateMCPToken cria um Token MCP (somente leitura por padrão) para membro do workspace e retorna o segredo uma única vez.
func (s *CredentialsService) CreateMCPToken(ctx context.Context, input CreateMCPTokenInput) (*domain.MCPTokenCreated, error) {
	if _, err := s.requireWorkspaceMember(ctx, input.WorkspaceID, input.UserID); err != nil {
		return nil, err
	}

	name, err := validateCredentialName(input.Name)
	if err != nil {
		return nil, err
	}
	if err := s.validateExpiresAt(input.ExpiresAt); err != nil {
		return nil, err
	}

	readOnly := true
	if input.ReadOnly != nil {
		readOnly = *input.ReadOnly
	}

	secret, prefix, hash, err := s.generatePrefixedSecret(domain.MCPTokenPrefix)
	if err != nil {
		return nil, err
	}

	tok, err := s.repo.CreateMCPToken(ctx, domain.CreateMCPTokenParams{
		WorkspaceID: strings.TrimSpace(input.WorkspaceID),
		UserID:      strings.TrimSpace(input.UserID),
		Name:        name,
		TokenPrefix: prefix,
		SecretHash:  hash,
		Scopes: domain.MCPTokenScopes{
			CollectionIDs: sanitizeStringSlice(input.Scopes.CollectionIDs),
			NotebookIDs:   sanitizeStringSlice(input.Scopes.NotebookIDs),
		},
		ReadOnly:  readOnly,
		ExpiresAt: input.ExpiresAt,
	})
	if err != nil {
		return nil, err
	}

	return &domain.MCPTokenCreated{
		MCPToken: *tok,
		Secret:   secret,
	}, nil
}

// ListMCPTokens lista os Tokens MCP emitidos pelo usuário no workspace.
func (s *CredentialsService) ListMCPTokens(ctx context.Context, workspaceID, userID string) ([]domain.MCPToken, error) {
	if _, err := s.requireWorkspaceMember(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	return s.repo.ListMCPTokens(ctx, strings.TrimSpace(workspaceID), strings.TrimSpace(userID))
}

// RotateMCPToken revoga o Token MCP anterior e gera um novo segredo exibido uma única vez.
func (s *CredentialsService) RotateMCPToken(ctx context.Context, workspaceID, userID, tokenID string) (*domain.MCPTokenCreated, error) {
	if _, err := s.requireWorkspaceMember(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	if strings.TrimSpace(tokenID) == "" {
		return nil, fmt.Errorf("%w: identificador do Token MCP obrigatório", domain.ErrInvalidInput)
	}

	secret, prefix, hash, err := s.generatePrefixedSecret(domain.MCPTokenPrefix)
	if err != nil {
		return nil, err
	}

	next, err := s.repo.RotateMCPToken(ctx, strings.TrimSpace(workspaceID), strings.TrimSpace(userID), strings.TrimSpace(tokenID), prefix, hash, s.now())
	if err != nil {
		return nil, err
	}

	return &domain.MCPTokenCreated{
		MCPToken: *next,
		Secret:   secret,
	}, nil
}

// RevokeMCPToken revoga imediatamente um Token MCP do usuário no workspace.
func (s *CredentialsService) RevokeMCPToken(ctx context.Context, workspaceID, userID, tokenID string) error {
	if _, err := s.requireWorkspaceMember(ctx, workspaceID, userID); err != nil {
		return err
	}
	if strings.TrimSpace(tokenID) == "" {
		return fmt.Errorf("%w: identificador do Token MCP obrigatório", domain.ErrInvalidInput)
	}
	return s.repo.RevokeMCPToken(ctx, strings.TrimSpace(workspaceID), strings.TrimSpace(userID), strings.TrimSpace(tokenID), s.now())
}

// ValidateMCPToken valida um Token MCP, rejeita API Keys REST e calcula a interseção dinâmica de permissões.
func (s *CredentialsService) ValidateMCPToken(ctx context.Context, rawToken string) (*domain.MCPTokenValidation, error) {
	token := strings.TrimSpace(rawToken)
	if token == "" {
		return nil, domain.ErrUnauthorized
	}
	if strings.HasPrefix(token, domain.APIKeyPrefix) || strings.HasPrefix(token, domain.LegacyAPIKeyPrefix) {
		return nil, fmt.Errorf("%w: API Key REST não é permitida no canal MCP", domain.ErrChannelMismatch)
	}
	if !strings.HasPrefix(token, domain.MCPTokenPrefix) {
		return nil, domain.ErrUnauthorized
	}

	hash := s.tokens.Hash(token)
	val, err := s.repo.ValidateMCPToken(ctx, hash, s.now())
	if err != nil {
		return nil, err
	}
	if val == nil {
		return nil, domain.ErrUnauthorized
	}
	return val, nil
}

func (s *CredentialsService) requireWorkspaceAdmin(ctx context.Context, workspaceID, userID string) error {
	role, err := s.requireWorkspaceMember(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if role != "Administrador" {
		return domain.ErrForbidden
	}
	return nil
}

func (s *CredentialsService) requireWorkspaceMember(ctx context.Context, workspaceID, userID string) (string, error) {
	if strings.TrimSpace(workspaceID) == "" || strings.TrimSpace(userID) == "" {
		return "", domain.ErrUnauthorized
	}
	role, err := s.repo.GetWorkspaceMemberRole(ctx, strings.TrimSpace(workspaceID), strings.TrimSpace(userID))
	if err != nil {
		return "", err
	}
	if role == "" {
		return "", domain.ErrForbidden
	}
	return role, nil
}

func (s *CredentialsService) generatePrefixedSecret(prefixTag string) (secret string, displayPrefix string, hash string, err error) {
	buf := make([]byte, credentialRandomBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", "", "", fmt.Errorf("falha ao gerar segredo criptográfico: %w", err)
	}
	secret = prefixTag + base64.RawURLEncoding.EncodeToString(buf)
	if len(secret) < credentialPrefixLen {
		displayPrefix = secret
	} else {
		displayPrefix = secret[:credentialPrefixLen]
	}
	hash = s.tokens.Hash(secret)
	return secret, displayPrefix, hash, nil
}

func (s *CredentialsService) validateExpiresAt(expiresAt *time.Time) error {
	if expiresAt != nil && !expiresAt.After(s.now()) {
		return fmt.Errorf("%w: expires_at deve estar no futuro", domain.ErrInvalidInput)
	}
	return nil
}

func validateCredentialName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len([]rune(name)) > maxCredentialNameLen {
		return "", fmt.Errorf("%w: nome é obrigatório e deve ter até %d caracteres", domain.ErrInvalidInput, maxCredentialNameLen)
	}
	return name, nil
}

func sanitizeStringSlice(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, item := range in {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, ok := seen[trimmed]; !ok {
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	return out
}
