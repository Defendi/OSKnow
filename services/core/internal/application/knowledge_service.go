package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	maxResourceNameLen = 120
	maxResourceDescLen = 2000
)

// KnowledgeService implementa os casos de uso de Coleções, Cadernos e Permissões granulares.
type KnowledgeService struct {
	wsRepo domain.WorkspaceRepository
	kRepo  domain.KnowledgeRepository
}

// NewKnowledgeService instancia o serviço de conhecimento e permissões.
func NewKnowledgeService(wsRepo domain.WorkspaceRepository, kRepo domain.KnowledgeRepository) *KnowledgeService {
	return &KnowledgeService{
		wsRepo: wsRepo,
		kRepo:  kRepo,
	}
}

// ResolveCollectionAccess resolve o nível de acesso efetivo do usuário em uma Coleção.
func (s *KnowledgeService) ResolveCollectionAccess(ctx context.Context, workspaceID, userID, collectionID string) (string, error) {
	if !IsValidUUID(userID) {
		return "", fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(collectionID) {
		return "", fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	member, err := s.wsRepo.GetMembership(ctx, workspaceID, userID)
	if err != nil {
		return "", err
	}

	if _, err := s.kRepo.GetCollection(ctx, workspaceID, collectionID); err != nil {
		return "", err
	}

	if member.Role == domain.RoleAdministrator {
		return domain.AccessLevelWrite, nil
	}

	perm, err := s.kRepo.GetExplicitPermission(ctx, workspaceID, userID, domain.ResourceTypeCollection, collectionID)
	if err != nil {
		return "", err
	}
	if perm != nil {
		return perm.AccessLevel, nil
	}
	return domain.AccessLevelRead, nil
}

// ResolveNotebookAccess resolve o nível de acesso efetivo do usuário em um Caderno (sobrescrita > herança > padrão).
func (s *KnowledgeService) ResolveNotebookAccess(ctx context.Context, workspaceID, userID, notebookID string) (string, error) {
	if !IsValidUUID(userID) {
		return "", fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(notebookID) {
		return "", fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	member, err := s.wsRepo.GetMembership(ctx, workspaceID, userID)
	if err != nil {
		return "", err
	}

	nb, err := s.kRepo.GetNotebook(ctx, workspaceID, notebookID)
	if err != nil {
		return "", err
	}

	return s.resolveNotebookAccessWithMember(ctx, member, nb)
}

func (s *KnowledgeService) resolveNotebookAccessWithMember(ctx context.Context, member *domain.WorkspaceMember, nb *domain.Notebook) (string, error) {
	if member.Role == domain.RoleAdministrator {
		return domain.AccessLevelWrite, nil
	}

	// 1. Sobrescrita explícita no nível do Caderno
	nbPerm, err := s.kRepo.GetExplicitPermission(ctx, nb.WorkspaceID, member.UserID, domain.ResourceTypeNotebook, nb.ID)
	if err != nil {
		return "", err
	}
	if nbPerm != nil {
		return nbPerm.AccessLevel, nil
	}

	// 2. Herança da Coleção pai
	colPerm, err := s.kRepo.GetExplicitPermission(ctx, nb.WorkspaceID, member.UserID, domain.ResourceTypeCollection, nb.CollectionID)
	if err != nil {
		return "", err
	}
	if colPerm != nil {
		return colPerm.AccessLevel, nil
	}

	// 3. Política padrão para membros do Workspace
	return domain.AccessLevelRead, nil
}

// ListCollections lista as coleções do workspace com o acesso efetivo do usuário.
func (s *KnowledgeService) ListCollections(ctx context.Context, userID, workspaceID string) ([]domain.Collection, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	member, err := s.wsRepo.GetMembership(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}

	cols, err := s.kRepo.ListCollections(ctx, workspaceID)
	if err != nil {
		return nil, err
	}

	for i := range cols {
		if member.Role == domain.RoleAdministrator {
			cols[i].EffectiveAccess = domain.AccessLevelWrite
			continue
		}
		perm, err := s.kRepo.GetExplicitPermission(ctx, workspaceID, userID, domain.ResourceTypeCollection, cols[i].ID)
		if err != nil {
			return nil, err
		}
		if perm != nil {
			cols[i].EffectiveAccess = perm.AccessLevel
		} else {
			cols[i].EffectiveAccess = domain.AccessLevelRead
		}
	}
	return cols, nil
}

// CreateCollection cria uma coleção no workspace (exige Administrador).
func (s *KnowledgeService) CreateCollection(ctx context.Context, userID, workspaceID, name, description string) (*domain.Collection, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	trimmedName, trimmedDesc, err := validateNameAndDesc(name, description)
	if err != nil {
		return nil, err
	}

	member, err := s.wsRepo.GetMembership(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if member.Role != domain.RoleAdministrator {
		return nil, fmt.Errorf("%w: apenas Administrador pode criar coleções", domain.ErrForbidden)
	}

	col, err := s.kRepo.CreateCollection(ctx, domain.CreateCollectionParams{
		WorkspaceID:     workspaceID,
		Name:            trimmedName,
		Description:     trimmedDesc,
		CreatedByUserID: userID,
	})
	if err != nil {
		return nil, err
	}
	col.EffectiveAccess = domain.AccessLevelWrite
	return col, nil
}

// UpdateCollection atualiza nome/descrição de uma coleção (exige Leitura e Edição).
func (s *KnowledgeService) UpdateCollection(ctx context.Context, userID, workspaceID, collectionID, name, description string) (*domain.Collection, error) {
	trimmedName, trimmedDesc, err := validateNameAndDesc(name, description)
	if err != nil {
		return nil, err
	}

	access, err := s.ResolveCollectionAccess(ctx, workspaceID, userID, collectionID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(access) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária para alterar a coleção", domain.ErrForbidden)
	}

	col, err := s.kRepo.UpdateCollection(ctx, domain.UpdateCollectionParams{
		WorkspaceID:  workspaceID,
		CollectionID: collectionID,
		Name:         trimmedName,
		Description:  trimmedDesc,
	})
	if err != nil {
		return nil, err
	}
	col.EffectiveAccess = access
	return col, nil
}

// DeleteCollection remove uma coleção (exige Leitura e Edição e confirmação explícita se não vazia).
func (s *KnowledgeService) DeleteCollection(ctx context.Context, userID, workspaceID, collectionID string, confirm bool) error {
	access, err := s.ResolveCollectionAccess(ctx, workspaceID, userID, collectionID)
	if err != nil {
		return err
	}
	if !domain.HasWriteAccess(access) {
		return fmt.Errorf("%w: permissão Leitura e Edição necessária para excluir a coleção", domain.ErrForbidden)
	}

	return s.kRepo.DeleteCollection(ctx, workspaceID, collectionID, confirm)
}

// ListNotebooks lista cadernos do workspace (opcionalmente filtrados por collection_id).
func (s *KnowledgeService) ListNotebooks(ctx context.Context, userID, workspaceID, collectionID string) ([]domain.Notebook, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	member, err := s.wsRepo.GetMembership(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}

	if collectionID != "" {
		if !IsValidUUID(collectionID) {
			return nil, fmt.Errorf("%w: collection_id inválido", domain.ErrValidation)
		}
		if _, err := s.kRepo.GetCollection(ctx, workspaceID, collectionID); err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, fmt.Errorf("%w: coleção não pertence ao workspace", domain.ErrForbidden)
			}
			return nil, err
		}
	}

	notebooks, err := s.kRepo.ListNotebooks(ctx, workspaceID, collectionID)
	if err != nil {
		return nil, err
	}

	for i := range notebooks {
		access, err := s.resolveNotebookAccessWithMember(ctx, member, &notebooks[i])
		if err != nil {
			return nil, err
		}
		notebooks[i].EffectiveAccess = access
	}
	return notebooks, nil
}

// GetNotebook retorna os detalhes de um caderno com seu nível de acesso efetivo.
func (s *KnowledgeService) GetNotebook(ctx context.Context, userID, workspaceID, notebookID string) (*domain.Notebook, error) {
	access, err := s.ResolveNotebookAccess(ctx, workspaceID, userID, notebookID)
	if err != nil {
		return nil, err
	}
	nb, err := s.kRepo.GetNotebook(ctx, workspaceID, notebookID)
	if err != nil {
		return nil, err
	}
	nb.EffectiveAccess = access
	return nb, nil
}

// CreateNotebook cria um caderno vinculado estritamente a uma coleção do mesmo workspace.
func (s *KnowledgeService) CreateNotebook(ctx context.Context, userID, workspaceID, collectionID, name, description string) (*domain.Notebook, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(collectionID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	trimmedName, trimmedDesc, err := validateNameAndDesc(name, description)
	if err != nil {
		return nil, err
	}

	access, err := s.ResolveCollectionAccess(ctx, workspaceID, userID, collectionID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return nil, fmt.Errorf("%w: coleção não pertence ao workspace informado", domain.ErrForbidden)
		}
		return nil, err
	}
	if !domain.HasWriteAccess(access) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária na coleção para criar caderno", domain.ErrForbidden)
	}

	nb, err := s.kRepo.CreateNotebook(ctx, domain.CreateNotebookParams{
		WorkspaceID:     workspaceID,
		CollectionID:    collectionID,
		Name:            trimmedName,
		Description:     trimmedDesc,
		CreatedByUserID: userID,
	})
	if err != nil {
		return nil, err
	}
	nb.EffectiveAccess = access
	return nb, nil
}

// UpdateNotebook atualiza ou move um caderno dentro do mesmo workspace.
func (s *KnowledgeService) UpdateNotebook(ctx context.Context, userID, workspaceID, notebookID, collectionID, name, description string) (*domain.Notebook, error) {
	trimmedName, trimmedDesc, err := validateNameAndDesc(name, description)
	if err != nil {
		return nil, err
	}

	access, err := s.ResolveNotebookAccess(ctx, workspaceID, userID, notebookID)
	if err != nil {
		return nil, err
	}
	if !domain.HasWriteAccess(access) {
		return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária para alterar o caderno", domain.ErrForbidden)
	}

	current, err := s.kRepo.GetNotebook(ctx, workspaceID, notebookID)
	if err != nil {
		return nil, err
	}

	targetCollectionID := current.CollectionID
	if strings.TrimSpace(collectionID) != "" && collectionID != current.CollectionID {
		if !IsValidUUID(collectionID) {
			return nil, fmt.Errorf("%w: collection_id inválido", domain.ErrValidation)
		}
		targetAccess, err := s.ResolveCollectionAccess(ctx, workspaceID, userID, collectionID)
		if err != nil {
			if errors.Is(err, domain.ErrNotFound) {
				return nil, fmt.Errorf("%w: coleção de destino não pertence ao workspace informado", domain.ErrForbidden)
			}
			return nil, err
		}
		if !domain.HasWriteAccess(targetAccess) {
			return nil, fmt.Errorf("%w: permissão Leitura e Edição necessária na coleção de destino", domain.ErrForbidden)
		}
		targetCollectionID = collectionID
	}

	nb, err := s.kRepo.UpdateNotebook(ctx, domain.UpdateNotebookParams{
		WorkspaceID:  workspaceID,
		NotebookID:   notebookID,
		CollectionID: targetCollectionID,
		Name:         trimmedName,
		Description:  trimmedDesc,
	})
	if err != nil {
		return nil, err
	}
	nb.EffectiveAccess = access
	return nb, nil
}

// DeleteNotebook exclui um caderno (exige Leitura e Edição).
func (s *KnowledgeService) DeleteNotebook(ctx context.Context, userID, workspaceID, notebookID string) error {
	access, err := s.ResolveNotebookAccess(ctx, workspaceID, userID, notebookID)
	if err != nil {
		return err
	}
	if !domain.HasWriteAccess(access) {
		return fmt.Errorf("%w: permissão Leitura e Edição necessária para excluir o caderno", domain.ErrForbidden)
	}
	return s.kRepo.DeleteNotebook(ctx, workspaceID, notebookID)
}

// SetPermission define ou sobrescreve permissão granular em Coleção ou Caderno (apenas Administrador).
func (s *KnowledgeService) SetPermission(ctx context.Context, actorUserID, workspaceID, resourceType, resourceID, targetUserID, accessLevel string) (*domain.Permission, error) {
	if !IsValidUUID(actorUserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(resourceID) || !IsValidUUID(targetUserID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if !domain.IsValidAccessLevel(accessLevel) {
		return nil, fmt.Errorf("%w: access_level deve ser 'Leitura' ou 'Leitura e Edição'", domain.ErrValidation)
	}

	if err := s.requireWorkspaceAdmin(ctx, workspaceID, actorUserID); err != nil {
		return nil, err
	}

	if _, err := s.wsRepo.GetMembership(ctx, workspaceID, targetUserID); err != nil {
		if errors.Is(err, domain.ErrForbidden) {
			return nil, fmt.Errorf("%w: usuário alvo não é membro do workspace", domain.ErrNotFound)
		}
		return nil, err
	}

	if err := s.ensureResourceInWorkspace(ctx, workspaceID, resourceType, resourceID); err != nil {
		return nil, err
	}

	return s.kRepo.UpsertPermission(ctx, domain.UpsertPermissionParams{
		WorkspaceID:     workspaceID,
		UserID:          targetUserID,
		ResourceType:    resourceType,
		ResourceID:      resourceID,
		AccessLevel:     accessLevel,
		GrantedByUserID: actorUserID,
	})
}

// ListPermissions lista permissões explícitas de uma Coleção ou Caderno (apenas Administrador).
func (s *KnowledgeService) ListPermissions(ctx context.Context, actorUserID, workspaceID, resourceType, resourceID string) ([]domain.Permission, error) {
	if !IsValidUUID(actorUserID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(resourceID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	if err := s.requireWorkspaceAdmin(ctx, workspaceID, actorUserID); err != nil {
		return nil, err
	}
	if err := s.ensureResourceInWorkspace(ctx, workspaceID, resourceType, resourceID); err != nil {
		return nil, err
	}

	return s.kRepo.ListPermissions(ctx, workspaceID, resourceType, resourceID)
}

// RemovePermission remove uma permissão explícita de um usuário (apenas Administrador).
func (s *KnowledgeService) RemovePermission(ctx context.Context, actorUserID, workspaceID, resourceType, resourceID, targetUserID string) error {
	if !IsValidUUID(actorUserID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(resourceID) || !IsValidUUID(targetUserID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	if err := s.requireWorkspaceAdmin(ctx, workspaceID, actorUserID); err != nil {
		return err
	}
	if err := s.ensureResourceInWorkspace(ctx, workspaceID, resourceType, resourceID); err != nil {
		return err
	}

	return s.kRepo.DeletePermission(ctx, workspaceID, resourceType, resourceID, targetUserID)
}

func (s *KnowledgeService) requireWorkspaceAdmin(ctx context.Context, workspaceID, userID string) error {
	member, err := s.wsRepo.GetMembership(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if member.Role != domain.RoleAdministrator {
		return fmt.Errorf("%w: apenas Administrador pode gerenciar permissões", domain.ErrForbidden)
	}
	return nil
}

func (s *KnowledgeService) ensureResourceInWorkspace(ctx context.Context, workspaceID, resourceType, resourceID string) error {
	switch resourceType {
	case domain.ResourceTypeCollection:
		_, err := s.kRepo.GetCollection(ctx, workspaceID, resourceID)
		return err
	case domain.ResourceTypeNotebook:
		_, err := s.kRepo.GetNotebook(ctx, workspaceID, resourceID)
		return err
	default:
		return fmt.Errorf("%w: resource_type inválido", domain.ErrValidation)
	}
}

func validateNameAndDesc(name, description string) (string, string, error) {
	trimmedName := strings.TrimSpace(name)
	if trimmedName == "" || len([]rune(trimmedName)) > maxResourceNameLen {
		return "", "", fmt.Errorf("%w: nome é obrigatório (máx %d caracteres)", domain.ErrValidation, maxResourceNameLen)
	}
	trimmedDesc := strings.TrimSpace(description)
	if len([]rune(trimmedDesc)) > maxResourceDescLen {
		return "", "", fmt.Errorf("%w: descrição excede %d caracteres", domain.ErrValidation, maxResourceDescLen)
	}
	return trimmedName, trimmedDesc, nil
}
