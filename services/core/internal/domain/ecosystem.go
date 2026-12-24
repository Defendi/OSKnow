package domain

import (
	"context"
	"time"
)

// Eventos suportados pelos Webhooks do OSKnow.
const (
	WebhookEventDocumentCreated       = "document.created"
	WebhookEventDocumentUpdated       = "document.updated"
	WebhookEventDocumentVersioned     = "document.versioned"
	WebhookEventDocumentDeleted       = "document.deleted"
	WebhookEventIngestionCompleted    = "ingestion.completed"
	WebhookEventIngestionFailed       = "ingestion.failed"
	WebhookEventWorkspaceQuotaWarning = "workspace.quota_warning"
	WebhookEventTest                  = "webhook.test"
)

// AllowedWebhookEvents lista os eventos assináveis por um webhook.
var AllowedWebhookEvents = []string{
	WebhookEventDocumentCreated,
	WebhookEventDocumentUpdated,
	WebhookEventDocumentVersioned,
	WebhookEventDocumentDeleted,
	WebhookEventIngestionCompleted,
	WebhookEventIngestionFailed,
	WebhookEventWorkspaceQuotaWarning,
}

// IsAllowedWebhookEvent verifica se o evento pertence à whitelist oficial.
func IsAllowedWebhookEvent(event string) bool {
	for _, allowed := range AllowedWebhookEvents {
		if allowed == event {
			return true
		}
	}
	return false
}

// Webhook representa a configuração de um webhook de workspace.
type Webhook struct {
	ID            string            `json:"id"`
	WorkspaceID   string            `json:"workspace_id"`
	Name          string            `json:"name"`
	TargetURL     string            `json:"target_url"`
	SecretCipher  string            `json:"-"`
	SecretPrefix  string            `json:"secret_prefix"`
	Events        []string          `json:"events"`
	CustomHeaders map[string]string `json:"custom_headers"`
	IsActive      bool              `json:"is_active"`
	CreatedBy     string            `json:"created_by"`
	CreatedAt     time.Time         `json:"created_at"`
}

// WebhookDelivery registra uma tentativa de entrega de webhook.
type WebhookDelivery struct {
	ID           string    `json:"id"`
	WebhookID    string    `json:"webhook_id"`
	WorkspaceID  string    `json:"workspace_id"`
	EventType    string    `json:"event_type"`
	StatusCode   int       `json:"status_code"`
	Attempt      int       `json:"attempt"`
	DurationMs   int       `json:"duration_ms"`
	ErrorMessage string    `json:"error_message"`
	DeliveredAt  time.Time `json:"delivered_at"`
}

// WebhookEventMessage representa a mensagem publicada em osknow.webhooks.dispatch.
type WebhookEventMessage struct {
	DeliveryID    string         `json:"delivery_id"`
	WorkspaceID   string         `json:"workspace_id"`
	EventType     string         `json:"event_type"`
	OccurredAt    time.Time      `json:"occurred_at"`
	CorrelationID string         `json:"correlation_id,omitempty"`
	Payload       map[string]any `json:"payload"`
}

// DocumentURLSchedule representa um agendamento de recaptura periódica de URL.
type DocumentURLSchedule struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	DocumentID      string     `json:"document_id"`
	SourceURL       string     `json:"source_url"`
	IntervalUnit    string     `json:"interval_unit"`
	LastContentHash string     `json:"last_content_hash"`
	LastStatus      string     `json:"last_status"`
	LastError       string     `json:"last_error"`
	LastRunAt       *time.Time `json:"last_run_at,omitempty"`
	NextRunAt       time.Time  `json:"next_run_at"`
	IsActive        bool       `json:"is_active"`
	CreatedBy       string     `json:"created_by"`
	CreatedAt       time.Time  `json:"created_at"`
}

// CreateWebhookParams agrupa os dados para persistir um novo webhook.
type CreateWebhookParams struct {
	WorkspaceID   string
	Name          string
	TargetURL     string
	SecretCipher  string
	SecretPrefix  string
	Events        []string
	CustomHeaders map[string]string
	CreatedBy     string
}

// UpdateWebhookParams agrupa os campos editáveis de um webhook.
type UpdateWebhookParams struct {
	WorkspaceID   string
	WebhookID     string
	Name          *string
	TargetURL     *string
	SecretCipher  *string
	SecretPrefix  *string
	Events        []string
	CustomHeaders map[string]string
	HasHeaders    bool
	IsActive      *bool
}

// CreateWebhookDeliveryParams agrupa os dados para registrar uma entrega.
type CreateWebhookDeliveryParams struct {
	WebhookID    string
	WorkspaceID  string
	EventType    string
	StatusCode   int
	Attempt      int
	DurationMs   int
	ErrorMessage string
	DeliveredAt  time.Time
}

// UpsertDocumentURLScheduleParams agrupa os dados para criar ou atualizar um agendamento de recaptura.
type UpsertDocumentURLScheduleParams struct {
	WorkspaceID  string
	DocumentID   string
	SourceURL    string
	IntervalUnit string
	NextRunAt    time.Time
	IsActive     bool
	CreatedBy    string
}

// EcosystemRepository define persistência de webhooks, entregas e agendamentos de recaptura.
type EcosystemRepository interface {
	ListWebhooks(ctx context.Context, workspaceID string) ([]Webhook, error)
	GetWebhook(ctx context.Context, workspaceID, webhookID string) (*Webhook, error)
	CreateWebhook(ctx context.Context, params CreateWebhookParams) (*Webhook, error)
	UpdateWebhook(ctx context.Context, params UpdateWebhookParams) (*Webhook, error)
	DeleteWebhook(ctx context.Context, workspaceID, webhookID string) error
	CreateWebhookDelivery(ctx context.Context, params CreateWebhookDeliveryParams) (*WebhookDelivery, error)
	ListWebhookDeliveries(ctx context.Context, workspaceID, webhookID string, limit int) ([]WebhookDelivery, error)

	GetDocumentURLSchedule(ctx context.Context, workspaceID, documentID string) (*DocumentURLSchedule, error)
	UpsertDocumentURLSchedule(ctx context.Context, params UpsertDocumentURLScheduleParams) (*DocumentURLSchedule, error)
	DeleteDocumentURLSchedule(ctx context.Context, workspaceID, documentID string) error
}

// WebhookEventPublisher publica eventos de webhook na fila RabbitMQ osknow.webhooks.dispatch.
type WebhookEventPublisher interface {
	PublishWebhookEvent(ctx context.Context, msg WebhookEventMessage) error
}

// NoopWebhookEventPublisher descarta eventos quando o broker não está configurado em testes.
type NoopWebhookEventPublisher struct{}

func (NoopWebhookEventPublisher) PublishWebhookEvent(_ context.Context, _ WebhookEventMessage) error {
	return nil
}
