package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	ActorHuman  = "humano"
	ActorSystem = "sistema"
	ActorAgent  = "agente"

	OutcomeSuccess = "sucesso"
	OutcomeDenied  = "negado"
	OutcomeError   = "erro"

	DefaultQueueName = "osknow.audit.events"
	DefaultDLXName   = "osknow.audit.dlx"
	DefaultDLQName   = "osknow.audit.dlq"

	defaultBufferSize     = 1024
	maxCredentialPrefix   = 16
	redactedPlaceholder   = "[REDACTED]"
	defaultPublishTimeout = 3 * time.Second
)

var (
	sensitiveKeyFragments = []string{
		"secret",
		"password",
		"senha",
		"token",
		"api_key",
		"apikey",
		"authorization",
		"cookie",
		"private_key",
	}

	tokenValuePattern  = regexp.MustCompile(`(?i)\b(osk_(?:live|api|mcp)_[a-z0-9_-]{4,}|bearer\s+[a-z0-9._~+/=-]+|basic\s+[a-z0-9+/=]+)\b`)
	prefixTokenPattern = regexp.MustCompile(`(?i)^(osk_(?:live|api|mcp)_[a-z0-9_-]+)`)
)

// AuditEvent representa um evento de auditoria imutável publicado de forma assíncrona.
type AuditEvent struct {
	WorkspaceID      string         `json:"workspace_id"`
	ActorType        string         `json:"actor_type"`
	ActorID          string         `json:"actor_id"`
	CredentialPrefix string         `json:"credential_prefix,omitempty"`
	ResourceType     string         `json:"resource_type"`
	ResourceID       string         `json:"resource_id,omitempty"`
	Action           string         `json:"action"`
	Outcome          string         `json:"outcome"`
	CorrelationID    string         `json:"correlation_id"`
	Metadata         map[string]any `json:"metadata,omitempty"`
	OccurredAt       time.Time      `json:"occurred_at"`
}

// Publisher define o contrato não-bloqueante de publicação de eventos de auditoria.
type Publisher interface {
	Publish(ev AuditEvent)
	Ping(ctx context.Context) error
	Close() error
}

// NoopPublisher descarta eventos silenciosamente quando auditoria assíncrona está desabilitada.
type NoopPublisher struct{}

// Publish não executa operação em NoopPublisher.
func (NoopPublisher) Publish(AuditEvent) {}

// Ping retorna nil em NoopPublisher.
func (NoopPublisher) Ping(context.Context) error { return nil }

// Close retorna nil em NoopPublisher.
func (NoopPublisher) Close() error { return nil }

// SanitizeEvent remove/mascara segredos e tokens em CredentialPrefix e Metadata.
func SanitizeEvent(ev AuditEvent) AuditEvent {
	if ev.OccurredAt.IsZero() {
		ev.OccurredAt = time.Now().UTC()
	}
	ev.CorrelationID = strings.TrimSpace(ev.CorrelationID)
	if ev.CorrelationID == "" {
		ev.CorrelationID = "unknown"
	}
	ev.CredentialPrefix = maskCredentialPrefix(ev.CredentialPrefix)
	if ev.Metadata != nil {
		ev.Metadata = sanitizeMap(ev.Metadata)
	}
	return ev
}

func maskCredentialPrefix(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "bearer ") {
		trimmed = strings.TrimSpace(trimmed[7:])
	}
	if len(trimmed) > maxCredentialPrefix {
		return trimmed[:12] + "..."
	}
	return trimmed
}

func sanitizeMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		if isSensitiveKey(k) {
			out[k] = redactedPlaceholder
			continue
		}
		out[k] = sanitizeValue(v)
	}
	return out
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	for _, frag := range sensitiveKeyFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}

func sanitizeValue(val any) any {
	switch typed := val.(type) {
	case string:
		return maskTokenPatterns(typed)
	case map[string]any:
		return sanitizeMap(typed)
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			out[i] = sanitizeValue(item)
		}
		return out
	case []string:
		out := make([]string, len(typed))
		for i, item := range typed {
			out[i] = maskTokenPatterns(item)
		}
		return out
	default:
		return val
	}
}

func maskTokenPatterns(input string) string {
	return tokenValuePattern.ReplaceAllStringFunc(input, func(match string) string {
		if m := prefixTokenPattern.FindStringSubmatch(match); len(m) > 1 {
			tok := m[1]
			if len(tok) > 12 {
				return tok[:12] + "***"
			}
			return tok[:4] + "***"
		}
		lower := strings.ToLower(match)
		if strings.HasPrefix(lower, "bearer ") {
			return "Bearer " + redactedPlaceholder
		}
		if strings.HasPrefix(lower, "basic ") {
			return "Basic " + redactedPlaceholder
		}
		return redactedPlaceholder
	})
}

// AsyncRabbitPublisher envia eventos de auditoria em goroutine dedicada sem bloquear chamadas HTTP.
type AsyncRabbitPublisher struct {
	url       string
	queueName string
	dlxName   string
	dlqName   string
	logger    *slog.Logger

	ch     chan AuditEvent
	stopCh chan struct{}
	doneCh chan struct{}

	closeOnce sync.Once

	mu       sync.Mutex
	conn     *amqp.Connection
	amqpCh   *amqp.Channel
	declared bool
}

// NewAsyncRabbitPublisher inicializa o publicador assíncrono de auditoria para RabbitMQ.
func NewAsyncRabbitPublisher(amqpURL, queueName string, logger *slog.Logger) (*AsyncRabbitPublisher, error) {
	trimmed := strings.TrimSpace(amqpURL)
	if trimmed == "" {
		return nil, errors.New("audit: RABBITMQ_URL obrigatória")
	}
	qName := strings.TrimSpace(queueName)
	if qName == "" {
		qName = DefaultQueueName
	}
	if logger == nil {
		logger = slog.Default()
	}

	p := &AsyncRabbitPublisher{
		url:       trimmed,
		queueName: qName,
		dlxName:   DefaultDLXName,
		dlqName:   DefaultDLQName,
		logger:    logger,
		ch:        make(chan AuditEvent, defaultBufferSize),
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}

	// Estabelece conexão inicial em modo best-effort; se falhar temporariamente, o worker reconecta.
	_ = p.ensureConnected()
	go p.runWorker()
	return p, nil
}

// Publish sanitiza e enfileira o evento sem bloquear o chamador.
func (p *AsyncRabbitPublisher) Publish(ev AuditEvent) {
	if p == nil {
		return
	}
	sanitized := SanitizeEvent(ev)
	select {
	case <-p.stopCh:
		return
	default:
	}

	select {
	case p.ch <- sanitized:
	default:
		p.logger.Warn("audit buffer full; dropping event",
			"action", sanitized.Action,
			"workspace_id", sanitized.WorkspaceID,
			"correlation_id", sanitized.CorrelationID,
		)
	}
}

// Ping verifica conectividade ativa com o RabbitMQ.
func (p *AsyncRabbitPublisher) Ping(ctx context.Context) error {
	if p == nil {
		return errors.New("audit: publisher nulo")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ensureConnected()
}

// Close encerra o worker drenando eventos pendentes e fecha a conexão AMQP.
func (p *AsyncRabbitPublisher) Close() error {
	if p == nil {
		return nil
	}
	p.closeOnce.Do(func() {
		close(p.stopCh)
	})

	select {
	case <-p.doneCh:
	case <-time.After(5 * time.Second):
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	var errCh, errConn error
	if p.amqpCh != nil {
		errCh = p.amqpCh.Close()
		p.amqpCh = nil
	}
	if p.conn != nil {
		errConn = p.conn.Close()
		p.conn = nil
	}
	if errCh != nil {
		return errCh
	}
	return errConn
}

func (p *AsyncRabbitPublisher) runWorker() {
	defer close(p.doneCh)
	for {
		select {
		case ev := <-p.ch:
			p.dispatch(ev)
		case <-p.stopCh:
			for {
				select {
				case ev := <-p.ch:
					p.dispatch(ev)
				default:
					return
				}
			}
		}
	}
}

func (p *AsyncRabbitPublisher) dispatch(ev AuditEvent) {
	body, err := json.Marshal(ev)
	if err != nil {
		p.logger.Error("failed to marshal audit event", "error", err)
		return
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if err := p.ensureConnected(); err != nil {
		p.logger.Warn("audit rabbitmq unavailable", "error", err, "correlation_id", ev.CorrelationID)
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultPublishTimeout)
	defer cancel()

	msg := amqp.Publishing{
		DeliveryMode:  amqp.Persistent,
		ContentType:   "application/json",
		CorrelationId: ev.CorrelationID,
		Timestamp:     ev.OccurredAt,
		Body:          body,
	}

	if err := p.amqpCh.PublishWithContext(ctx, "", p.queueName, false, false, msg); err != nil {
		_ = p.amqpCh.Close()
		p.amqpCh = nil
		p.declared = false
		if reconnErr := p.ensureConnected(); reconnErr != nil {
			p.logger.Warn("audit publish failed after reconnect", "error", err, "correlation_id", ev.CorrelationID)
			return
		}
		if retryErr := p.amqpCh.PublishWithContext(ctx, "", p.queueName, false, false, msg); retryErr != nil {
			p.logger.Warn("audit publish retry failed", "error", retryErr, "correlation_id", ev.CorrelationID)
		}
	}
}

func (p *AsyncRabbitPublisher) ensureConnected() error {
	if p.conn != nil && !p.conn.IsClosed() && p.amqpCh != nil && !p.amqpCh.IsClosed() && p.declared {
		return nil
	}

	if p.amqpCh != nil {
		_ = p.amqpCh.Close()
		p.amqpCh = nil
	}
	if p.conn != nil {
		_ = p.conn.Close()
		p.conn = nil
	}
	p.declared = false

	conn, err := amqp.DialConfig(p.url, amqp.Config{
		Dial: amqp.DefaultDial(5 * time.Second),
	})
	if err != nil {
		return fmt.Errorf("falha ao conectar no RabbitMQ: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("falha ao abrir canal RabbitMQ: %w", err)
	}

	if err := DeclareAuditTopology(ch, p.queueName, p.dlxName, p.dlqName); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return err
	}

	p.conn = conn
	p.amqpCh = ch
	p.declared = true
	return nil
}

// DeclareAuditTopology declara exchange DLX, DLQ e fila principal durável de auditoria.
func DeclareAuditTopology(ch *amqp.Channel, queueName, dlxName, dlqName string) error {
	if queueName == "" {
		queueName = DefaultQueueName
	}
	if dlxName == "" {
		dlxName = DefaultDLXName
	}
	if dlqName == "" {
		dlqName = DefaultDLQName
	}

	if err := ch.ExchangeDeclare(dlxName, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("falha ao declarar DLX de auditoria: %w", err)
	}
	if _, err := ch.QueueDeclare(dlqName, true, false, false, false, nil); err != nil {
		return fmt.Errorf("falha ao declarar DLQ de auditoria: %w", err)
	}
	if err := ch.QueueBind(dlqName, queueName, dlxName, false, nil); err != nil {
		return fmt.Errorf("falha ao vincular DLQ de auditoria: %w", err)
	}

	args := amqp.Table{
		"x-dead-letter-exchange":    dlxName,
		"x-dead-letter-routing-key": queueName,
	}
	if _, err := ch.QueueDeclare(queueName, true, false, false, false, args); err != nil {
		return fmt.Errorf("falha ao declarar fila de auditoria: %w", err)
	}
	return nil
}
