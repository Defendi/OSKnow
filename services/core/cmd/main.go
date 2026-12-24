package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/infrastructure"
	"github.com/osknow/osknow/services/core/internal/presentation"
	"github.com/osknow/osknow/services/shared/audit"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/httpx"
	"github.com/osknow/osknow/services/shared/migrate"
	"github.com/osknow/osknow/services/shared/storage"
)

var requiredEnv = []string{
	"DATABASE_URL",
	"RABBITMQ_URL",
}

func resolveMigrationsDir() string {
	if dir := strings.TrimSpace(os.Getenv("MIGRATIONS_DIR")); dir != "" {
		return dir
	}
	if info, err := os.Stat("/app/migrations"); err == nil && info.IsDir() {
		return "/app/migrations"
	}
	return "./migrations"
}

func main() {
	cfg, err := config.LoadServiceConfig("core", requiredEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "startup failed: %v\n", err)
		os.Exit(1)
	}

	logger := httpx.NewLogger(cfg.ServiceName, cfg.LogLevel)

	migCtx, migCancel := context.WithTimeout(context.Background(), 30*time.Second)
	migRes, err := migrate.RunDir(migCtx, cfg.Require("DATABASE_URL"), resolveMigrationsDir())
	migCancel()
	if err != nil {
		logger.Error("database migration failed", "error", err)
		os.Exit(1)
	}
	logger.Info("database migrations verified", "applied", len(migRes.Applied), "skipped", len(migRes.Skipped))

	poolCtx, poolCancel := context.WithTimeout(context.Background(), 10*time.Second)
	pool, err := pgxpool.New(poolCtx, cfg.Require("DATABASE_URL"))
	poolCancel()
	if err != nil {
		logger.Error("failed to create postgres pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	storageCfg := storage.LoadConfigFromEnv()
	storageAdapter, err := storage.NewStorageAdapter(storageCfg)
	if err != nil {
		logger.Error("failed to initialize storage adapter", "driver", storageCfg.Driver, "error", err)
		os.Exit(1)
	}
	logger.Info("storage adapter initialized", "driver", storageCfg.Driver)

	queueName := strings.TrimSpace(os.Getenv("INGESTION_QUEUE_NAME"))
	if queueName == "" {
		queueName = "osknow.ingestion.jobs"
	}
	rabbitPub, err := infrastructure.NewRabbitMQPublisher(cfg.Require("RABBITMQ_URL"), queueName)
	if err != nil {
		logger.Error("failed to initialize rabbitmq publisher", "error", err)
		os.Exit(1)
	}
	defer func() { _ = rabbitPub.Close() }()
	logger.Info("rabbitmq publisher initialized", "queue", queueName)

	auditPub, err := audit.NewAsyncRabbitPublisher(cfg.Require("RABBITMQ_URL"), audit.DefaultQueueName, logger)
	if err != nil {
		logger.Warn("audit publisher disabled", "error", err)
	} else {
		defer func() { _ = auditPub.Close() }()
	}

	maxImportBytes := application.DefaultMaxImportFileBytes
	if rawMax := strings.TrimSpace(os.Getenv("MAX_IMPORT_FILE_BYTES")); rawMax != "" {
		parsed, parseErr := strconv.ParseInt(rawMax, 10, 64)
		if parseErr != nil || parsed <= 0 {
			logger.Error("invalid MAX_IMPORT_FILE_BYTES", "value", rawMax)
			os.Exit(1)
		}
		maxImportBytes = parsed
	}

	maxAttachmentBytes := application.DefaultMaxAttachmentBytes
	if rawAtt := strings.TrimSpace(os.Getenv("MAX_ATTACHMENT_BYTES")); rawAtt != "" {
		parsed, parseErr := strconv.ParseInt(rawAtt, 10, 64)
		if parseErr != nil || parsed <= 0 {
			logger.Error("invalid MAX_ATTACHMENT_BYTES", "value", rawAtt)
			os.Exit(1)
		}
		maxAttachmentBytes = parsed
	} else if maxImportBytes > 0 {
		maxAttachmentBytes = maxImportBytes
	}

	wsRepo := infrastructure.NewPostgresWorkspaceRepository(pool)
	kRepo := infrastructure.NewPostgresKnowledgeRepository(pool)
	docRepo := infrastructure.NewPostgresDocumentRepository(pool)
	capRepo := infrastructure.NewPostgresCaptureRepository(pool)
	libRepo := infrastructure.NewPostgresLibraryRepository(pool, docRepo)
	qRepo := infrastructure.NewPostgresQuotaRepository(pool)
	tplRepo := infrastructure.NewPostgresTemplateRepository(pool)
	prodRepo := infrastructure.NewPostgresProductivityRepository(pool)
	shareRepo := infrastructure.NewPostgresShareRepository(pool)
	ecoRepo := infrastructure.NewPostgresEcosystemRepository(pool)
	ssrfValidator := infrastructure.NewSSRFValidatorFromEnv()
	secretCipher, err := infrastructure.NewSecretCipherFromEnv()
	if err != nil {
		logger.Error("failed to initialize webhook secret cipher", "error", err)
		os.Exit(1)
	}
	tokens := infrastructure.NewSecureTokenGenerator()

	trashRetentionDays := application.DefaultTrashRetentionDays
	if rawTrash := strings.TrimSpace(os.Getenv("TRASH_RETENTION_DAYS")); rawTrash != "" {
		if parsed, parseErr := strconv.Atoi(rawTrash); parseErr == nil && parsed > 0 {
			trashRetentionDays = parsed
		}
	}

	defaultStorageQuota := application.DefaultStorageLimitBytes
	if rawQ := strings.TrimSpace(os.Getenv("DEFAULT_STORAGE_LIMIT_BYTES")); rawQ != "" {
		if parsed, parseErr := strconv.ParseInt(rawQ, 10, 64); parseErr == nil && parsed > 0 {
			defaultStorageQuota = parsed
		}
	}
	defaultDocsQuota := application.DefaultDocumentsLimit
	if rawD := strings.TrimSpace(os.Getenv("DEFAULT_DOCUMENTS_LIMIT")); rawD != "" {
		if parsed, parseErr := strconv.ParseInt(rawD, 10, 64); parseErr == nil && parsed > 0 {
			defaultDocsQuota = parsed
		}
	}

	wsSvc := application.NewWorkspaceService(wsRepo, tokens)
	kSvc := application.NewKnowledgeService(wsRepo, kRepo)
	qSvc := application.NewQuotaService(wsRepo, qRepo, defaultStorageQuota, defaultDocsQuota)
	prodSvc := application.NewProductivityService(wsRepo, kSvc, kRepo, docRepo, prodRepo, trashRetentionDays).
		WithQuotaChecker(qSvc).
		WithIndexer(rabbitPub)
	if del, ok := storageAdapter.(application.StorageDeleter); ok {
		prodSvc = prodSvc.WithStorageDeleter(del)
	}
	docSvc := application.NewDocumentService(kSvc, docRepo).
		WithIndexer(rabbitPub).
		WithQuotaChecker(qSvc).
		WithProductivity(prodSvc).
		WithWebhookPublisher(rabbitPub)
	capSvc := application.NewCaptureService(kSvc, capRepo, storageAdapter, rabbitPub, maxImportBytes).WithIndexer(rabbitPub).WithQuotaChecker(qSvc)
	libSvc := application.NewLibraryService(kSvc, docRepo, libRepo, storageAdapter, rabbitPub).WithQuotaChecker(qSvc)
	tplSvc := application.NewTemplateService(wsRepo, tplRepo).WithQuotaChecker(qSvc)
	attSvc := application.NewAttachmentService(kSvc, wsRepo, docRepo, tplRepo, storageAdapter, maxAttachmentBytes).WithQuotaChecker(qSvc)
	exportSvc := application.NewExportService(wsRepo, kSvc, kRepo, docRepo, tplRepo, storageAdapter, infrastructure.NewExportRenderer())
	shareSvc := application.NewShareService(wsRepo, kSvc, docRepo, shareRepo, storageAdapter)
	webhookSvc := application.NewWebhookService(wsRepo, ecoRepo, ssrfValidator, secretCipher)
	scheduleSvc := application.NewScheduleService(wsRepo, kSvc, docRepo, ecoRepo, ssrfValidator)

	purgeCtx, purgeCancel := context.WithCancel(context.Background())
	defer purgeCancel()
	go func() {
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-purgeCtx.Done():
				return
			case <-ticker.C:
				runCtx, cancel := context.WithTimeout(purgeCtx, 2*time.Minute)
				purged, purgeErr := prodSvc.PurgeExpiredTrash(runCtx)
				cancel()
				if purgeErr != nil {
					logger.Warn("trash_purge_failed", "error", purgeErr)
				} else if purged > 0 {
					logger.Info("trash_purge_completed", "purged_documents", purged, "retention_days", trashRetentionDays)
				}
			}
		}
	}()

	wsHandler := presentation.NewWorkspaceHandler(wsSvc, logger)
	kHandler := presentation.NewKnowledgeHandler(kSvc, logger)
	docHandler := presentation.NewDocumentHandler(docSvc, logger)
	capHandler := presentation.NewCaptureHandler(capSvc, logger)
	libHandler := presentation.NewLibraryHandler(libSvc, logger)
	qHandler := presentation.NewQuotaHandler(qSvc, logger)
	tplHandler := presentation.NewTemplateHandler(tplSvc, attSvc, logger)
	prodHandler := presentation.NewProductivityHandler(prodSvc, logger)
	portHandler := presentation.NewPortabilityHandler(exportSvc, shareSvc, logger)
	ecoHandler := presentation.NewEcosystemHandler(webhookSvc, scheduleSvc, logger)
	internalImportsHandler := presentation.NewInternalImportsHandler(libSvc, logger)

	checks := map[string]health.DependencyCheck{
		"postgres": func(checkCtx context.Context) error {
			return pool.Ping(checkCtx)
		},
		"rabbitmq": func(checkCtx context.Context) error {
			return rabbitPub.Ping(checkCtx)
		},
	}

	router := presentation.NewRouter(checks, presentation.RouterHandlers{
		Workspace:       wsHandler,
		Knowledge:       kHandler,
		Document:        docHandler,
		Capture:         capHandler,
		Library:         libHandler,
		Quota:           qHandler,
		Template:        tplHandler,
		Productivity:    prodHandler,
		Portability:     portHandler,
		Ecosystem:       ecoHandler,
		InternalImports: internalImportsHandler,
		AuditPublisher:  auditPub,
	}, logger)

	if err := httpx.ServeWithGracefulShutdown(cfg.Port, router, logger); err != nil {
		logger.Error("server exited with error", "error", err)
		os.Exit(1)
	}
}
