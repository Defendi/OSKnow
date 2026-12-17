package infrastructure

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
)

func TestPostgresWorkspaceRepository_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração com PostgreSQL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("falha ao conectar no PostgreSQL: %v", err)
	}
	defer pool.Close()

	repo := NewPostgresWorkspaceRepository(pool)
	tokens := NewSecureTokenGenerator()

	emailAdmin := "integ-core-admin@osknow.dev"
	emailGuest := "integ-core-guest@osknow.dev"
	slug := "integ-core-ws-test"

	cleanup := func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM workspaces WHERE slug = $1`, slug)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE LOWER(email) IN (LOWER($1), LOWER($2))`, emailAdmin, emailGuest)
	}
	cleanup()
	t.Cleanup(cleanup)

	var adminID, guestID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, name, email_verified) VALUES ($1, 'Core Admin', true) RETURNING id::text
	`, emailAdmin).Scan(&adminID); err != nil {
		t.Fatalf("falha ao criar usuário admin: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, name, email_verified) VALUES ($1, 'Core Guest', true) RETURNING id::text
	`, emailGuest).Scan(&guestID); err != nil {
		t.Fatalf("falha ao criar usuário convidado: %v", err)
	}

	// 1. Criar workspace + verificar papel Administrador
	ws, err := repo.CreateWorkspace(ctx, domain.CreateWorkspaceParams{
		Name:        "Integ Core Workspace",
		Slug:        slug,
		OwnerUserID: adminID,
	})
	if err != nil {
		t.Fatalf("falha ao criar workspace: %v", err)
	}
	if ws.Role != domain.RoleAdministrator || ws.IsPersonal {
		t.Fatalf("workspace inválido: %+v", ws)
	}

	// 2. Bloqueio cross-tenant para não membro
	if _, err := repo.GetWorkspaceForMember(ctx, ws.ID, guestID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden para não membro, obtido %v", err)
	}

	// 3. Regra do último Administrador
	if _, err := repo.UpdateMemberRole(ctx, ws.ID, adminID, domain.RoleMember); !errors.Is(err, domain.ErrLastAdmin) {
		t.Fatalf("esperava ErrLastAdmin ao rebaixar único admin, obtido %v", err)
	}
	if err := repo.RemoveMember(ctx, ws.ID, adminID); !errors.Is(err, domain.ErrLastAdmin) {
		t.Fatalf("esperava ErrLastAdmin ao remover único admin, obtido %v", err)
	}

	// 4. Convite expirado deve ser rejeitado
	_, expiredHash, err := tokens.Generate()
	if err != nil {
		t.Fatalf("falha ao gerar token expirado: %v", err)
	}
	if _, err := repo.CreateInvitation(ctx, domain.CreateInvitationParams{
		WorkspaceID:     ws.ID,
		Email:           emailGuest,
		Role:            domain.RoleMember,
		TokenHash:       expiredHash,
		InvitedByUserID: adminID,
		ExpiresAt:       time.Now().UTC().Add(-1 * time.Hour),
	}); err != nil {
		t.Fatalf("falha ao criar convite expirado: %v", err)
	}
	if _, err := repo.AcceptInvitation(ctx, expiredHash, guestID); !errors.Is(err, domain.ErrInvitationExpired) {
		t.Fatalf("esperava ErrInvitationExpired, obtido %v", err)
	}

	// 5. Convite válido de 7 dias + aceite + promoção a admin + remoção de acesso
	_, validHash, err := tokens.Generate()
	if err != nil {
		t.Fatalf("falha ao gerar token válido: %v", err)
	}
	if _, err := repo.CreateInvitation(ctx, domain.CreateInvitationParams{
		WorkspaceID:     ws.ID,
		Email:           emailGuest,
		Role:            domain.RoleAdministrator,
		TokenHash:       validHash,
		InvitedByUserID: adminID,
		ExpiresAt:       time.Now().UTC().Add(7 * 24 * time.Hour),
	}); err != nil {
		t.Fatalf("falha ao criar convite válido: %v", err)
	}

	mem, err := repo.AcceptInvitation(ctx, validHash, guestID)
	if err != nil {
		t.Fatalf("falha ao aceitar convite válido: %v", err)
	}
	if mem.Role != domain.RoleAdministrator {
		t.Fatalf("papel esperado Administrador, obtido %s", mem.Role)
	}

	// Reuso do mesmo token deve falhar com ErrConflict
	if _, err := repo.AcceptInvitation(ctx, validHash, guestID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict ao reutilizar convite, obtido %v", err)
	}

	// Agora há 2 administradores: rebaixar o primeiro deve funcionar
	if _, err := repo.UpdateMemberRole(ctx, ws.ID, adminID, domain.RoleMember); err != nil {
		t.Fatalf("falha ao rebaixar admin quando há 2 admins: %v", err)
	}

	// Remover membro revoga acesso imediatamente
	if err := repo.RemoveMember(ctx, ws.ID, adminID); err != nil {
		t.Fatalf("falha ao remover membro: %v", err)
	}
	if _, err := repo.GetWorkspaceForMember(ctx, ws.ID, adminID); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden após remoção do membro, obtido %v", err)
	}
}
