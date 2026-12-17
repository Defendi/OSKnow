package application

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	testWorkspace2ID  = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	testCollection1ID = "cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	testCollection2ID = "dddddddd-dddd-4ddd-8ddd-dddddddddddd"
	testNotebook1ID   = "eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee"
	testNotebook2ID   = "ffffffff-ffff-4fff-8fff-ffffffffffff"
)

type memKnowledgeRepo struct {
	collections map[string]domain.Collection
	notebooks   map[string]domain.Notebook
	permissions map[string]domain.Permission
	seq         int
}

func newMemKnowledgeRepo() *memKnowledgeRepo {
	return &memKnowledgeRepo{
		collections: make(map[string]domain.Collection),
		notebooks:   make(map[string]domain.Notebook),
		permissions: make(map[string]domain.Permission),
	}
}

func (m *memKnowledgeRepo) ListCollections(_ context.Context, workspaceID string) ([]domain.Collection, error) {
	var out []domain.Collection
	for _, c := range m.collections {
		if c.WorkspaceID == workspaceID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (m *memKnowledgeRepo) GetCollection(_ context.Context, workspaceID, collectionID string) (*domain.Collection, error) {
	c, ok := m.collections[collectionID]
	if !ok || c.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	return &c, nil
}

func (m *memKnowledgeRepo) CreateCollection(_ context.Context, params domain.CreateCollectionParams) (*domain.Collection, error) {
	m.seq++
	id := testCollection1ID
	if m.seq > 1 {
		id = fmt.Sprintf("cccccccc-cccc-4ccc-8ccc-%012d", m.seq)
	}
	now := time.Now().UTC()
	c := domain.Collection{
		ID:              id,
		WorkspaceID:     params.WorkspaceID,
		Name:            params.Name,
		Description:     params.Description,
		CreatedByUserID: params.CreatedByUserID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	m.collections[c.ID] = c
	return &c, nil
}

func (m *memKnowledgeRepo) UpdateCollection(_ context.Context, params domain.UpdateCollectionParams) (*domain.Collection, error) {
	c, ok := m.collections[params.CollectionID]
	if !ok || c.WorkspaceID != params.WorkspaceID {
		return nil, domain.ErrNotFound
	}
	c.Name = params.Name
	c.Description = params.Description
	c.UpdatedAt = time.Now().UTC()
	m.collections[c.ID] = c
	return &c, nil
}

func (m *memKnowledgeRepo) DeleteCollection(_ context.Context, workspaceID, collectionID string, confirm bool) error {
	c, ok := m.collections[collectionID]
	if !ok || c.WorkspaceID != workspaceID {
		return domain.ErrNotFound
	}
	hasNotebooks := false
	for _, nb := range m.notebooks {
		if nb.CollectionID == collectionID && nb.WorkspaceID == workspaceID {
			hasNotebooks = true
			break
		}
	}
	if hasNotebooks && !confirm {
		return fmt.Errorf("%w: coleção possui cadernos ativos", domain.ErrConflict)
	}
	if hasNotebooks && confirm {
		for id, nb := range m.notebooks {
			if nb.CollectionID == collectionID && nb.WorkspaceID == workspaceID {
				delete(m.notebooks, id)
			}
		}
	}
	delete(m.collections, collectionID)
	return nil
}

func (m *memKnowledgeRepo) ListNotebooks(_ context.Context, workspaceID, collectionID string) ([]domain.Notebook, error) {
	var out []domain.Notebook
	for _, nb := range m.notebooks {
		if nb.WorkspaceID == workspaceID && (collectionID == "" || nb.CollectionID == collectionID) {
			out = append(out, nb)
		}
	}
	return out, nil
}

func (m *memKnowledgeRepo) GetNotebook(_ context.Context, workspaceID, notebookID string) (*domain.Notebook, error) {
	nb, ok := m.notebooks[notebookID]
	if !ok || nb.WorkspaceID != workspaceID {
		return nil, domain.ErrNotFound
	}
	return &nb, nil
}

func (m *memKnowledgeRepo) CreateNotebook(_ context.Context, params domain.CreateNotebookParams) (*domain.Notebook, error) {
	m.seq++
	id := testNotebook1ID
	if m.seq > 2 {
		id = fmt.Sprintf("eeeeeeee-eeee-4eee-8eee-%012d", m.seq)
	}
	now := time.Now().UTC()
	nb := domain.Notebook{
		ID:              id,
		WorkspaceID:     params.WorkspaceID,
		CollectionID:    params.CollectionID,
		Name:            params.Name,
		Description:     params.Description,
		CreatedByUserID: params.CreatedByUserID,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	m.notebooks[nb.ID] = nb
	return &nb, nil
}

func (m *memKnowledgeRepo) UpdateNotebook(_ context.Context, params domain.UpdateNotebookParams) (*domain.Notebook, error) {
	nb, ok := m.notebooks[params.NotebookID]
	if !ok || nb.WorkspaceID != params.WorkspaceID {
		return nil, domain.ErrNotFound
	}
	nb.CollectionID = params.CollectionID
	nb.Name = params.Name
	nb.Description = params.Description
	nb.UpdatedAt = time.Now().UTC()
	m.notebooks[nb.ID] = nb
	return &nb, nil
}

func (m *memKnowledgeRepo) DeleteNotebook(_ context.Context, workspaceID, notebookID string) error {
	nb, ok := m.notebooks[notebookID]
	if !ok || nb.WorkspaceID != workspaceID {
		return domain.ErrNotFound
	}
	delete(m.notebooks, notebookID)
	return nil
}

func permKey(wsID, userID, resType, resID string) string {
	return wsID + ":" + userID + ":" + resType + ":" + resID
}

func (m *memKnowledgeRepo) UpsertPermission(_ context.Context, params domain.UpsertPermissionParams) (*domain.Permission, error) {
	p := domain.Permission{
		ID:              "perm-1",
		WorkspaceID:     params.WorkspaceID,
		UserID:          params.UserID,
		ResourceType:    params.ResourceType,
		AccessLevel:     params.AccessLevel,
		GrantedByUserID: params.GrantedByUserID,
		CreatedAt:       time.Now().UTC(),
		UpdatedAt:       time.Now().UTC(),
	}
	if params.ResourceType == domain.ResourceTypeCollection {
		id := params.ResourceID
		p.CollectionID = &id
	} else {
		id := params.ResourceID
		p.NotebookID = &id
	}
	m.permissions[permKey(params.WorkspaceID, params.UserID, params.ResourceType, params.ResourceID)] = p
	return &p, nil
}

func (m *memKnowledgeRepo) ListPermissions(_ context.Context, workspaceID, resourceType, resourceID string) ([]domain.Permission, error) {
	var out []domain.Permission
	for _, p := range m.permissions {
		if p.WorkspaceID != workspaceID || p.ResourceType != resourceType {
			continue
		}
		if resourceType == domain.ResourceTypeCollection && p.CollectionID != nil && *p.CollectionID == resourceID {
			out = append(out, p)
		}
		if resourceType == domain.ResourceTypeNotebook && p.NotebookID != nil && *p.NotebookID == resourceID {
			out = append(out, p)
		}
	}
	return out, nil
}

func (m *memKnowledgeRepo) DeletePermission(_ context.Context, workspaceID, resourceType, resourceID, targetUserID string) error {
	key := permKey(workspaceID, targetUserID, resourceType, resourceID)
	if _, ok := m.permissions[key]; !ok {
		return domain.ErrNotFound
	}
	delete(m.permissions, key)
	return nil
}

func (m *memKnowledgeRepo) GetExplicitPermission(_ context.Context, workspaceID, userID, resourceType, resourceID string) (*domain.Permission, error) {
	p, ok := m.permissions[permKey(workspaceID, userID, resourceType, resourceID)]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

func setupKnowledgeTest() (*memWorkspaceRepo, *memKnowledgeRepo, *KnowledgeService) {
	wsRepo := newMemRepo()
	wsRepo.workspaces[testWorkspaceID] = domain.Workspace{ID: testWorkspaceID, Name: "WS1"}
	wsRepo.workspaces[testWorkspace2ID] = domain.Workspace{ID: testWorkspace2ID, Name: "WS2"}
	wsRepo.members[testWorkspaceID] = map[string]domain.WorkspaceMember{
		testUserAdminID:  {WorkspaceID: testWorkspaceID, UserID: testUserAdminID, Role: domain.RoleAdministrator},
		testUserMemberID: {WorkspaceID: testWorkspaceID, UserID: testUserMemberID, Role: domain.RoleMember},
	}
	wsRepo.members[testWorkspace2ID] = map[string]domain.WorkspaceMember{
		testUserAdminID: {WorkspaceID: testWorkspace2ID, UserID: testUserAdminID, Role: domain.RoleAdministrator},
	}

	kRepo := newMemKnowledgeRepo()
	svc := NewKnowledgeService(wsRepo, kRepo)
	return wsRepo, kRepo, svc
}

func TestKnowledgeService_CrossTenantNotebookBlocked(t *testing.T) {
	_, kRepo, svc := setupKnowledgeTest()

	colWS2 := domain.Collection{ID: testCollection2ID, WorkspaceID: testWorkspace2ID, Name: "Col WS2"}
	kRepo.collections[colWS2.ID] = colWS2

	_, err := svc.CreateNotebook(context.Background(), testUserAdminID, testWorkspaceID, testCollection2ID, "Caderno Invasor", "")
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden ao vincular caderno a coleção de outro workspace, obtido %v", err)
	}
}

func TestKnowledgeService_DeleteNonEmptyCollectionRequiresConfirm(t *testing.T) {
	_, _, svc := setupKnowledgeTest()
	ctx := context.Background()

	col, err := svc.CreateCollection(ctx, testUserAdminID, testWorkspaceID, "Arquitetura", "Docs")
	if err != nil {
		t.Fatalf("erro ao criar coleção: %v", err)
	}
	if _, err := svc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "ADRs", ""); err != nil {
		t.Fatalf("erro ao criar caderno: %v", err)
	}

	// Sem confirmação -> 409 Conflict
	if err := svc.DeleteCollection(ctx, testUserAdminID, testWorkspaceID, col.ID, false); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict ao excluir coleção não vazia sem confirm, obtido %v", err)
	}

	// Com confirmação -> sucesso
	if err := svc.DeleteCollection(ctx, testUserAdminID, testWorkspaceID, col.ID, true); err != nil {
		t.Fatalf("esperava sucesso ao excluir coleção com confirm=true, obtido %v", err)
	}
}

func TestKnowledgeService_PermissionInheritanceAndOverride(t *testing.T) {
	_, _, svc := setupKnowledgeTest()
	ctx := context.Background()

	col, err := svc.CreateCollection(ctx, testUserAdminID, testWorkspaceID, "Engenharia", "")
	if err != nil {
		t.Fatalf("erro ao criar coleção: %v", err)
	}
	nb1, err := svc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Runbooks", "")
	if err != nil {
		t.Fatalf("erro ao criar caderno 1: %v", err)
	}
	nb2, err := svc.CreateNotebook(ctx, testUserAdminID, testWorkspaceID, col.ID, "Postmortems", "")
	if err != nil {
		t.Fatalf("erro ao criar caderno 2: %v", err)
	}

	// Padrão para Membro sem permissão explícita: Leitura
	access, err := svc.ResolveNotebookAccess(ctx, testWorkspaceID, testUserMemberID, nb1.ID)
	if err != nil || access != domain.AccessLevelRead {
		t.Fatalf("esperava Leitura por padrão, obtido %q err=%v", access, err)
	}

	// Membro com apenas Leitura não pode editar caderno
	if _, err := svc.UpdateNotebook(ctx, testUserMemberID, testWorkspaceID, nb1.ID, "", "Novo Nome", ""); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden ao editar com permissão Leitura, obtido %v", err)
	}

	// Concede Leitura na Coleção e sobrescreve nb2 para Leitura e Edição
	if _, err := svc.SetPermission(ctx, testUserAdminID, testWorkspaceID, domain.ResourceTypeCollection, col.ID, testUserMemberID, domain.AccessLevelRead); err != nil {
		t.Fatalf("erro ao definir permissão na coleção: %v", err)
	}
	if _, err := svc.SetPermission(ctx, testUserAdminID, testWorkspaceID, domain.ResourceTypeNotebook, nb2.ID, testUserMemberID, domain.AccessLevelWrite); err != nil {
		t.Fatalf("erro ao definir permissão no caderno 2: %v", err)
	}

	// nb1 herda Leitura; nb2 sobrescreve para Leitura e Edição
	a1, _ := svc.ResolveNotebookAccess(ctx, testWorkspaceID, testUserMemberID, nb1.ID)
	a2, _ := svc.ResolveNotebookAccess(ctx, testWorkspaceID, testUserMemberID, nb2.ID)
	if a1 != domain.AccessLevelRead || a2 != domain.AccessLevelWrite {
		t.Fatalf("esperava nb1=Leitura e nb2=Leitura e Edição, obtido nb1=%q nb2=%q", a1, a2)
	}

	// Agora Membro consegue editar nb2, mas continua bloqueado em nb1
	if _, err := svc.UpdateNotebook(ctx, testUserMemberID, testWorkspaceID, nb2.ID, "", "Postmortems Atualizado", ""); err != nil {
		t.Fatalf("esperava sucesso ao editar nb2 com sobrescrita Leitura e Edição, obtido %v", err)
	}

	// Caso inverso: Coleção com Leitura e Edição, mas nb1 sobrescrito com Leitura
	if _, err := svc.SetPermission(ctx, testUserAdminID, testWorkspaceID, domain.ResourceTypeCollection, col.ID, testUserMemberID, domain.AccessLevelWrite); err != nil {
		t.Fatalf("erro ao atualizar permissão da coleção: %v", err)
	}
	if _, err := svc.SetPermission(ctx, testUserAdminID, testWorkspaceID, domain.ResourceTypeNotebook, nb1.ID, testUserMemberID, domain.AccessLevelRead); err != nil {
		t.Fatalf("erro ao restringir nb1: %v", err)
	}
	a1Restricted, _ := svc.ResolveNotebookAccess(ctx, testWorkspaceID, testUserMemberID, nb1.ID)
	if a1Restricted != domain.AccessLevelRead {
		t.Fatalf("esperava sobrescrita restritiva Leitura em nb1, obtido %q", a1Restricted)
	}
}
