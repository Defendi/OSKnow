package infrastructure

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/migrate"
)

func TestPostgresDocumentRepository_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração com PostgreSQL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if _, err := migrate.RunDir(ctx, dsn, "../../../../migrations"); err != nil {
		t.Fatalf("falha ao garantir migrations: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("falha ao conectar no PostgreSQL: %v", err)
	}
	defer pool.Close()

	wsRepo := NewPostgresWorkspaceRepository(pool)
	kRepo := NewPostgresKnowledgeRepository(pool)
	docRepo := NewPostgresDocumentRepository(pool)

	email := "integ-doc@osknow.dev"
	slug := "integ-doc-ws"

	cleanup := func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		// Remove document_versions trigger-safe cleanup only for test teardown? No!
		// trg_document_versions_immutable blocks DELETE on document_versions!
		// So for test cleanup, we only delete if no document_versions exist or we disable?
		// Wait: we can soft-delete or keep cleanup safe. Actually, let's check:
		_, _ = pool.Exec(cleanCtx, `UPDATE documents SET deleted_at = now() WHERE workspace_id IN (SELECT id FROM workspaces WHERE slug = $1)`, slug)
	}
	t.Cleanup(cleanup)

	var userID string
	err = pool.QueryRow(ctx, `
		INSERT INTO users (email, name, email_verified) VALUES ($1, 'Doc Tester', true)
		ON CONFLICT (LOWER(email)) DO UPDATE SET name = EXCLUDED.name
		RETURNING id::text
	`, email).Scan(&userID)
	if err != nil {
		t.Fatalf("falha ao criar usuário: %v", err)
	}

	ws, err := wsRepo.CreateWorkspace(ctx, domain.CreateWorkspaceParams{
		Name: "Doc Integ WS", Slug: slug + "-" + time.Now().Format("150405.000"), OwnerUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar workspace: %v", err)
	}

	col, err := kRepo.CreateCollection(ctx, domain.CreateCollectionParams{
		WorkspaceID: ws.ID, Name: "Col Doc", CreatedByUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar coleção: %v", err)
	}
	nb, err := kRepo.CreateNotebook(ctx, domain.CreateNotebookParams{
		WorkspaceID: ws.ID, CollectionID: col.ID, Name: "NB Doc", CreatedByUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar caderno: %v", err)
	}

	// 1. Cria documento v1
	doc, err := docRepo.CreateDocument(ctx, domain.CreateDocumentParams{
		WorkspaceID:   ws.ID,
		NotebookID:    nb.ID,
		Title:         "Spec v1",
		Content:       "# V1",
		ContentFormat: "markdown",
		Origin:        "manual",
		Categories:    []string{"arch"},
		Tags:          []string{"v1", "spec"},
		AuthorUserID:  userID,
	})
	if err != nil || doc.CurrentVersion != 1 {
		t.Fatalf("falha ao criar documento v1: doc=%+v err=%v", doc, err)
	}

	// 2. Atualiza com base_version = 1 -> v2
	updatedTags := []string{"v2", "spec"}
	docV2, err := docRepo.UpdateDocumentVersion(ctx, domain.UpdateDocumentParams{
		WorkspaceID:   ws.ID,
		DocumentID:    doc.ID,
		BaseVersion:   1,
		Title:         "Spec v2",
		Content:       "# V2",
		ContentFormat: "markdown",
		Origin:        "manual",
		Categories:    []string{"arch"},
		Tags:          &updatedTags,
		AuthorUserID:  userID,
	})
	if err != nil || docV2.CurrentVersion != 2 {
		t.Fatalf("falha ao atualizar para v2: doc=%+v err=%v", docV2, err)
	}

	// 3. Conflito otimista com base_version = 1 -> ErrConflict
	_, err = docRepo.UpdateDocumentVersion(ctx, domain.UpdateDocumentParams{
		WorkspaceID:   ws.ID,
		DocumentID:    doc.ID,
		BaseVersion:   1,
		Title:         "Conflito",
		Content:       "# Conflito",
		ContentFormat: "markdown",
		Origin:        "manual",
		AuthorUserID:  userID,
	})
	if !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("esperava ErrConflict para base_version desatualizada, obtido %v", err)
	}

	// 4. Verifica v1 e v2 intactas e legíveis
	versions, err := docRepo.ListDocumentVersions(ctx, ws.ID, doc.ID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("esperava 2 versões imutáveis, obtido len=%d err=%v", len(versions), err)
	}
	if versions[0].Content != "# V1" || versions[1].Content != "# V2" {
		t.Fatalf("conteúdo das versões divergente: %+v", versions)
	}

	// 5. Soft-delete preserva imutabilidade de document_versions sem disparar trigger
	if err := docRepo.SoftDeleteDocument(ctx, ws.ID, doc.ID); err != nil {
		t.Fatalf("falha no soft-delete: %v", err)
	}
	if _, err := docRepo.GetDocument(ctx, ws.ID, doc.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("esperava ErrNotFound após soft-delete, obtido %v", err)
	}
}
