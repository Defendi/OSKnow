package infrastructure

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/migrate"
	"github.com/osknow/osknow/services/shared/storage"
)

func TestPostgresQuota_Integration(t *testing.T) {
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
	capRepo := NewPostgresCaptureRepository(pool)
	qRepo := NewPostgresQuotaRepository(pool)

	kSvc := application.NewKnowledgeService(wsRepo, kRepo)
	qSvc := application.NewQuotaService(wsRepo, qRepo, 100, 2)
	docSvc := application.NewDocumentService(kSvc, docRepo).WithQuotaChecker(qSvc)
	store, _ := storage.NewFilesystemStorageAdapter(t.TempDir())
	capSvc := application.NewCaptureService(kSvc, capRepo, store, &noopJobPub{}, 1024).WithQuotaChecker(qSvc)

	var userID string
	err = pool.QueryRow(ctx, `
		INSERT INTO users (email, name, email_verified) VALUES ('integ-quota@osknow.dev', 'Quota Tester', true)
		ON CONFLICT (LOWER(email)) DO UPDATE SET name = EXCLUDED.name
		RETURNING id::text
	`).Scan(&userID)
	if err != nil {
		t.Fatalf("falha ao criar usuário: %v", err)
	}

	ws, _ := wsRepo.CreateWorkspace(ctx, domain.CreateWorkspaceParams{
		Name: "Quota Integ WS", Slug: "integ-quota-ws-" + time.Now().Format("150405.000"), OwnerUserID: userID,
	})
	col, _ := kSvc.CreateCollection(ctx, userID, ws.ID, "Col Q", "")
	nb, _ := kSvc.CreateNotebook(ctx, userID, ws.ID, col.ID, "NB Q", "")

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `UPDATE documents SET deleted_at = now() WHERE workspace_id = $1`, ws.ID)
	})

	// Ajusta quota do workspace para 100 bytes e 5 documentos
	if _, err := qSvc.UpdateQuota(ctx, userID, ws.ID, 100, 5); err != nil {
		t.Fatalf("falha ao configurar quota: %v", err)
	}

	// 1. Cria documento com 80 bytes -> alert_80 = true, blocked_100 = false
	doc1, err := docSvc.CreateDocument(ctx, application.CreateDocumentInput{
		WorkspaceID: ws.ID, NotebookID: nb.ID, UserID: userID,
		Title: "Doc 80", Content: strings.Repeat("a", 80),
	})
	if err != nil {
		t.Fatalf("falha ao criar doc 80 bytes: %v", err)
	}
	q80, _ := qSvc.GetQuota(ctx, userID, ws.ID)
	if !q80.Alert80 || q80.Blocked100 {
		t.Fatalf("esperava alert_80=true e blocked_100=false, obtido %+v", q80)
	}

	// 2. Adiciona 15 bytes (total 95%) e tenta lote de 10 bytes -> excede 100% e rejeita
	_, err = docSvc.CreateDocument(ctx, application.CreateDocumentInput{
		WorkspaceID: ws.ID, NotebookID: nb.ID, UserID: userID,
		Title: "Doc 15", Content: strings.Repeat("b", 15),
	})
	if err != nil {
		t.Fatalf("falha ao criar doc 15 bytes: %v", err)
	}
	_, err = capSvc.CreateBatchImport(ctx, application.BatchImportInput{
		WorkspaceID: ws.ID, NotebookID: nb.ID, UserID: userID,
		Files: []application.ImportFileInput{{Filename: "excede.md", Content: strings.NewReader(strings.Repeat("z", 10))}},
	})
	if !errors.Is(err, domain.ErrQuotaExceeded) {
		t.Fatalf("esperava ErrQuotaExceeded para lote a 95%% excedendo 100%%, obtido %v", err)
	}

	// 3. Completa 100 bytes (100%) -> escrita bloqueada, leitura e exclusão preservadas
	_, err = docSvc.CreateDocument(ctx, application.CreateDocumentInput{
		WorkspaceID: ws.ID, NotebookID: nb.ID, UserID: userID,
		Title: "Doc 5", Content: strings.Repeat("c", 5),
	})
	if err != nil {
		t.Fatalf("falha ao completar 100 bytes: %v", err)
	}
	q100, _ := qSvc.GetQuota(ctx, userID, ws.ID)
	if !q100.Blocked100 {
		t.Fatalf("esperava blocked_100=true, obtido %+v", q100)
	}

	if _, err := docSvc.CreateDocument(ctx, application.CreateDocumentInput{
		WorkspaceID: ws.ID, NotebookID: nb.ID, UserID: userID,
		Title: "Bloqueado", Content: "x",
	}); !errors.Is(err, domain.ErrQuotaExceeded) {
		t.Fatalf("esperava ErrQuotaExceeded em 100%%, obtido %v", err)
	}

	// Leitura preservada
	if _, err := docSvc.GetDocument(ctx, userID, ws.ID, doc1.ID); err != nil {
		t.Fatalf("leitura deveria continuar funcionando em 100%%: %v", err)
	}

	// Exclusão preservada -> libera 80 bytes e desbloqueia escrita
	if err := docSvc.DeleteDocument(ctx, userID, ws.ID, doc1.ID); err != nil {
		t.Fatalf("exclusão deveria funcionar em 100%%: %v", err)
	}
	if _, err := docSvc.CreateDocument(ctx, application.CreateDocumentInput{
		WorkspaceID: ws.ID, NotebookID: nb.ID, UserID: userID,
		Title: "Desbloqueado", Content: "ok",
	}); err != nil {
		t.Fatalf("escrita deveria ser desbloqueada após exclusão: %v", err)
	}
}

type noopJobPub struct{}

func (n *noopJobPub) PublishIngestionJob(context.Context, domain.IngestionJobMessage) error {
	return nil
}
