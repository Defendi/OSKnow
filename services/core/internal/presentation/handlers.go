package presentation

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// WorkspaceUseCases define os casos de uso consumidos pelos handlers HTTP do core.
type WorkspaceUseCases interface {
	ListWorkspaces(ctx context.Context, userID string) ([]domain.Workspace, error)
	CreateWorkspace(ctx context.Context, userID, name string) (*domain.Workspace, error)
	CreateWorkspaceWithDescription(ctx context.Context, userID, name, description string) (*domain.Workspace, error)
	UpdateWorkspace(ctx context.Context, actorUserID, workspaceID, name, description string, isPlatformAdmin bool) (*domain.Workspace, error)
	DeleteWorkspace(ctx context.Context, actorUserID, workspaceID string) error
	GetWorkspace(ctx context.Context, userID, workspaceID string) (*domain.Workspace, error)
	ListMembers(ctx context.Context, userID, workspaceID string) ([]domain.WorkspaceMember, error)
	AddMember(ctx context.Context, actorUserID, workspaceID, email, targetUserID, role string, isPlatformAdmin bool) (*domain.WorkspaceMember, error)
	UpdateMemberRole(ctx context.Context, actorUserID, workspaceID, targetUserID, newRole string) (*domain.WorkspaceMember, error)
	RemoveMember(ctx context.Context, actorUserID, workspaceID, targetUserID string) error
	CreateInvitation(ctx context.Context, actorUserID, workspaceID, email, role string) (*domain.CreateInvitationResult, error)
	AcceptInvitation(ctx context.Context, userID, rawToken string) (*domain.WorkspaceMember, error)
}

// WorkspaceHandler expõe os endpoints REST de workspaces, membros e convites.
type WorkspaceHandler struct {
	service WorkspaceUseCases
	logger  *slog.Logger
}

// NewWorkspaceHandler instancia o handler HTTP de workspaces.
func NewWorkspaceHandler(service WorkspaceUseCases, logger *slog.Logger) *WorkspaceHandler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &WorkspaceHandler{
		service: service,
		logger:  logger,
	}
}

type createWorkspaceRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type updateWorkspaceRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

type updateMemberRoleRequest struct {
	Role string `json:"role"`
}

type createInvitationRequest struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

type acceptInvitationRequest struct {
	Token string `json:"token"`
}

// ListWorkspaces processa GET /api/v1/workspaces.
func (h *WorkspaceHandler) ListWorkspaces(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaces, err := h.service.ListWorkspaces(r.Context(), userID)
	if err != nil {
		h.handleDomainError(w, r, err, "list_workspaces")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspaces": workspaces})
}

// CreateWorkspace processa POST /api/v1/workspaces.
func (h *WorkspaceHandler) CreateWorkspace(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	var req createWorkspaceRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	ws, err := h.service.CreateWorkspaceWithDescription(r.Context(), userID, req.Name, req.Description)
	if err != nil {
		h.handleDomainError(w, r, err, "create_workspace")
		return
	}

	h.logger.Info("workspace_created", "user_id", userID, "workspace_id", ws.ID, "correlation_id", CorrelationIDFromContext(r.Context()))
	writeJSON(w, http.StatusCreated, map[string]any{"workspace": ws})
}

// UpdateWorkspace processa PATCH /api/v1/workspaces/{workspaceID}.
func (h *WorkspaceHandler) UpdateWorkspace(w http.ResponseWriter, r *http.Request) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req updateWorkspaceRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	ws, err := h.service.UpdateWorkspace(
		r.Context(),
		actorUserID,
		workspaceID,
		req.Name,
		req.Description,
		IsPlatformAdminFromContext(r.Context()),
	)
	if err != nil {
		h.handleDomainError(w, r, err, "update_workspace")
		return
	}

	h.logger.Info("workspace_updated",
		"user_id", actorUserID,
		"workspace_id", ws.ID,
		"correlation_id", CorrelationIDFromContext(r.Context()),
	)
	writeJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

// DeleteWorkspace processa DELETE /api/v1/workspaces/{workspaceID}.
func (h *WorkspaceHandler) DeleteWorkspace(w http.ResponseWriter, r *http.Request) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	if err := h.service.DeleteWorkspace(r.Context(), actorUserID, workspaceID); err != nil {
		h.handleDomainError(w, r, err, "delete_workspace")
		return
	}

	h.logger.Info("workspace_deleted",
		"user_id", actorUserID,
		"workspace_id", workspaceID,
		"correlation_id", CorrelationIDFromContext(r.Context()),
	)
	w.WriteHeader(http.StatusNoContent)
}

// GetWorkspace processa GET /api/v1/workspaces/{workspaceID}.
func (h *WorkspaceHandler) GetWorkspace(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	ws, err := h.service.GetWorkspace(r.Context(), userID, workspaceID)
	if err != nil {
		h.handleDomainError(w, r, err, "get_workspace")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"workspace": ws})
}

// ListMembers processa GET /api/v1/workspaces/{workspaceID}/members.
func (h *WorkspaceHandler) ListMembers(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	members, err := h.service.ListMembers(r.Context(), userID, workspaceID)
	if err != nil {
		h.handleDomainError(w, r, err, "list_members")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

type addMemberRequest struct {
	Email  string `json:"email"`
	UserID string `json:"user_id"`
	Role   string `json:"role"`
}

// AddMember processa POST /api/v1/workspaces/{workspaceID}/members.
func (h *WorkspaceHandler) AddMember(w http.ResponseWriter, r *http.Request) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req addMemberRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	member, err := h.service.AddMember(
		r.Context(),
		actorUserID,
		workspaceID,
		req.Email,
		req.UserID,
		req.Role,
		IsPlatformAdminFromContext(r.Context()),
	)
	if err != nil {
		h.handleDomainError(w, r, err, "add_member")
		return
	}

	h.logger.Info("workspace_member_added",
		"actor_user_id", actorUserID,
		"workspace_id", workspaceID,
		"target_user_id", member.UserID,
		"role", member.Role,
		"correlation_id", CorrelationIDFromContext(r.Context()),
	)
	writeJSON(w, http.StatusCreated, map[string]any{"member": member})
}

// UpdateMemberRole processa PATCH /api/v1/workspaces/{workspaceID}/members/{memberUserID}.
func (h *WorkspaceHandler) UpdateMemberRole(w http.ResponseWriter, r *http.Request) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	targetUserID := r.PathValue("memberUserID")

	var req updateMemberRoleRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	member, err := h.service.UpdateMemberRole(r.Context(), actorUserID, workspaceID, targetUserID, req.Role)
	if err != nil {
		h.handleDomainError(w, r, err, "update_member_role")
		return
	}

	h.logger.Info("workspace_member_role_updated",
		"actor_user_id", actorUserID,
		"workspace_id", workspaceID,
		"target_user_id", targetUserID,
		"role", member.Role,
		"correlation_id", CorrelationIDFromContext(r.Context()),
	)
	writeJSON(w, http.StatusOK, map[string]any{"member": member})
}

// RemoveMember processa DELETE /api/v1/workspaces/{workspaceID}/members/{memberUserID}.
func (h *WorkspaceHandler) RemoveMember(w http.ResponseWriter, r *http.Request) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")
	targetUserID := r.PathValue("memberUserID")

	if err := h.service.RemoveMember(r.Context(), actorUserID, workspaceID, targetUserID); err != nil {
		h.handleDomainError(w, r, err, "remove_member")
		return
	}

	h.logger.Info("workspace_member_removed",
		"actor_user_id", actorUserID,
		"workspace_id", workspaceID,
		"target_user_id", targetUserID,
		"correlation_id", CorrelationIDFromContext(r.Context()),
	)
	w.WriteHeader(http.StatusNoContent)
}

// CreateInvitation processa POST /api/v1/workspaces/{workspaceID}/invitations.
func (h *WorkspaceHandler) CreateInvitation(w http.ResponseWriter, r *http.Request) {
	actorUserID := UserIDFromContext(r.Context())
	workspaceID := r.PathValue("workspaceID")

	var req createInvitationRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	res, err := h.service.CreateInvitation(r.Context(), actorUserID, workspaceID, req.Email, req.Role)
	if err != nil {
		h.handleDomainError(w, r, err, "create_invitation")
		return
	}

	h.logger.Info("workspace_invitation_created",
		"actor_user_id", actorUserID,
		"workspace_id", workspaceID,
		"invitation_id", res.Invitation.ID,
		"role", res.Invitation.Role,
		"correlation_id", CorrelationIDFromContext(r.Context()),
	)
	writeJSON(w, http.StatusCreated, res)
}

// AcceptInvitation processa POST /api/v1/invitations/accept.
func (h *WorkspaceHandler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	userID := UserIDFromContext(r.Context())

	var req acceptInvitationRequest
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}

	member, err := h.service.AcceptInvitation(r.Context(), userID, req.Token)
	if err != nil {
		h.handleDomainError(w, r, err, "accept_invitation")
		return
	}

	h.logger.Info("workspace_invitation_accepted",
		"user_id", userID,
		"workspace_id", member.WorkspaceID,
		"role", member.Role,
		"correlation_id", CorrelationIDFromContext(r.Context()),
	)
	writeJSON(w, http.StatusOK, map[string]any{"member": member})
}

func (h *WorkspaceHandler) handleDomainError(w http.ResponseWriter, r *http.Request, err error, op string) {
	handleDomainError(w, r, h.logger, err, op)
}

func handleDomainError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error, op string) {
	switch {
	case errors.Is(err, domain.ErrUnauthorized):
		writeError(w, http.StatusUnauthorized, err.Error())
	case errors.Is(err, domain.ErrWorkspaceSuspended):
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": err.Error(),
			"code":  "workspace_suspended",
		})
	case errors.Is(err, domain.ErrQuotaExceeded):
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": err.Error(),
			"code":  "quota_exceeded",
		})
	case errors.Is(err, domain.ErrSSRFBlocked):
		writeJSON(w, http.StatusForbidden, map[string]string{
			"error": err.Error(),
			"code":  "ssrf_blocked",
		})
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, err.Error())
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, domain.ErrValidation), errors.Is(err, domain.ErrInvalidToken):
		writeError(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, domain.ErrPayloadTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, err.Error())
	case errors.Is(err, domain.ErrUnsupportedMediaType):
		writeError(w, http.StatusUnsupportedMediaType, err.Error())
	case errors.Is(err, domain.ErrInvitationExpired):
		writeError(w, http.StatusGone, err.Error())
	case errors.Is(err, domain.ErrLastAdmin), errors.Is(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, err.Error())
	default:
		if logger != nil {
			logger.Error("core_internal_error",
				"op", op,
				"correlation_id", CorrelationIDFromContext(r.Context()),
				"error", err,
			)
		}
		writeError(w, http.StatusInternalServerError, "erro interno ao processar requisição")
	}
}

func decodeJSONBody(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	defer func() { _ = r.Body.Close() }()

	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return errors.New("conteúdo JSON adicional inesperado")
	}
	return nil
}
