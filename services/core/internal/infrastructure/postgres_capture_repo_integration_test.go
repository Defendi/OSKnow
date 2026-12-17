package infrastructure

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/migrate"
)

func TestPostgresCaptureAndRabbitMQ_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração")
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
	capRepo := NewPostgresCaptureRepository(pool)
	docRepo := NewPostgresDocumentRepository(pool)

	var userID string
	err = pool.QueryRow(ctx, `
		INSERT INTO users (email, name, email_verified) VALUES ('integ-capture@osknow.dev', 'Capture Tester', true)
		ON CONFLICT (LOWER(email)) DO UPDATE SET name = EXCLUDED.name
		RETURNING id::text
	`).Scan(&userID)
	if err != nil {
		t.Fatalf("falha ao criar usuário: %v", err)
	}

	ws, err := wsRepo.CreateWorkspace(ctx, domain.CreateWorkspaceParams{
		Name: "Capture Integ WS", Slug: "integ-cap-ws-" + time.Now().Format("150405.000"), OwnerUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar workspace: %v", err)
	}
	col, err := kRepo.CreateCollection(ctx, domain.CreateCollectionParams{
		WorkspaceID: ws.ID, Name: "Col Cap", CreatedByUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar coleção: %v", err)
	}
	nb, err := kRepo.CreateNotebook(ctx, domain.CreateNotebookParams{
		WorkspaceID: ws.ID, CollectionID: col.ID, Name: "NB Cap", CreatedByUserID: userID,
	})
	if err != nil {
		t.Fatalf("falha ao criar caderno: %v", err)
	}

	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `UPDATE documents SET deleted_at = now() WHERE workspace_id = $1`, ws.ID)
	})

	// 1. Primeira captura -> v1
	res1, err := capRepo.UpsertClipperCapture(ctx, domain.ClipperCaptureParams{
		WorkspaceID:  ws.ID,
		NotebookID:   nb.ID,
		AuthorUserID: userID,
		Title:        "Artigo",
		Content:      "Corpo v1",
		SourceURL:    "https://osknow.dev/docs",
		Origin:       "clipper",
		Tags:         []string{"go"},
	})
	if err != nil || res1.IsRecapture || res1.Document.CurrentVersion != 1 {
		t.Fatalf("esperava captura v1, obtido res=%+v err=%v", res1, err)
	}

	// 2. Recaptura -> v2 preservando v1
	res2, err := capRepo.UpsertClipperCapture(ctx, domain.ClipperCaptureParams{
		WorkspaceID:  ws.ID,
		NotebookID:   nb.ID,
		AuthorUserID: userID,
		Title:        "Artigo v2",
		Content:      "Corpo v2",
		SourceURL:    "https://osknow.dev/docs",
		Origin:       "clipper",
		Tags:         []string{"go", "v2"},
	})
	if err != nil || !res2.IsRecapture || res2.Document.CurrentVersion != 2 {
		t.Fatalf("esperava recaptura v2, obtido res=%+v err=%v", res2, err)
	}

	versions, err := docRepo.ListDocumentVersions(ctx, ws.ID, res1.Document.ID)
	if err != nil || len(versions) != 2 {
		t.Fatalf("esperava 2 versões preservadas, obtido len=%d err=%v", len(versions), err)
	}

	// 3. Import batch + jobs
	batch, jobs, err := capRepo.CreateImportBatchAndJobs(ctx, domain.CreateImportBatchParams{
		WorkspaceID: ws.ID, NotebookID: nb.ID, CreatedBy: userID, TotalItems: 1,
	}, []domain.CreateImportJobParams{
		{
			WorkspaceID: ws.ID, NotebookID: nb.ID, Filename: "nota.md", ContentType: "text/markdown",
			Extension: ".md", SizeBytes: 12, SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			StorageKey:    ws.ID + "/originals/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
			CorrelationID: "integ-corr-1",
		},
	})
	if err != nil || len(jobs) != 1 {
		t.Fatalf("falha ao criar batch/jobs: batch=%+v err=%v", batch, err)
	}

	// 4. ListImportBatches + RetryImportJob (erro -> pendente; pendente -> idempotente)
	listed, err := capRepo.ListImportBatches(ctx, ws.ID, 50)
	if err != nil || len(listed) != 1 {
		t.Fatalf("esperava 1 lote em ListImportBatches, obtido len=%d err=%v", len(listed), err)
	}

	if _, err := pool.Exec(ctx, `UPDATE import_jobs SET status = 'erro', error_message = 'erro teste' WHERE id = $1`, jobs[0].ID); err != nil {
		t.Fatalf("falha ao simular erro no job: %v", err)
	}
	retryErr, err := capRepo.RetryImportJob(ctx, ws.ID, batch.ID, jobs[0].ID)
	if err != nil || !retryErr.Requeued || retryErr.Job.Status != domain.ImportStatusPending {
		t.Fatalf("esperava requeued=true após erro, obtido %+v err=%v", retryErr, err)
	}
	retryIdempotent, err := capRepo.RetryImportJob(ctx, ws.ID, batch.ID, jobs[0].ID)
	if err != nil || retryIdempotent.Requeued {
		t.Fatalf("esperava idempotência requeued=false em job pendente, obtido %+v err=%v", retryIdempotent, err)
	}

	// 5. RabbitMQ real (se TEST_RABBITMQ_URL estiver definido)
	if amqpURL := os.Getenv("TEST_RABBITMQ_URL"); amqpURL != "" {
		pub, err := NewRabbitMQPublisher(amqpURL, "osknow.ingestion.jobs.test")
		if err != nil {
			t.Fatalf("falha ao conectar no RabbitMQ: %v", err)
		}
		defer func() { _ = pub.Close() }()

		if err := pub.PublishIngestionJob(ctx, domain.IngestionJobMessage{
			JobID: jobs[0].ID, BatchID: batch.ID, WorkspaceID: ws.ID, NotebookID: nb.ID,
			UserID: userID, Filename: jobs[0].Filename, Extension: jobs[0].Extension,
			SizeBytes: jobs[0].SizeBytes, SHA256: jobs[0].SHA256, StorageKey: jobs[0].StorageKey,
			CorrelationID: "integ-corr-1",
		}); err != nil {
			t.Fatalf("falha ao publicar no RabbitMQ: %v", err)
		}
	}
}
