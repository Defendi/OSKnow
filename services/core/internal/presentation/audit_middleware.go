package presentation

import (
	"net/http"
	"strings"

	"github.com/osknow/osknow/services/shared/audit"
)

type auditResponseRecorder struct {
	http.ResponseWriter
	status int
}

func (r *auditResponseRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// AuditMiddleware publica eventos de auditoria assincronamente para mutações e negações no core.
func AuditMiddleware(pub audit.Publisher, next http.Handler) http.Handler {
	if pub == nil {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &auditResponseRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)

		wsID := extractCoreWorkspaceID(r.URL.Path)
		if wsID == "" {
			return
		}

		isWrite := r.Method == http.MethodPost || r.Method == http.MethodPut ||
			r.Method == http.MethodPatch || r.Method == http.MethodDelete
		isDenied := rec.status == http.StatusUnauthorized || rec.status == http.StatusForbidden
		if !isWrite && !isDenied {
			return
		}

		actorType := audit.ActorHuman
		authMethod := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Auth-Method")))
		switch authMethod {
		case "api_key":
			actorType = audit.ActorSystem
		case "mcp_token", "mcp":
			actorType = audit.ActorAgent
		}

		actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
		if actorID == "" {
			actorID = "anonymous"
		}

		outcome := audit.OutcomeSuccess
		switch {
		case rec.status == http.StatusUnauthorized || rec.status == http.StatusForbidden:
			outcome = audit.OutcomeDenied
		case rec.status >= 400:
			outcome = audit.OutcomeError
		}

		resType, resID, action := classifyCoreOperation(r.Method, r.URL.Path)
		pub.Publish(audit.AuditEvent{
			WorkspaceID:   wsID,
			ActorType:     actorType,
			ActorID:       actorID,
			ResourceType:  resType,
			ResourceID:    resID,
			Action:        action,
			Outcome:       outcome,
			CorrelationID: strings.TrimSpace(r.Header.Get("X-Correlation-ID")),
			Metadata: map[string]any{
				"method":      r.Method,
				"path":        r.URL.Path,
				"status_code": rec.status,
			},
		})
	})
}

func extractCoreWorkspaceID(path string) string {
	const prefix = "/api/v1/workspaces/"
	if !strings.HasPrefix(path, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(path, prefix)
	parts := strings.Split(rest, "/")
	if len(parts) < 1 {
		return ""
	}
	return strings.TrimSpace(parts[0])
}

func classifyCoreOperation(method, path string) (resourceType, resourceID, action string) {
	action = strings.ToLower(method) + " " + path
	trimmed := strings.TrimSuffix(path, "/")
	parts := strings.Split(trimmed, "/")

	switch {
	case strings.Contains(path, "/permissions"):
		resourceType = "permission"
		action = "permission." + strings.ToLower(method)
	case strings.Contains(path, "/members"):
		resourceType = "workspace_member"
		action = "member." + strings.ToLower(method)
		if len(parts) > 0 {
			resourceID = parts[len(parts)-1]
		}
	case strings.Contains(path, "/exports") || strings.HasSuffix(trimmed, "/export"):
		resourceType = "export"
		action = "export.execute"
		if len(parts) >= 5 && parts[3] == "workspaces" {
			resourceID = parts[4]
		}
	case strings.Contains(path, "/share-links") || strings.Contains(path, "/shares"):
		resourceType = "share_link"
		switch method {
		case http.MethodPost:
			action = "share_link.create"
		case http.MethodDelete:
			action = "share_link.revoke"
		default:
			action = "share_link." + strings.ToLower(method)
		}
		if len(parts) >= 6 && parts[4] == "documents" {
			resourceID = parts[5]
		}
	case strings.Contains(path, "/restore"):
		resourceType = "document"
		action = "document.restore"
	case strings.Contains(path, "/trash") && method == http.MethodDelete, strings.Contains(path, "/permanent") && method == http.MethodDelete:
		resourceType = "document"
		action = "document.hard_delete"
		if len(parts) >= 6 {
			resourceID = parts[5]
		}
	case strings.Contains(path, "/favorite"):
		resourceType = "document"
		action = "document.favorite." + strings.ToLower(method)
		if len(parts) >= 6 && parts[4] == "documents" {
			resourceID = parts[5]
		}
	case strings.Contains(path, "/move"):
		resourceType = "document"
		action = "document.move"
	case strings.Contains(path, "/relations"):
		resourceType = "document_relation"
		action = "relation." + strings.ToLower(method)
	case strings.Contains(path, "/documents"):
		resourceType = "document"
		action = "document." + strings.ToLower(method)
		if len(parts) >= 6 && parts[4] == "documents" {
			resourceID = parts[5]
		}
	case strings.Contains(path, "/notebooks"):
		resourceType = "notebook"
		action = "notebook." + strings.ToLower(method)
	case strings.Contains(path, "/collections"):
		resourceType = "collection"
		action = "collection." + strings.ToLower(method)
	case strings.Contains(path, "/imports"):
		resourceType = "import_batch"
		action = "import." + strings.ToLower(method)
	case strings.Contains(path, "/clipper"):
		resourceType = "clipper_capture"
		action = "clipper.capture"
	default:
		resourceType = "workspace"
		action = "workspace." + strings.ToLower(method)
		if len(parts) >= 5 && parts[3] == "workspaces" {
			resourceID = parts[4]
		}
	}
	return resourceType, resourceID, action
}
