package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	testUserAdminID  = "11111111-1111-4111-8111-111111111111"
	testUserMemberID = "22222222-2222-4222-8222-222222222222"
	testUserOtherID  = "33333333-3333-4333-8333-333333333333"
	testWorkspaceID  = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
)

type stubTokenGen struct {
	raw  string
	hash string
}

func (s *stubTokenGen) Generate() (string, string, error) {
	if s.raw != "" {
		return s.raw, s.Hash(s.raw), nil
	}
	return "raw-invite-token", s.Hash("raw-invite-token"), nil
}

func (s *stubTokenGen) Hash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

type memWorkspaceRepo struct {
	workspaces  map[string]domain.Workspace
	members     map[string]map[string]domain.WorkspaceMember
	invitations map[string]domain.Invitation
	usersEmail  map[string]string
}

func newMemRepo() *memWorkspaceRepo {
	return &memWorkspaceRepo{
		workspaces:  make(map[string]domain.Workspace),
		members:     make(map[string]map[string]domain.WorkspaceMember),
		invitations: make(map[string]domain.Invitation),
		usersEmail: map[string]string{
			testUserAdminID:  "admin@osknow.dev",
			testUserMemberID: "member@osknow.dev",
			testUserOtherID:  "other@osknow.dev",
		},
	}
}

func (m *memWorkspaceRepo) ListWorkspacesByUser(_ context.Context, userID string) ([]domain.Workspace, error) {
	var out []domain.Workspace
	for wsID, wsMembers := range m.members {
		if mem, ok := wsMembers[userID]; ok {
			ws := m.workspaces[wsID]
			ws.Role = mem.Role
			out = append(out, ws)
		}
	}
	return out, nil
}

func (m *memWorkspaceRepo) CountWorkspacesByUser(_ context.Context, userID string) (int, error) {
	count := 0
	for _, wsMembers := range m.members {
		if _, ok := wsMembers[userID]; ok {
			count++
		}
	}
	return count, nil
}

func (m *memWorkspaceRepo) UpdateWorkspace(_ context.Context, params domain.UpdateWorkspaceParams) (*domain.Workspace, error) {
	ws, ok := m.workspaces[params.WorkspaceID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	ws.Name = params.Name
	ws.Description = params.Description
	ws.UpdatedAt = time.Now().UTC()
	m.workspaces[params.WorkspaceID] = ws
	cp := ws
	return &cp, nil
}

func (m *memWorkspaceRepo) DeleteWorkspace(_ context.Context, workspaceID, _ string) error {
	if _, ok := m.workspaces[workspaceID]; !ok {
		return domain.ErrNotFound
	}
	delete(m.workspaces, workspaceID)
	delete(m.members, workspaceID)
	return nil
}

func (m *memWorkspaceRepo) CreateWorkspace(_ context.Context, params domain.CreateWorkspaceParams) (*domain.Workspace, error) {
	now := time.Now().UTC()
	ws := domain.Workspace{
		ID:          testWorkspaceID,
		Name:        params.Name,
		Slug:        params.Slug,
		IsPersonal:  false,
		OwnerUserID: params.OwnerUserID,
		Role:        domain.RoleAdministrator,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.workspaces[ws.ID] = ws
	m.members[ws.ID] = map[string]domain.WorkspaceMember{
		params.OwnerUserID: {
			ID:          "mem-1",
			WorkspaceID: ws.ID,
			UserID:      params.OwnerUserID,
			Role:        domain.RoleAdministrator,
			CreatedAt:   now,
			UpdatedAt:   now,
		},
	}
	return &ws, nil
}

func (m *memWorkspaceRepo) GetWorkspaceForMember(_ context.Context, workspaceID, userID string) (*domain.Workspace, error) {
	mem, err := m.GetMembership(context.Background(), workspaceID, userID)
	if err != nil {
		return nil, err
	}
	ws := m.workspaces[workspaceID]
	ws.Role = mem.Role
	return &ws, nil
}

func (m *memWorkspaceRepo) GetMembership(_ context.Context, workspaceID, userID string) (*domain.WorkspaceMember, error) {
	wsMembers, ok := m.members[workspaceID]
	if !ok {
		return nil, domain.ErrForbidden
	}
	mem, ok := wsMembers[userID]
	if !ok {
		return nil, domain.ErrForbidden
	}
	return &mem, nil
}

func (m *memWorkspaceRepo) ListMembers(_ context.Context, workspaceID string) ([]domain.WorkspaceMember, error) {
	var out []domain.WorkspaceMember
	for _, mem := range m.members[workspaceID] {
		out = append(out, mem)
	}
	return out, nil
}

func (m *memWorkspaceRepo) AddMemberByEmailOrID(_ context.Context, workspaceID, email, targetUserID, role string) (*domain.WorkspaceMember, error) {
	uid := targetUserID
	if uid == "" {
		for k, uEmail := range m.usersEmail {
			if strings.EqualFold(uEmail, email) {
				uid = k
				break
			}
		}
	}
	uEmail, ok := m.usersEmail[uid]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if m.members[workspaceID] == nil {
		m.members[workspaceID] = make(map[string]domain.WorkspaceMember)
	}
	if _, exists := m.members[workspaceID][uid]; exists {
		return nil, domain.ErrConflict
	}
	mem := domain.WorkspaceMember{
		ID:          "mem-" + uid,
		WorkspaceID: workspaceID,
		UserID:      uid,
		Email:       uEmail,
		Role:        role,
	}
	m.members[workspaceID][uid] = mem
	return &mem, nil
}

func (m *memWorkspaceRepo) UpdateMemberRole(_ context.Context, workspaceID, targetUserID, newRole string) (*domain.WorkspaceMember, error) {
	wsMembers := m.members[workspaceID]
	target, ok := wsMembers[targetUserID]
	if !ok {
		return nil, domain.ErrNotFound
	}
	if target.Role == domain.RoleAdministrator && newRole != domain.RoleAdministrator {
		admins := 0
		for _, mem := range wsMembers {
			if mem.Role == domain.RoleAdministrator {
				admins++
			}
		}
		if admins <= 1 {
			return nil, domain.ErrLastAdmin
		}
	}
	target.Role = newRole
	wsMembers[targetUserID] = target
	return &target, nil
}

func (m *memWorkspaceRepo) RemoveMember(_ context.Context, workspaceID, targetUserID string) error {
	wsMembers := m.members[workspaceID]
	target, ok := wsMembers[targetUserID]
	if !ok {
		return domain.ErrNotFound
	}
	if target.Role == domain.RoleAdministrator {
		admins := 0
		for _, mem := range wsMembers {
			if mem.Role == domain.RoleAdministrator {
				admins++
			}
		}
		if admins <= 1 {
			return domain.ErrLastAdmin
		}
	}
	delete(wsMembers, targetUserID)
	return nil
}

func (m *memWorkspaceRepo) CreateInvitation(_ context.Context, params domain.CreateInvitationParams) (*domain.Invitation, error) {
	inv := domain.Invitation{
		ID:              "inv-1",
		WorkspaceID:     params.WorkspaceID,
		Email:           params.Email,
		Role:            params.Role,
		InvitedByUserID: params.InvitedByUserID,
		Status:          domain.InvitationStatusPending,
		ExpiresAt:       params.ExpiresAt,
		CreatedAt:       time.Now().UTC(),
	}
	m.invitations[params.TokenHash] = inv
	return &inv, nil
}

func (m *memWorkspaceRepo) AcceptInvitation(_ context.Context, tokenHash, userID string) (*domain.WorkspaceMember, error) {
	inv, ok := m.invitations[tokenHash]
	if !ok {
		return nil, domain.ErrInvalidToken
	}
	if inv.AcceptedAt != nil || inv.Status != domain.InvitationStatusPending {
		return nil, domain.ErrConflict
	}
	if !inv.ExpiresAt.After(time.Now().UTC()) {
		return nil, domain.ErrInvitationExpired
	}
	if !strings.EqualFold(m.usersEmail[userID], inv.Email) {
		return nil, domain.ErrForbidden
	}
	now := time.Now().UTC()
	inv.AcceptedAt = &now
	inv.Status = domain.InvitationStatusAccepted
	m.invitations[tokenHash] = inv

	mem := domain.WorkspaceMember{
		ID:          "mem-new",
		WorkspaceID: inv.WorkspaceID,
		UserID:      userID,
		Email:       inv.Email,
		Role:        inv.Role,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	m.members[inv.WorkspaceID][userID] = mem
	return &mem, nil
}

func TestWorkspaceService_CreateListAndCrossTenantBlock(t *testing.T) {
	repo := newMemRepo()
	svc := NewWorkspaceService(repo, &stubTokenGen{})

	ws, err := svc.CreateWorkspace(context.Background(), testUserAdminID, "Equipe Engenharia")
	if err != nil {
		t.Fatalf("erro inesperado ao criar workspace: %v", err)
	}
	if ws.IsPersonal {
		t.Fatal("workspace criado via API não deve ser pessoal")
	}
	if !strings.HasPrefix(ws.Slug, "equipe-engenharia-") {
		t.Errorf("slug inesperado: %s", ws.Slug)
	}

	list, err := svc.ListWorkspaces(context.Background(), testUserAdminID)
	if err != nil || len(list) != 1 {
		t.Fatalf("esperava 1 workspace na listagem, obtido len=%d err=%v", len(list), err)
	}

	_, err = svc.GetWorkspace(context.Background(), testUserOtherID, ws.ID)
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden no acesso cross-tenant, obtido %v", err)
	}
}

func TestWorkspaceService_LastAdminRule(t *testing.T) {
	repo := newMemRepo()
	svc := NewWorkspaceService(repo, &stubTokenGen{})
	ws, err := svc.CreateWorkspace(context.Background(), testUserAdminID, "Time Core")
	if err != nil {
		t.Fatalf("erro ao criar workspace: %v", err)
	}

	// Rebaixar único administrador deve falhar
	_, err = svc.UpdateMemberRole(context.Background(), testUserAdminID, ws.ID, testUserAdminID, domain.RoleMember)
	if !errors.Is(err, domain.ErrLastAdmin) {
		t.Fatalf("esperava ErrLastAdmin ao rebaixar único admin, obtido %v", err)
	}

	// Remover único administrador deve falhar
	err = svc.RemoveMember(context.Background(), testUserAdminID, ws.ID, testUserAdminID)
	if !errors.Is(err, domain.ErrLastAdmin) {
		t.Fatalf("esperava ErrLastAdmin ao remover único admin, obtido %v", err)
	}

	// Adiciona segundo administrador e verifica que o primeiro pode ser rebaixado
	repo.members[ws.ID][testUserMemberID] = domain.WorkspaceMember{
		ID:          "mem-2",
		WorkspaceID: ws.ID,
		UserID:      testUserMemberID,
		Role:        domain.RoleAdministrator,
	}
	updated, err := svc.UpdateMemberRole(context.Background(), testUserAdminID, ws.ID, testUserAdminID, domain.RoleMember)
	if err != nil {
		t.Fatalf("esperava sucesso ao rebaixar quando há >= 2 admins, obtido %v", err)
	}
	if updated.Role != domain.RoleMember {
		t.Errorf("esperava papel Membro, obtido %s", updated.Role)
	}
}

func TestWorkspaceService_InvitationFlowAndRevocation(t *testing.T) {
	repo := newMemRepo()
	svc := NewWorkspaceService(repo, &stubTokenGen{raw: "tok-secret-123"})
	fixedNow := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	svc.now = func() time.Time { return fixedNow }

	ws, err := svc.CreateWorkspace(context.Background(), testUserAdminID, "Produto")
	if err != nil {
		t.Fatalf("erro ao criar workspace: %v", err)
	}

	res, err := svc.CreateInvitation(context.Background(), testUserAdminID, ws.ID, "member@osknow.dev", domain.RoleMember)
	if err != nil {
		t.Fatalf("erro ao criar convite: %v", err)
	}
	if res.Token != "tok-secret-123" {
		t.Errorf("token inesperado: %s", res.Token)
	}
	expectedExpiry := fixedNow.Add(7 * 24 * time.Hour)
	if !res.Invitation.ExpiresAt.Equal(expectedExpiry) {
		t.Errorf("expiração esperada %v, obtida %v", expectedExpiry, res.Invitation.ExpiresAt)
	}

	// Usuário diferente não pode aceitar convite de outro e-mail
	_, err = svc.AcceptInvitation(context.Background(), testUserOtherID, res.Token)
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para e-mail incompatível, obtido %v", err)
	}

	// Convidado aceita
	svc.now = func() time.Time { return time.Now().UTC() }
	// Ajusta expiração no repo em memória para tempo real
	invHash := (&stubTokenGen{}).Hash(res.Token)
	inv := repo.invitations[invHash]
	inv.ExpiresAt = time.Now().UTC().Add(24 * time.Hour)
	repo.invitations[invHash] = inv

	mem, err := svc.AcceptInvitation(context.Background(), testUserMemberID, res.Token)
	if err != nil {
		t.Fatalf("erro ao aceitar convite: %v", err)
	}
	if mem.Role != domain.RoleMember {
		t.Errorf("papel esperado Membro, obtido %s", mem.Role)
	}

	// Membro comum não pode convidar
	_, err = svc.CreateInvitation(context.Background(), testUserMemberID, ws.ID, "other@osknow.dev", domain.RoleMember)
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para membro comum criando convite, obtido %v", err)
	}

	// Remoção revoga acesso imediatamente
	if err := svc.RemoveMember(context.Background(), testUserAdminID, ws.ID, testUserMemberID); err != nil {
		t.Fatalf("erro ao remover membro: %v", err)
	}
	if _, err := svc.GetWorkspace(context.Background(), testUserMemberID, ws.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden imediatamente após remoção, obtido %v", err)
	}
}

func TestWorkspaceService_UpdateAndDeleteWorkspace_ProtectsLastWorkspace(t *testing.T) {
	repo := newMemRepo()
	svc := NewWorkspaceService(repo, &stubTokenGen{})

	ws1, err := svc.CreateWorkspaceWithDescription(context.Background(), testUserAdminID, "Workspace Um", "Descrição inicial")
	if err != nil {
		t.Fatalf("erro ao criar workspace 1: %v", err)
	}

	// Atualizar workspace com sucesso
	updated, err := svc.UpdateWorkspace(context.Background(), testUserAdminID, ws1.ID, "Workspace Renomeado", "Nova descrição", false)
	if err != nil {
		t.Fatalf("erro ao atualizar workspace: %v", err)
	}
	if updated.Name != "Workspace Renomeado" || updated.Description != "Nova descrição" {
		t.Errorf("workspace atualizado incorreto: %+v", updated)
	}

	// Validação de descrição > 500 caracteres
	if _, err := svc.UpdateWorkspace(context.Background(), testUserAdminID, ws1.ID, "Nome", strings.Repeat("x", 501), false); !errors.Is(err, domain.ErrValidation) {
		t.Errorf("esperava ErrValidation para descrição > 500, obtido %v", err)
	}

	// Usuário não membro não pode atualizar (quando não é platform admin)
	if _, err := svc.UpdateWorkspace(context.Background(), testUserOtherID, ws1.ID, "Hack", "", false); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("esperava ErrForbidden para usuário sem vínculo, obtido %v", err)
	}

	// Bloqueia exclusão quando usuário tem apenas 1 workspace (409 Conflict)
	if err := svc.DeleteWorkspace(context.Background(), testUserAdminID, ws1.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict ao excluir único workspace, obtido %v", err)
	}

	// Adiciona segundo workspace no repo e permite deletar o primeiro
	ws2ID := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	repo.workspaces[ws2ID] = domain.Workspace{
		ID:          ws2ID,
		Name:        "Workspace Dois",
		Slug:        "ws-dois",
		OwnerUserID: testUserAdminID,
	}
	repo.members[ws2ID] = map[string]domain.WorkspaceMember{
		testUserAdminID: {ID: "mem-2", WorkspaceID: ws2ID, UserID: testUserAdminID, Role: domain.RoleAdministrator},
	}

	if err := svc.DeleteWorkspace(context.Background(), testUserAdminID, ws1.ID); err != nil {
		t.Fatalf("esperava sucesso ao excluir workspace quando há outro disponível, obtido %v", err)
	}
	if _, exists := repo.workspaces[ws1.ID]; exists {
		t.Fatal("workspace 1 deveria ter sido removido")
	}
}

func TestWorkspaceService_AddMember_ByEmailConflictAndNotFound(t *testing.T) {
	repo := newMemRepo()
	repo.usersEmail[testUserOtherID] = "novo@osknow.dev"

	svc := NewWorkspaceService(repo, &stubTokenGen{})
	ws, err := svc.CreateWorkspace(context.Background(), testUserAdminID, "Equipe Multi")
	if err != nil {
		t.Fatalf("erro ao criar workspace: %v", err)
	}

	// Usuário inexistente -> 404 ErrNotFound
	if _, err := svc.AddMember(context.Background(), testUserAdminID, ws.ID, "naoexiste@osknow.dev", "", "member", false); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("esperava ErrNotFound para e-mail inexistente, obtido %v", err)
	}

	// Adiciona com sucesso aceitando alias "member" -> "Membro"
	mem, err := svc.AddMember(context.Background(), testUserAdminID, ws.ID, "novo@osknow.dev", "", "member", false)
	if err != nil {
		t.Fatalf("erro inesperado ao adicionar membro: %v", err)
	}
	if mem.Role != domain.RoleMember || mem.UserID != testUserOtherID {
		t.Fatalf("membro inesperado: %+v", mem)
	}

	// Duplicata -> 409 ErrConflict
	if _, err := svc.AddMember(context.Background(), testUserAdminID, ws.ID, "novo@osknow.dev", "", "admin", false); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict para membro duplicado, obtido %v", err)
	}

	// Membro comum não pode adicionar terceiros -> 403 ErrForbidden
	if _, err := svc.AddMember(context.Background(), testUserOtherID, ws.ID, "admin@osknow.dev", "", "member", false); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para membro comum, obtido %v", err)
	}
}
