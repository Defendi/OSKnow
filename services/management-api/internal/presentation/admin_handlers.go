package presentation

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/osknow/osknow/services/management-api/internal/application"
	"github.com/osknow/osknow/services/management-api/internal/domain"
)

const maxAdminJSONBytes = 1 << 20 // 1 MiB

// AdminHandler expõe os endpoints REST dos 5 módulos administrativos (/api/v1/admin/*).
type AdminHandler struct {
	service *application.AdminService
}

// NewAdminHandler instancia o handler administrativo.
func NewAdminHandler(service *application.AdminService) *AdminHandler {
	return &AdminHandler{service: service}
}

// ListUsers processa GET /api/v1/admin/users.
func (h *AdminHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			writeJSONError(w, http.StatusBadRequest, "parâmetro limit inválido")
			return
		}
		limit = v
	}
	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			writeJSONError(w, http.StatusBadRequest, "parâmetro offset inválido")
			return
		}
		offset = v
	}

	res, err := h.service.ListUsers(r.Context(), domain.ListUsersFilter{
		Query:    q.Get("q"),
		Provider: q.Get("provider"),
		Role:     q.Get("role"),
		Status:   q.Get("status"),
		Limit:    limit,
		Offset:   offset,
	})
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type updateUserStatusRequest struct {
	IsActive *bool `json:"is_active"`
}

// UpdateUserStatus processa PATCH /api/v1/admin/users/{userID}/status.
func (h *AdminHandler) UpdateUserStatus(w http.ResponseWriter, r *http.Request) {
	var req updateUserStatusRequest
	if err := decodeAdminJSON(w, r, &req); err != nil || req.IsActive == nil {
		writeJSONError(w, http.StatusBadRequest, "campo is_active obrigatório")
		return
	}
	userID := r.PathValue("userID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	user, err := h.service.UpdateUserStatus(r.Context(), actorID, corrID, userID, *req.IsActive)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}

// ListUserWorkspaces processa GET /api/v1/admin/users/{userID}/workspaces.
func (h *AdminHandler) ListUserWorkspaces(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	memberships, err := h.service.ListUserWorkspaces(r.Context(), userID)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"memberships": memberships})
}

type addUserWorkspaceRequest struct {
	WorkspaceID string `json:"workspace_id"`
	Role        string `json:"role"`
}

// AddUserToWorkspace processa POST /api/v1/admin/users/{userID}/workspaces.
func (h *AdminHandler) AddUserToWorkspace(w http.ResponseWriter, r *http.Request) {
	var req addUserWorkspaceRequest
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	userID := r.PathValue("userID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	m, err := h.service.AddUserToWorkspace(r.Context(), actorID, corrID, userID, req.WorkspaceID, req.Role)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"membership": m})
}

type updateUserWorkspaceRoleRequest struct {
	Role string `json:"role"`
}

// UpdateUserWorkspaceRole processa PATCH /api/v1/admin/users/{userID}/workspaces/{workspaceID}.
func (h *AdminHandler) UpdateUserWorkspaceRole(w http.ResponseWriter, r *http.Request) {
	var req updateUserWorkspaceRoleRequest
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	userID := r.PathValue("userID")
	workspaceID := r.PathValue("workspaceID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	m, err := h.service.UpdateUserWorkspaceRole(r.Context(), actorID, corrID, userID, workspaceID, req.Role)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"membership": m})
}

// RemoveUserFromWorkspace processa DELETE /api/v1/admin/users/{userID}/workspaces/{workspaceID}.
func (h *AdminHandler) RemoveUserFromWorkspace(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("userID")
	workspaceID := r.PathValue("workspaceID")
	force := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("force")), "true")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	if err := h.service.RemoveUserFromWorkspace(r.Context(), actorID, corrID, userID, workspaceID, force); err != nil {
		handleAdminError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListQuotas processa GET /api/v1/admin/quotas.
func (h *AdminHandler) ListQuotas(w http.ResponseWriter, r *http.Request) {
	quotas, err := h.service.ListQuotas(r.Context())
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"quotas": quotas})
}

// UpdateQuota processa PUT /api/v1/admin/quotas/{workspaceID}.
func (h *AdminHandler) UpdateQuota(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateQuotaInput
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	res, err := h.service.UpdateQuota(r.Context(), actorID, corrID, workspaceID, req)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ListWorkspaces processa GET /api/v1/admin/workspaces.
func (h *AdminHandler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.service.ListWorkspaces(r.Context(), domain.ListWorkspacesFilter{
		Query:  q.Get("q"),
		Status: q.Get("status"),
	})
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": list})
}

// CreateWorkspace processa POST /api/v1/admin/workspaces.
func (h *AdminHandler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateAdminWorkspaceInput
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	ws, err := h.service.CreateWorkspace(r.Context(), actorID, corrID, req)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"workspace": ws})
}

// UpdateWorkspace processa PATCH /api/v1/admin/workspaces/{workspaceID}.
func (h *AdminHandler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateAdminWorkspaceInput
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	ws, err := h.service.UpdateWorkspace(r.Context(), actorID, corrID, workspaceID, req)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

type updateWorkspaceStatusRequest struct {
	Status string `json:"status"`
}

// UpdateWorkspaceStatus processa PATCH /api/v1/admin/workspaces/{workspaceID}/status.
func (h *AdminHandler) UpdateWorkspaceStatus(w http.ResponseWriter, r *http.Request) {
	var req updateWorkspaceStatusRequest
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	ws, err := h.service.UpdateWorkspaceStatus(r.Context(), actorID, corrID, workspaceID, req.Status)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

// GetWorkspaceImpact processa GET /api/v1/admin/workspaces/{workspaceID}/impact.
func (h *AdminHandler) GetWorkspaceImpact(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.PathValue("workspaceID")
	imp, err := h.service.GetWorkspaceImpact(r.Context(), workspaceID)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, imp)
}

// ListWorkspaceMembers processa GET /api/v1/admin/workspaces/{workspaceID}/members.
func (h *AdminHandler) ListWorkspaceMembers(w http.ResponseWriter, r *http.Request) {
	workspaceID := r.PathValue("workspaceID")
	members, err := h.service.ListWorkspaceMembers(r.Context(), workspaceID)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

type deleteWorkspaceRequest struct {
	ConfirmName string `json:"confirm_name"`
}

// DeleteWorkspace processa DELETE /api/v1/admin/workspaces/{workspaceID}.
func (h *AdminHandler) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	var req deleteWorkspaceRequest
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	workspaceID := r.PathValue("workspaceID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	if err := h.service.DeleteWorkspace(r.Context(), actorID, corrID, workspaceID, req.ConfirmName); err != nil {
		handleAdminError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListConnections processa GET /api/v1/admin/connections.
func (h *AdminHandler) ListConnections(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	list, err := h.service.ListConnections(r.Context(), domain.ListConnectionsFilter{
		Type:        q.Get("type"),
		WorkspaceID: q.Get("workspace_id"),
		Status:      q.Get("status"),
		Scope:       q.Get("scope"),
	})
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"connections": list})
}

// CreateConnection processa POST /api/v1/admin/connections.
func (h *AdminHandler) CreateConnection(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateConnectionInput
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	res, err := h.service.CreateConnection(r.Context(), actorID, corrID, req)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, res)
}

// RevokeConnection processa POST /api/v1/admin/connections/{type}/{id}/revoke e DELETE /api/v1/admin/connections/{type}/{id}.
func (h *AdminHandler) RevokeConnection(w http.ResponseWriter, r *http.Request) {
	connType := r.PathValue("type")
	connID := r.PathValue("id")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	res, err := h.service.RevokeConnection(r.Context(), actorID, corrID, connType, connID)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// GetUsabilityAnalytics processa GET /api/v1/admin/analytics/usability.
func (h *AdminHandler) GetUsabilityAnalytics(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	res, err := h.service.GetUsabilityAnalytics(r.Context(), q.Get("from"), q.Get("to"), q.Get("workspace_id"))
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// ListWebhooks processa GET /api/v1/admin/webhooks.
func (h *AdminHandler) ListWebhooks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	var active *bool
	if raw := strings.TrimSpace(strings.ToLower(q.Get("active"))); raw != "" {
		if raw == "true" || raw == "1" {
			v := true
			active = &v
		} else if raw == "false" || raw == "0" {
			v := false
			active = &v
		} else {
			writeJSONError(w, http.StatusBadRequest, "parâmetro active inválido")
			return
		}
	}
	items, err := h.service.ListWebhooks(r.Context(), domain.ListAdminWebhooksFilter{
		WorkspaceID: q.Get("workspace_id"),
		Active:      active,
	})
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": items})
}

// UpdateWebhook processa PATCH /api/v1/admin/webhooks/{webhookID}.
func (h *AdminHandler) UpdateWebhook(w http.ResponseWriter, r *http.Request) {
	var req domain.UpdateAdminWebhookInput
	if err := decodeAdminJSON(w, r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	webhookID := r.PathValue("webhookID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	updated, err := h.service.UpdateWebhook(r.Context(), actorID, corrID, webhookID, req)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhook": updated})
}

// DeleteWebhook processa DELETE /api/v1/admin/webhooks/{webhookID}.
func (h *AdminHandler) DeleteWebhook(w http.ResponseWriter, r *http.Request) {
	webhookID := r.PathValue("webhookID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	if err := h.service.DeleteWebhook(r.Context(), actorID, corrID, webhookID); err != nil {
		handleAdminError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListWebhookDeliveries processa GET /api/v1/admin/webhooks/{webhookID}/deliveries.
func (h *AdminHandler) ListWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	webhookID := r.PathValue("webhookID")
	limit := 50
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			writeJSONError(w, http.StatusBadRequest, "parâmetro limit inválido")
			return
		}
		limit = v
	}
	deliveries, err := h.service.ListWebhookDeliveries(r.Context(), webhookID, limit)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deliveries": deliveries})
}

// ListImports processa GET /api/v1/admin/imports.
func (h *AdminHandler) ListImports(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit := 50
	if raw := strings.TrimSpace(q.Get("limit")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v <= 0 {
			writeJSONError(w, http.StatusBadRequest, "parâmetro limit inválido")
			return
		}
		if v > 200 {
			v = 200
		}
		limit = v
	}
	offset := 0
	if raw := strings.TrimSpace(q.Get("offset")); raw != "" {
		v, err := strconv.Atoi(raw)
		if err != nil || v < 0 {
			writeJSONError(w, http.StatusBadRequest, "parâmetro offset inválido")
			return
		}
		offset = v
	}

	res, err := h.service.ListImports(r.Context(), domain.ListAdminImportsFilter{
		WorkspaceID: q.Get("workspace_id"),
		Status:      q.Get("status"),
		Query:       q.Get("q"),
		Limit:       limit,
		Offset:      offset,
	})
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// CancelImport processa POST /api/v1/admin/imports/{jobID}/cancel.
func (h *AdminHandler) CancelImport(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	res, err := h.service.CancelImport(r.Context(), actorID, corrID, jobID)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// DeleteImport processa DELETE /api/v1/admin/imports/{jobID}?delete_document=true|false.
func (h *AdminHandler) DeleteImport(w http.ResponseWriter, r *http.Request) {
	jobID := r.PathValue("jobID")
	deleteDocument := false
	if raw := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("delete_document"))); raw != "" {
		switch raw {
		case "true":
			deleteDocument = true
		case "false":
			deleteDocument = false
		default:
			writeJSONError(w, http.StatusBadRequest, "parâmetro delete_document inválido")
			return
		}
	}

	actorID := strings.TrimSpace(r.Header.Get("X-User-ID"))
	corrID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

	res, err := h.service.DeleteImport(r.Context(), actorID, corrID, jobID, deleteDocument)
	if err != nil {
		handleAdminError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func decodeAdminJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxAdminJSONBytes)
	defer func() { _ = r.Body.Close() }()

	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("conteúdo JSON adicional inesperado")
	}
	return nil
}

func handleAdminError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, domain.ErrSelfDeactivate), errors.Is(err, domain.ErrValidation):
		writeJSONError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrForbidden):
		writeJSONError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrNotFound):
		writeJSONError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrLastWorkspaceAdmin), errors.Is(err, domain.ErrConflict):
		writeJSONError(w, http.StatusConflict, err.Error())
	case errors.Is(err, domain.ErrUpstream):
		writeJSONError(w, http.StatusBadGateway, err.Error())
	default:
		writeJSONError(w, http.StatusInternalServerError, "erro interno ao processar requisição administrativa")
	}
}
