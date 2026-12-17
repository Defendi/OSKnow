package presentation

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/osknow/osknow/services/shared/health"
)

// NewRouter configura as rotas HTTP do serviço core.
func NewRouter(checks map[string]health.DependencyCheck, handler *WorkspaceHandler, logger *slog.Logger) http.Handler {
	rootMux := http.NewServeMux()
	rootMux.HandleFunc("/health", health.Handler("core", checks, 1500*time.Millisecond))

	if handler != nil {
		apiMux := http.NewServeMux()
		apiMux.HandleFunc("GET /api/v1/workspaces", handler.ListWorkspaces)
		apiMux.HandleFunc("POST /api/v1/workspaces", handler.CreateWorkspace)
		apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}", handler.GetWorkspace)
		apiMux.HandleFunc("GET /api/v1/workspaces/{workspaceID}/members", handler.ListMembers)
		apiMux.HandleFunc("PATCH /api/v1/workspaces/{workspaceID}/members/{memberUserID}", handler.UpdateMemberRole)
		apiMux.HandleFunc("DELETE /api/v1/workspaces/{workspaceID}/members/{memberUserID}", handler.RemoveMember)
		apiMux.HandleFunc("POST /api/v1/workspaces/{workspaceID}/invitations", handler.CreateInvitation)
		apiMux.HandleFunc("POST /api/v1/invitations/accept", handler.AcceptInvitation)

		rootMux.Handle("/api/", RequireUserContext(logger, apiMux))
	}

	return rootMux
}
