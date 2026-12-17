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

func TestPostgresKnowledgeRepository_Integration(t *testing.T) {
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

	wsRepo := NewPostgresWorkspaceRepository(pool)
	kRepo := NewPostgresKnowledgeRepository(pool)

	email := "integ-knowledge@osknow.dev"
	slug1 := "integ-kn-ws1"
	slug2 := "integ-kn-ws2"

	cleanup := func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM workspaces WHERE slug IN ($1, $2)`, slug1, slug2)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE LOWER(email) = LOWER($1)`, email)
	}
	cleanup()
	t.Cleanup(cleanup)

	var userID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (email, name, email_verified) VALUES ($1, 'Kn Tester', true) RETURNING id::text
	`, email).Scan(&userID); err != nil {
		t.Fatalf("falha ao criar usuário: %v", err)
	}

	ws1, err := wsRepo.CreateWorkspace(ctx, domain.CreateWorkspaceParams{Name: "WS1", Slug: slug1, OwnerUserID: userID})
	if err != nil {
		t.Fatalf("falha ao criar ws1: %v", err)
	}
	ws2, err := wsRepo.CreateWorkspace(ctx, domain.CreateWorkspaceParams{Name: "WS2", Slug: slug2, OwnerUserID: userID})
	if err != nil {
		t.Fatalf("falha ao criar ws2: %v", err)
	}

	col1, err := kRepo.CreateCollection(ctx, domain.CreateCollectionParams{
		WorkspaceID: ws1.ID, Name: "Col WS1", Description: "Desc", CreatedByUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar coleção: %v", err)
	}
	col2, err := kRepo.CreateCollection(ctx, domain.CreateCollectionParams{
		WorkspaceID: ws2.ID, Name: "Col WS2", Description: "Desc", CreatedByUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar coleção 2: %v", err)
	}

	// FK composta no banco deve bloquear notebook em ws1 apontando para col2 de ws2
	_, err = kRepo.CreateNotebook(ctx, domain.CreateNotebookParams{
		WorkspaceID: ws1.ID, CollectionID: col2.ID, Name: "Cross", CreatedByUserID: userID,
	})
	if !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("esperava ErrForbidden na FK composta cross-tenant, obtido %v", err)
	}

	nb1, err := kRepo.CreateNotebook(ctx, domain.CreateNotebookParams{
		WorkspaceID: ws1.ID, CollectionID: col1.ID, Name: "NB1", CreatedByUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar caderno: %v", err)
	}

	// Upsert de permissão em coleção e caderno
	if _, err := kRepo.UpsertPermission(ctx, domain.UpsertPermissionParams{
		WorkspaceID: ws1.ID, UserID: userID, ResourceType: domain.ResourceTypeCollection, ResourceID: col1.ID,
		AccessLevel: domain.AccessLevelRead, GrantedByUserID: userID,
	}); err != nil {
		t.Fatalf("falha ao upsert permissão em coleção: %v", err)
	}
	if _, err := kRepo.UpsertPermission(ctx, domain.UpsertPermissionParams{
		WorkspaceID: ws1.ID, UserID: userID, ResourceType: domain.ResourceTypeNotebook, ResourceID: nb1.ID,
		AccessLevel: domain.AccessLevelWrite, GrantedByUserID: userID,
	}); err != nil {
		t.Fatalf("falha ao upsert permissão em caderno: %v", err)
	}

	// Excluir coleção não vazia sem confirm -> ErrConflict; com confirm -> sucesso
	if err := kRepo.DeleteCollection(ctx, ws1.ID, col1.ID, false); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict ao excluir coleção não vazia, obtido %v", err)
	}
	if err := kRepo.DeleteCollection(ctx, ws1.ID, col1.ID, true); err != nil {
		t.Fatalf("falha ao excluir coleção com confirm=true: %v", err)
	}
}
