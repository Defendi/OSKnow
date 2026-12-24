package presentation

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/osknow/osknow/services/shared/audit"
	"github.com/osknow/osknow/services/shared/health"
	"github.com/osknow/osknow/services/shared/metrics"
)

// RouterHandlers agrupa os handlers de domínio registrados no roteador do core.
type RouterHandlers struct {
	Workspace       *WorkspaceHandler
	Knowledge       *KnowledgeHandler
	Document        *DocumentHandler
	Capture         *CaptureHandler
	Library         *LibraryHandler
	Quota           *QuotaHandler
	Template        *TemplateHandler
	Productivity    *ProductivityHandler
	Portability     *PortabilityHandler
	Ecosystem       *EcosystemHandler
	InternalImports *InternalImportsHandler
	AuditPublisher  audit.Publisher
}

// NewRouter configura as rotas HTTP do serviço core.
func NewRouter(checks map[string]health.DependencyCheck, handlers RouterHandlers, logger *slog.Logger) http.Handler {
	reg := metrics.NewRegistry("core")
	rootMux := http.NewServeMux()
	rootMux.HandleFunc("/health", health.Handler("core", checks, 1500*time.Millisecond))
	rootMux.HandleFunc("/metrics", reg.Handler())

	// Rotas internas de serviço-para-serviço (fora de /api/, não expostas no gateway).
	if handlers.InternalImports != nil {
		rootMux.HandleFunc("POST /internal/imports/cleanup", handlers.InternalImports.CleanupImport)
	}

	// Rotas públicas de compartilhamento somente-leitura (fora de RequireUserContext).
	if handlers.Portability != nil {
		rootMux.HandleFunc("GET /api/v1/public/share/{token}", handlers.Portability.GetPublicSharedDocument)
		rootMux.HandleFunc("GET /api/v1/public/share/{token}/attachments/{attachmentID}", handlers.Portability.DownloadPublicSharedAttachment)
	}

	if handlers.Workspace != nil || handlers.Knowledge != nil || handlers.Document != nil || handlers.Capture != nil || handlers.Library != nil || handlers.Quota != nil || handlers.Template != nil || handlers.Productivity != nil || handlers.Portability != nil || handlers.Ecosystem != nil {
		apiMux := http.NewServeMux()
		if handlers.Workspace != nil {
			apiMux.HandleFunc("GET /api/v1/workspaces", handlers.Workspace.ListWorkspaces)
			apiMux.HandleFunc("POST /api/v1/workspaces", handlers.Workspace.CreateWorkspace)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}", handlers.Workspace.GetWorkspace)
			apiMux.HandleFunc("PATCH /api/v1/workspaces/{workspaceID}", handlers.Workspace.UpdateWorkspace)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}", handlers.Workspace.DeleteWorkspace)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/members", handlers.Workspace.ListMembers)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/members", handlers.Workspace.AddMember)
			apiMux.HandleFunc("PATCH /api/v1/workspaces/{workspaceID}/members/{memberUserID}", handlers.Workspace.UpdateMemberRole)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/members/{memberUserID}", handlers.Workspace.RemoveMember)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/invitations", handlers.Workspace.CreateInvitation)
			apiMux.HandleFunc("POST /api/v1/invitations/accept", handlers.Workspace.AcceptInvitation)
		}
		if handlers.Knowledge != nil {
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/collections", handlers.Knowledge.ListCollections)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/collections", handlers.Knowledge.CreateCollection)
			apiMux.HandleFunc("PATCH /api/v1/workspaces/{workspaceID}/collections/{collectionID}", handlers.Knowledge.UpdateCollection)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/collections/{collectionID}", handlers.Knowledge.DeleteCollection)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/notebooks", handlers.Knowledge.ListNotebooks)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/notebooks", handlers.Knowledge.CreateNotebook)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}", handlers.Knowledge.GetNotebook)
			apiMux.HandleFunc("PATCH /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}", handlers.Knowledge.UpdateNotebook)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}", handlers.Knowledge.DeleteNotebook)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/collections/{collectionID}/permissions", handlers.Knowledge.ListCollectionPermissions)
			apiMux.HandleFunc("PUT /api/v1/workspaces/{workspaceID}/collections/{collectionID}/permissions", handlers.Knowledge.SetCollectionPermission)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/collections/{collectionID}/permissions/{targetUserID}", handlers.Knowledge.RemoveCollectionPermission)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/permissions", handlers.Knowledge.ListNotebookPermissions)
			apiMux.HandleFunc("PUT /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/permissions", handlers.Knowledge.SetNotebookPermission)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/permissions/{targetUserID}", handlers.Knowledge.RemoveNotebookPermission)
		}
		if handlers.Document != nil {
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/documents", handlers.Document.ListDocuments)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/documents", handlers.Document.CreateDocument)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}", handlers.Document.GetDocument)
			apiMux.HandleFunc("PUT /api/v1/workspaces/{workspaceID}/documents/{documentID}", handlers.Document.UpdateDocument)
			apiMux.HandleFunc("PATCH /api/v1/workspaces/{workspaceID}/documents/{documentID}", handlers.Document.UpdateDocument)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions", handlers.Document.UpdateDocument)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}", handlers.Document.DeleteDocument)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions", handlers.Document.ListDocumentVersions)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/{versionNumber}", handlers.Document.GetDocumentVersion)
		}
		if handlers.Capture != nil {
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/clipper/captures", handlers.Capture.SubmitClipperCapture)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/notebooks/{notebookID}/imports", handlers.Capture.CreateBatchImport)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/imports", handlers.Capture.ListImportBatches)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/imports/{batchID}", handlers.Capture.GetImportBatch)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/imports/{batchID}/jobs/{jobID}/retry", handlers.Capture.RetryImportJob)
		}
		if handlers.Library != nil {
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/move", handlers.Library.MoveDocumentsBatch)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/move", handlers.Library.MoveDocument)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/diff", handlers.Library.DiffDocumentVersions)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/{versionNumber}/restore", handlers.Library.RestoreDocumentVersion)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/relations", handlers.Library.ListRelations)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/relations", handlers.Library.CreateRelation)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/relations/{relationID}", handlers.Library.DeleteRelation)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/original", handlers.Library.DownloadOriginal)
		}
		if handlers.Quota != nil {
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/quota", handlers.Quota.GetQuota)
			apiMux.HandleFunc("PUT /api/v1/workspaces/{workspaceID}/quota", handlers.Quota.UpdateQuota)
		}
		if handlers.Template != nil {
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/templates", handlers.Template.ListTemplates)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/templates", handlers.Template.CreateTemplate)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/templates/{templateID}", handlers.Template.DeleteTemplate)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments", handlers.Template.ListAttachments)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments", handlers.Template.UploadAttachment)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments/{attachmentID}", handlers.Template.DownloadAttachment)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments/{attachmentID}/content", handlers.Template.DownloadAttachment)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments/{attachmentID}", handlers.Template.DeleteAttachment)
		}
		if handlers.Productivity != nil {
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/favorites", handlers.Productivity.ListFavorites)
			apiMux.HandleFunc("PUT /api/v1/workspaces/{workspaceID}/documents/{documentID}/favorite", handlers.Productivity.AddFavorite)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/favorite", handlers.Productivity.AddFavorite)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/favorite", handlers.Productivity.RemoveFavorite)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/recents", handlers.Productivity.ListRecents)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/recent", handlers.Productivity.RecordRecentAccess)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/trash", handlers.Productivity.ListTrash)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/trash/{documentID}/restore", handlers.Productivity.RestoreTrashDocument)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/restore", handlers.Productivity.RestoreTrashDocument)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/trash/{documentID}", handlers.Productivity.HardDeleteTrashDocument)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/permanent", handlers.Productivity.HardDeleteTrashDocument)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/backlinks", handlers.Productivity.GetDocumentBacklinks)
		}
		if handlers.Portability != nil {
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/exports", handlers.Portability.ExportDocuments)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/export", handlers.Portability.ExportDocuments)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links", handlers.Portability.ListShareLinks)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links", handlers.Portability.CreateShareLink)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links/{linkID}", handlers.Portability.RevokeShareLink)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/shares", handlers.Portability.ListShareLinks)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/shares", handlers.Portability.CreateShareLink)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/shares/{linkID}", handlers.Portability.RevokeShareLink)
		}
		if handlers.Ecosystem != nil {
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/webhooks", handlers.Ecosystem.ListWebhooks)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/webhooks", handlers.Ecosystem.CreateWebhook)
			apiMux.HandleFunc("PATCH /api/v1/workspaces/{workspaceID}/webhooks/{webhookID}", handlers.Ecosystem.UpdateWebhook)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/webhooks/{webhookID}", handlers.Ecosystem.DeleteWebhook)
			apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/webhooks/{webhookID}/test", handlers.Ecosystem.TestWebhook)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/webhooks/{webhookID}/deliveries", handlers.Ecosystem.ListWebhookDeliveries)

			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/recapture-schedule", handlers.Ecosystem.GetDocumentSchedule)
			apiMux.HandleFunc("PUT /api/v1/workspaces/{workspaceID}/documents/{documentID}/recapture-schedule", handlers.Ecosystem.UpsertDocumentSchedule)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/recapture-schedule", handlers.Ecosystem.DeleteDocumentSchedule)
			apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/schedule", handlers.Ecosystem.GetDocumentSchedule)
			apiMux.HandleFunc("PUT /api/v1/workspaces/{workspaceID}/documents/{documentID}/schedule", handlers.Ecosystem.UpsertDocumentSchedule)
			apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/schedule", handlers.Ecosystem.DeleteDocumentSchedule)
		}

		writeGuard := health.WriteGuard(checks["postgres"])
		rootMux.Handle("/api/", writeGuard(AuditMiddleware(handlers.AuditPublisher, RequireUserContext(logger, apiMux))))
	}

	return reg.Middleware(rootMux)
}
