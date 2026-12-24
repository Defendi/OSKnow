package application

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	maxWorkspaceNameLen        = 120
	maxWorkspaceDescriptionLen = 500
	invitationTTL              = 7 * 24 * time.Hour
)

// WorkspaceService implementa os casos de uso de workspaces, membros e convites.
type WorkspaceService struct {
	repo   domain.WorkspaceRepository
	tokens domain.TokenGenerator
	now    func() time.Time
}

// NewWorkspaceService instancia o serviço de aplicação do core.
func NewWorkspaceService(repo domain.WorkspaceRepository, tokens domain.TokenGenerator) *WorkspaceService {
	return &WorkspaceService{
		repo:   repo,
		tokens: tokens,
		now:    func() time.Time { return time.Now().UTC() },
	}
}

// ListWorkspaces retorna os workspaces dos quais o usuário autenticado é membro ativo.
func (s *WorkspaceService) ListWorkspaces(ctx context.Context, userID string) ([]domain.Workspace, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	return s.repo.ListWorkspacesByUser(ctx, userID)
}

// CreateWorkspace cria um workspace compartilhado e vincula o criador como Administrador.
func (s *WorkspaceService) CreateWorkspace(ctx context.Context, userID, name string) (*domain.Workspace, error) {
	return s.CreateWorkspaceWithDescription(ctx, userID, name, "")
}

// CreateWorkspaceWithDescription cria um workspace com nome e descrição opcional.
func (s *WorkspaceService) CreateWorkspaceWithDescription(ctx context.Context, userID, name, description string) (*domain.Workspace, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" || len([]rune(trimmedName)) > maxWorkspaceNameLen {
		return nil, fmt.Errorf("%w: nome do workspace é obrigatório (máx %d caracteres)", domain.ErrValidation, maxWorkspaceNameLen)
	}
	trimmedDesc := strings.TrimSpace(description)
	if len([]rune(trimmedDesc)) > maxWorkspaceDescriptionLen {
		return nil, fmt.Errorf("%w: descrição do workspace deve ter no máximo %d caracteres", domain.ErrValidation, maxWorkspaceDescriptionLen)
	}

	slug, err := buildUniqueSlug(trimmedName)
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar slug do workspace: %w", err)
	}

	return s.repo.CreateWorkspace(ctx, domain.CreateWorkspaceParams{
		Name:        trimmedName,
		Slug:        slug,
		Description: trimmedDesc,
		OwnerUserID: userID,
	})
}

// UpdateWorkspace atualiza nome e descrição de um workspace, exigindo Administrador do workspace ou admin global.
func (s *WorkspaceService) UpdateWorkspace(ctx context.Context, actorUserID, workspaceID, name, description string, isPlatformAdmin bool) (*domain.Workspace, error) {
	if !IsValidUUID(actorUserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" || len([]rune(trimmedName)) > maxWorkspaceNameLen {
		return nil, fmt.Errorf("%w: nome do workspace é obrigatório (máx %d caracteres)", domain.ErrValidation, maxWorkspaceNameLen)
	}
	trimmedDesc := strings.TrimSpace(description)
	if len([]rune(trimmedDesc)) > maxWorkspaceDescriptionLen {
		return nil, fmt.Errorf("%w: descrição do workspace deve ter no máximo %d caracteres", domain.ErrValidation, maxWorkspaceDescriptionLen)
	}

	if !isPlatformAdmin {
		if err := s.requireAdmin(ctx, workspaceID, actorUserID); err != nil {
			return nil, err
		}
	}

	ws, err := s.repo.UpdateWorkspace(ctx, domain.UpdateWorkspaceParams{
		WorkspaceID: workspaceID,
		Name:        trimmedName,
		Description: trimmedDesc,
	})
	if err != nil {
		return nil, err
	}
	if ws.Role == "" {
		ws.Role = domain.RoleAdministrator
	}
	return ws, nil
}

// DeleteWorkspace remove um workspace se o usuário for Administrador e possuir mais de um workspace.
func (s *WorkspaceService) DeleteWorkspace(ctx context.Context, actorUserID, workspaceID string) error {
	if !IsValidUUID(actorUserID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	if err := s.requireAdmin(ctx, workspaceID, actorUserID); err != nil {
		return err
	}

	count, err := s.repo.CountWorkspacesByUser(ctx, actorUserID)
	if err != nil {
		return err
	}
	if count <= 1 {
		return fmt.Errorf("%w: não é possível excluir o único workspace disponível", domain.ErrConflict)
	}

	return s.repo.DeleteWorkspace(ctx, workspaceID, actorUserID)
}

// GetWorkspace retorna os detalhes de um workspace apenas se o usuário for membro ativo.
func (s *WorkspaceService) GetWorkspace(ctx context.Context, userID, workspaceID string) (*domain.Workspace, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	return s.repo.GetWorkspaceForMember(ctx, workspaceID, userID)
}

// ListMembers lista os membros de um workspace, exigindo que o solicitante seja membro ativo.
func (s *WorkspaceService) ListMembers(ctx context.Context, userID, workspaceID string) ([]domain.WorkspaceMember, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if _, err := s.repo.GetMembership(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	return s.repo.ListMembers(ctx, workspaceID)
}

// NormalizeRole converte aliases (admin/member) para os papéis canônicos Administrador/Membro.
func NormalizeRole(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "administrador", "admin":
		return domain.RoleAdministrator, true
	case "membro", "member":
		return domain.RoleMember, true
	default:
		return "", false
	}
}

// AddMember adiciona um usuário existente (por e-mail ou user_id) ao workspace.
func (s *WorkspaceService) AddMember(ctx context.Context, actorUserID, workspaceID, email, targetUserID, role string, isPlatformAdmin bool) (*domain.WorkspaceMember, error) {
	if !IsValidUUID(actorUserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	canonicalRole, ok := NormalizeRole(role)
	if !ok {
		return nil, fmt.Errorf("%w: papel deve ser Administrador ou Membro", domain.ErrValidation)
	}

	trimmedUID := strings.TrimSpace(targetUserID)
	trimmedEmail := strings.TrimSpace(email)
	if trimmedUID != "" {
		if !IsValidUUID(trimmedUID) {
			return nil, fmt.Errorf("%w: user_id alvo inválido", domain.ErrValidation)
		}
	} else {
		normEmail, validEmail := normalizeAndValidateEmail(trimmedEmail)
		if !validEmail {
			return nil, fmt.Errorf("%w: informe um e-mail válido", domain.ErrValidation)
		}
		trimmedEmail = normEmail
	}

	if !isPlatformAdmin {
		if err := s.requireAdmin(ctx, workspaceID, actorUserID); err != nil {
			return nil, err
		}
	}
	return s.repo.AddMemberByEmailOrID(ctx, workspaceID, trimmedEmail, trimmedUID, canonicalRole)
}

// UpdateMemberRole altera o papel de um membro, exigindo que o solicitante seja Administrador.
func (s *WorkspaceService) UpdateMemberRole(ctx context.Context, actorUserID, workspaceID, targetUserID, newRole string) (*domain.WorkspaceMember, error) {
	if !IsValidUUID(actorUserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(targetUserID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	canonicalRole, ok := NormalizeRole(newRole)
	if !ok {
		return nil, fmt.Errorf("%w: papel deve ser Administrador ou Membro", domain.ErrValidation)
	}

	if err := s.requireAdmin(ctx, workspaceID, actorUserID); err != nil {
		return nil, err
	}
	return s.repo.UpdateMemberRole(ctx, workspaceID, targetUserID, canonicalRole)
}

// RemoveMember remove um membro do workspace, exigindo Administrador e preservando o último Administrador.
func (s *WorkspaceService) RemoveMember(ctx context.Context, actorUserID, workspaceID, targetUserID string) error {
	if !IsValidUUID(actorUserID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(targetUserID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	if err := s.requireAdmin(ctx, workspaceID, actorUserID); err != nil {
		return err
	}
	return s.repo.RemoveMember(ctx, workspaceID, targetUserID)
}

// CreateInvitation gera um convite válido por 7 dias, armazenando apenas o hash SHA-256 do token.
func (s *WorkspaceService) CreateInvitation(ctx context.Context, actorUserID, workspaceID, email, role string) (*domain.CreateInvitationResult, error) {
	if !IsValidUUID(actorUserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	normalizedEmail, ok := normalizeAndValidateEmail(email)
	if !ok {
		return nil, fmt.Errorf("%w: e-mail inválido", domain.ErrValidation)
	}
	if !domain.IsValidRole(role) {
		return nil, fmt.Errorf("%w: papel deve ser Administrador ou Membro", domain.ErrValidation)
	}

	if err := s.requireAdmin(ctx, workspaceID, actorUserID); err != nil {
		return nil, err
	}

	rawToken, tokenHash, err := s.tokens.Generate()
	if err != nil {
		return nil, fmt.Errorf("falha ao gerar token de convite: %w", err)
	}

	inv, err := s.repo.CreateInvitation(ctx, domain.CreateInvitationParams{
		WorkspaceID:     workspaceID,
		Email:           normalizedEmail,
		Role:            role,
		TokenHash:       tokenHash,
		InvitedByUserID: actorUserID,
		ExpiresAt:       s.now().Add(invitationTTL),
	})
	if err != nil {
		return nil, err
	}

	return &domain.CreateInvitationResult{
		Invitation: *inv,
		Token:      rawToken,
	}, nil
}

// AcceptInvitation valida e aceita um convite pelo usuário autenticado.
func (s *WorkspaceService) AcceptInvitation(ctx context.Context, userID, rawToken string) (*domain.WorkspaceMember, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	trimmedToken := strings.TrimSpace(rawToken)
	if trimmedToken == "" {
		return nil, fmt.Errorf("%w: token de convite obrigatório", domain.ErrValidation)
	}

	tokenHash := s.tokens.Hash(trimmedToken)
	return s.repo.AcceptInvitation(ctx, tokenHash, userID)
}

func (s *WorkspaceService) requireAdmin(ctx context.Context, workspaceID, userID string) error {
	member, err := s.repo.GetMembership(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if member.Role != domain.RoleAdministrator {
		return fmt.Errorf("%w: apenas Administrador pode executar esta operação", domain.ErrForbidden)
	}
	return nil
}

// IsValidUUID valida o formato canônico 8-4-4-4-12 hexadecimal de um UUID.
func IsValidUUID(raw string) bool {
	if len(raw) != 36 {
		return false
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		isHex := (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}

func normalizeAndValidateEmail(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || len(trimmed) > 254 {
		return "", false
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address == "" || strings.ContainsAny(addr.Address, " <>\t\r\n") {
		return "", false
	}
	parts := strings.Split(addr.Address, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") {
		return "", false
	}
	return strings.ToLower(addr.Address), true
}

func buildUniqueSlug(name string) (string, error) {
	var b strings.Builder
	lastHyphen := false
	for _, r := range strings.ToLower(name) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			lastHyphen = false
		} else if unicode.IsSpace(r) || r == '-' || r == '_' {
			if b.Len() > 0 && !lastHyphen {
				b.WriteByte('-')
				lastHyphen = true
			}
		}
		if b.Len() >= 40 {
			break
		}
	}
	base := strings.Trim(b.String(), "-")
	if base == "" {
		base = "workspace"
	}

	var suffix [4]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", err
	}
	return base + "-" + hex.EncodeToString(suffix[:]), nil
}
