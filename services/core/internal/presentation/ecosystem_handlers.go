package presentation

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/osknow/osknow/services/core/internal/application"
	"github.com/osknow/osknow/services/core/internal/domain"
)

// WebhookUseCases define os casos de uso de gestão de webhooks.
type WebhookUseCases interface {
	ListWebhooks(ctx context.Context, userID, workspaceID string) ([]domain.Webhook, error)
	CreateWebhook(ctx context.Context, userID, workspaceID string, input application.CreateWebhookInput) (*application.CreateWebhookResult, error)
	UpdateWebhook(ctx context.Context, userID, workspaceID, webhookID string, input application.UpdateWebhookInput) (*application.UpdateWebhookResult, error)
	DeleteWebhook(ctx context.Context, userID, workspaceID, webhookID string) error
	TestWebhook(ctx context.Context, userID, workspaceID, webhookID string) (*domain.WebhookDelivery, error)
	ListDeliveries(ctx context.Context, userID, workspaceID, webhookID string, limit int) ([]domain.WebhookDelivery, error)
}

// ScheduleUseCases define os casos de uso de agendamento de recaptura de URLs.
type ScheduleUseCases interface {
	GetSchedule(ctx context.Context, userID, workspaceID, documentID string) (*domain.DocumentURLSchedule, error)
	UpsertSchedule(ctx context.Context, userID, workspaceID, documentID string, input application.UpsertScheduleInput) (*domain.DocumentURLSchedule, error)
	DeleteSchedule(ctx context.Context, userID, workspaceID, documentID string) error
}

// EcosystemHandler expõe os endpoints HTTP de Webhooks e Recaptura Periódica de URLs.
type EcosystemHandler struct {
	webhookSvc  WebhookUseCases
	scheduleSvc ScheduleUseCases
	logger      *slog.Logger
}

// NewEcosystemHandler cria o handler HTTP de ecossistema.
func NewEcosystemHandler(webhookSvc WebhookUseCases, scheduleSvc ScheduleUseCases, logger *slog.Logger) *EcosystemHandler {
	if logger == nil {
		logger = slog.New(slog.NewJSONHandler(io.Discard, nil))
	}
	return &EcosystemHandler{
		webhookSvc:  webhookSvc,
		scheduleSvc: scheduleSvc,
		logger:      logger,
	}
}

func (h *EcosystemHandler) ListWebhooks(w http.ResponseWriter, r *http.Request) {
	if h.webhookSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de webhooks indisponível")
		return
	}
	items, err := h.webhookSvc.ListWebhooks(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"))
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_webhooks")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"webhooks": items})
}

func (h *EcosystemHandler) CreateWebhook(w http.ResponseWriter, r *http.Request) {
	if h.webhookSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de webhooks indisponível")
		return
	}
	var req application.CreateWebhookInput
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	res, err := h.webhookSvc.CreateWebhook(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"), req)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "create_webhook")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, res)
}

func (h *EcosystemHandler) UpdateWebhook(w http.ResponseWriter, r *http.Request) {
	if h.webhookSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de webhooks indisponível")
		return
	}
	var req application.UpdateWebhookInput
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	res, err := h.webhookSvc.UpdateWebhook(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"), r.PathValue("webhookID"), req)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "update_webhook")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, res)
}

func (h *EcosystemHandler) DeleteWebhook(w http.ResponseWriter, r *http.Request) {
	if h.webhookSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de webhooks indisponível")
		return
	}
	if err := h.webhookSvc.DeleteWebhook(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"), r.PathValue("webhookID")); err != nil {
		handleDomainError(w, r, h.logger, err, "delete_webhook")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *EcosystemHandler) TestWebhook(w http.ResponseWriter, r *http.Request) {
	if h.webhookSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de webhooks indisponível")
		return
	}
	delivery, err := h.webhookSvc.TestWebhook(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"), r.PathValue("webhookID"))
	if err != nil {
		handleDomainError(w, r, h.logger, err, "test_webhook")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"delivery": delivery})
}

func (h *EcosystemHandler) ListWebhookDeliveries(w http.ResponseWriter, r *http.Request) {
	if h.webhookSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de webhooks indisponível")
		return
	}
	limit := 50
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 {
			limit = parsed
		}
	}
	deliveries, err := h.webhookSvc.ListDeliveries(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"), r.PathValue("webhookID"), limit)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "list_webhook_deliveries")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deliveries": deliveries})
}

func (h *EcosystemHandler) GetDocumentSchedule(w http.ResponseWriter, r *http.Request) {
	if h.scheduleSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de recaptura indisponível")
		return
	}
	sched, err := h.scheduleSvc.GetSchedule(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"), r.PathValue("documentID"))
	if err != nil {
		handleDomainError(w, r, h.logger, err, "get_document_schedule")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedule": sched})
}

func (h *EcosystemHandler) UpsertDocumentSchedule(w http.ResponseWriter, r *http.Request) {
	if h.scheduleSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de recaptura indisponível")
		return
	}
	var req application.UpsertScheduleInput
	if err := decodeJSONBody(w, r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "payload JSON inválido")
		return
	}
	sched, err := h.scheduleSvc.UpsertSchedule(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"), r.PathValue("documentID"), req)
	if err != nil {
		handleDomainError(w, r, h.logger, err, "upsert_document_schedule")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"schedule": sched})
}

func (h *EcosystemHandler) DeleteDocumentSchedule(w http.ResponseWriter, r *http.Request) {
	if h.scheduleSvc == nil {
		writeError(w, http.StatusNotImplemented, "serviço de recaptura indisponível")
		return
	}
	if err := h.scheduleSvc.DeleteSchedule(r.Context(), UserIDFromContext(r.Context()), r.PathValue("workspaceID"), r.PathValue("documentID")); err != nil {
		handleDomainError(w, r, h.logger, err, "delete_document_schedule")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
