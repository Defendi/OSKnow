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

func TestPostgresLibraryRepository_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração com PostgreSQL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	if _, err := migrate.RunDir(ctx, dsn, "../../../../migrations"); err != nil {
		t.Fatalf("falha ao rodar migrations: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("falha ao conectar no PostgreSQL: %v", err)
	}
	defer pool.Close()

	wsRepo := NewPostgresWorkspaceRepository(pool)
	kRepo := NewPostgresKnowledgeRepository(pool)
	docRepo := NewPostgresDocumentRepository(pool)
	libRepo := NewPostgresLibraryRepository(pool, docRepo)

	var userID string
	err = pool.QueryRow(ctx, `
		INSERT INTO users (email, name, email_verified) VALUES ('integ-library@osknow.dev', 'Library Tester', true)
		ON CONFLICT (LOWER(email)) DO UPDATE SET name = EXCLUDED.name
		RETURNING id::text
	`).Scan(&userID)
	if err != nil {
		t.Fatalf("falha ao criar usuário: %v", err)
	}

	ws, _ := wsRepo.CreateWorkspace(ctx, domain.CreateWorkspaceParams{
		Name: "Lib Integ WS", Slug: "integ-lib-ws-" + time.Now().Format("150405.000"), OwnerUserID: userID,
	})
	col, _ := kRepo.CreateCollection(ctx, domain.CreateCollectionParams{
		WorkspaceID: ws.ID, Name: "Col Lib", CreatedByUserID: userID,
	})
	nb1, _ := kRepo.CreateNotebook(ctx, domain.CreateNotebookParams{
		WorkspaceID: ws.ID, CollectionID: col.ID, Name: "NB1", CreatedByUserID: userID,
	})
	nb2, _ := kRepo.CreateNotebook(ctx, domain.CreateNotebookParams{
		WorkspaceID: ws.ID, CollectionID: col.ID, Name: "NB2", CreatedByUserID: userID,
	})

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `UPDATE documents SET deleted_at = now() WHERE workspace_id = $1`, ws.ID)
	})

	// Cria doc1 (v1 -> v2 -> v3) e doc2
	doc1, _ := docRepo.CreateDocument(ctx, domain.CreateDocumentParams{
		WorkspaceID: ws.ID, NotebookID: nb1.ID, Title: "Doc 1 v1", Content: "conteudo v1", ContentFormat: "markdown", Origin: "manual", AuthorUserID: userID,
	})
	_, _ = docRepo.UpdateDocumentVersion(ctx, domain.UpdateDocumentParams{
		WorkspaceID: ws.ID, DocumentID: doc1.ID, BaseVersion: 1, Title: "Doc 1 v2", Content: "conteudo v2", ContentFormat: "markdown", Origin: "manual", AuthorUserID: userID,
	})
	_, _ = docRepo.UpdateDocumentVersion(ctx, domain.UpdateDocumentParams{
		WorkspaceID: ws.ID, DocumentID: doc1.ID, BaseVersion: 2, Title: "Doc 1 v3", Content: "conteudo v3", ContentFormat: "markdown", Origin: "manual", AuthorUserID: userID,
	})
	doc2, _ := docRepo.CreateDocument(ctx, domain.CreateDocumentParams{
		WorkspaceID: ws.ID, NotebookID: nb2.ID, Title: "Doc 2", Content: "relacionado", ContentFormat: "markdown", Origin: "manual", AuthorUserID: userID,
	})

	// 1. Restauração não destrutiva: v1 -> v4 mantendo v1..v3
	restored, err := libRepo.RestoreDocumentVersion(ctx, ws.ID, doc1.ID, 1, userID)
	if err != nil || restored.CurrentVersion != 4 || restored.Content != "conteudo v1" {
		t.Fatalf("falha na restauração v4: doc=%+v err=%v", restored, err)
	}
	versions, _ := docRepo.ListDocumentVersions(ctx, ws.ID, doc1.ID)
	if len(versions) != 4 {
		t.Fatalf("esperava 4 versões preservadas, obtido %d", len(versions))
	}

	// 2. Movimentação de doc1 para nb2 preservando histórico
	moved, err := libRepo.MoveDocuments(ctx, ws.ID, []string{doc1.ID}, nb2.ID)
	if err != nil || len(moved) != 1 || moved[0].NotebookID != nb2.ID || moved[0].CurrentVersion != 4 {
		t.Fatalf("falha na movimentação: moved=%+v err=%v", moved, err)
	}

	// 3. Relacionamentos cruzados: auto-relacionamento bloqueado, criação e listagem funcionando
	if _, err := libRepo.CreateRelation(ctx, domain.CreateRelationParams{
		WorkspaceID: ws.ID, SourceDocumentID: doc1.ID, TargetDocumentID: doc1.ID, RelationType: "related", CreatedByUserID: userID,
	}); !errors.Is(err, domain.ErrValidation) {
		t.Fatalf("esperava ErrValidation para auto-relacionamento, obtido %v", err)
	}

	rel, err := libRepo.CreateRelation(ctx, domain.CreateRelationParams{
		WorkspaceID: ws.ID, SourceDocumentID: doc1.ID, TargetDocumentID: doc2.ID, RelationType: "references", CreatedByUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar relacionamento: %v", err)
	}
	rels, err := libRepo.ListRelations(ctx, ws.ID, doc1.ID)
	if err != nil || len(rels) != 1 || rels[0].RelatedDocumentID != doc2.ID {
		t.Fatalf("falha ao listar relacionamentos: rels=%+v err=%v", rels, err)
	}
	if err := libRepo.DeleteRelation(ctx, ws.ID, doc1.ID, rel.ID); err != nil {
		t.Fatalf("falha ao remover relacionamento: %v", err)
	}
}
