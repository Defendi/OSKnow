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
	Workspace      *WorkspaceHandler
	Knowledge      *KnowledgeHandler
	Document       *DocumentHandler
	Capture        *CaptureHandler
	Library        *LibraryHandler
	Quota          *QuotaHandler
	AuditPublisher audit.Publisher
}

// NewRouter configura as rotas HTTP do serviço core.
func NewRouter(checks map[string]health.DependencyCheck, handlers RouterHandlers, logger *slog.Logger) http.Handler {
	reg := metrics.NewRegistry("core")
	rootMux := http.NewServeMux()
	rootMux.HandleFunc("/health", health.Handler("core", checks, 1500*time.Millisecond))
	rootMux.HandleFunc("/metrics", reg.Handler())

	if handlers.Workspace != nil || handlers.Knowledge != nil || handlers.Document != nil || handlers.Capture != nil || handlers.Library != nil || handlers.Quota != nil {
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

		writeGuard := health.WriteGuard(checks["postgres"])
		rootMux.Handle("/api/", writeGuard(AuditMiddleware(handlers.AuditPublisher, RequireUserContext(logger, apiMux))))
	}

	return reg.Middleware(rootMux)
}
