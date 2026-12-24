package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	defaultDLXName         = "osknow.ingestion.dlx"
	defaultDLQName         = "osknow.ingestion.dlq"
	defaultIndexingQueue   = "osknow.indexing.jobs"
	defaultIndexingDLQName = "osknow.indexing.dlq"
	defaultWebhooksDLXName = "osknow.webhooks.dlx"
	defaultWebhooksDLQName = "osknow.webhooks.dlq"
	defaultWebhooksQueue   = "osknow.webhooks.dispatch"
)

// RabbitMQPublisher publica jobs de ingestão, indexação e eventos de webhooks com durabilidade e DLQ configurada.
type RabbitMQPublisher struct {
	url               string
	queueName         string
	indexingQueueName string
	webhooksQueueName string
	dlxName           string
	dlqName           string

	mu   sync.Mutex
	conn *amqp.Connection
	ch   *amqp.Channel
}

// NewRabbitMQPublisher conecta ao RabbitMQ, declara filas duráveis + DLX/DLQ e retorna o publicador.
func NewRabbitMQPublisher(amqpURL, queueName string) (*RabbitMQPublisher, error) {
	trimmedURL := strings.TrimSpace(amqpURL)
	if trimmedURL == "" {
		return nil, errors.New("RABBITMQ_URL obrigatório")
	}
	qName := strings.TrimSpace(queueName)
	if qName == "" {
		qName = "osknow.ingestion.jobs"
	}

	p := &RabbitMQPublisher{
		url:               trimmedURL,
		queueName:         qName,
		indexingQueueName: defaultIndexingQueue,
		webhooksQueueName: defaultWebhooksQueue,
		dlxName:           defaultDLXName,
		dlqName:           defaultDLQName,
	}
	if err := p.ensureConnected(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *RabbitMQPublisher) ensureConnected() error {
	if p.conn != nil && !p.conn.IsClosed() && p.ch != nil && !p.ch.IsClosed() {
		return nil
	}

	if p.ch != nil {
		_ = p.ch.Close()
		p.ch = nil
	}
	if p.conn != nil {
		_ = p.conn.Close()
		p.conn = nil
	}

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

	if err := ch.ExchangeDeclare(p.dlxName, "direct", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao declarar DLX: %w", err)
	}

	if _, err := ch.QueueDeclare(p.dlqName, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao declarar DLQ: %w", err)
	}

	if err := ch.QueueBind(p.dlqName, p.queueName, p.dlxName, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao vincular DLQ na DLX: %w", err)
	}

	args := amqp.Table{
		"x-dead-letter-exchange":    p.dlxName,
		"x-dead-letter-routing-key": p.queueName,
	}
	if _, err := ch.QueueDeclare(p.queueName, true, false, false, false, args); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao declarar fila de ingestão: %w", err)
	}

	if _, err := ch.QueueDeclare(defaultIndexingDLQName, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao declarar DLQ de indexação: %w", err)
	}
	if err := ch.QueueBind(defaultIndexingDLQName, p.indexingQueueName, p.dlxName, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao vincular DLQ de indexação: %w", err)
	}
	idxArgs := amqp.Table{
		"x-dead-letter-exchange":    p.dlxName,
		"x-dead-letter-routing-key": p.indexingQueueName,
	}
	if _, err := ch.QueueDeclare(p.indexingQueueName, true, false, false, false, idxArgs); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao declarar fila de indexação: %w", err)
	}

	if err := ch.ExchangeDeclare(defaultWebhooksDLXName, "direct", true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao declarar DLX de webhooks: %w", err)
	}
	if _, err := ch.QueueDeclare(defaultWebhooksDLQName, true, false, false, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao declarar DLQ de webhooks: %w", err)
	}
	if err := ch.QueueBind(defaultWebhooksDLQName, p.webhooksQueueName, defaultWebhooksDLXName, false, nil); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao vincular DLQ de webhooks: %w", err)
	}
	whArgs := amqp.Table{
		"x-dead-letter-exchange":    defaultWebhooksDLXName,
		"x-dead-letter-routing-key": p.webhooksQueueName,
	}
	if _, err := ch.QueueDeclare(p.webhooksQueueName, true, false, false, false, whArgs); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao declarar fila de webhooks: %w", err)
	}

	p.conn = conn
	p.ch = ch
	return nil
}

// PublishIngestionJob publica uma mensagem JSON persistente na fila de ingestão.
func (p *RabbitMQPublisher) PublishIngestionJob(ctx context.Context, msg domain.IngestionJobMessage) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("falha ao serializar mensagem de job: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if err := p.ensureConnected(); err != nil {
		return err
	}

	err = p.ch.PublishWithContext(ctx, "", p.queueName, false, false, amqp.Publishing{
		DeliveryMode:  amqp.Persistent,
		ContentType:   "application/json",
		MessageId:     msg.JobID,
		CorrelationId: msg.CorrelationID,
		Timestamp:     time.Now().UTC(),
		Body:          body,
	})
	if err != nil {
		// Tenta uma reconexão única em caso de queda transitória de canal.
		_ = p.ch.Close()
		p.ch = nil
		if reconnErr := p.ensureConnected(); reconnErr != nil {
			return fmt.Errorf("falha ao publicar no RabbitMQ: %w", err)
		}
		if retryErr := p.ch.PublishWithContext(ctx, "", p.queueName, false, false, amqp.Publishing{
			DeliveryMode:  amqp.Persistent,
			ContentType:   "application/json",
			MessageId:     msg.JobID,
			CorrelationId: msg.CorrelationID,
			Timestamp:     time.Now().UTC(),
			Body:          body,
		}); retryErr != nil {
			return fmt.Errorf("falha ao publicar no RabbitMQ após reconexão: %w", retryErr)
		}
	}
	return nil
}

// PublishIndexingJob publica um evento JSON persistente na fila de indexação FTS/pgvector.
func (p *RabbitMQPublisher) PublishIndexingJob(ctx context.Context, msg domain.IndexingJobMessage) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("falha ao serializar evento de indexação: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if err := p.ensureConnected(); err != nil {
		return err
	}

	return p.ch.PublishWithContext(ctx, "", p.indexingQueueName, false, false, amqp.Publishing{
		DeliveryMode:  amqp.Persistent,
		ContentType:   "application/json",
		MessageId:     fmt.Sprintf("%s-v%d", msg.DocumentID, msg.VersionNumber),
		CorrelationId: msg.CorrelationID,
		Timestamp:     time.Now().UTC(),
		Body:          body,
	})
}

// PublishWebhookEvent publica um evento JSON persistente na fila osknow.webhooks.dispatch.
func (p *RabbitMQPublisher) PublishWebhookEvent(ctx context.Context, msg domain.WebhookEventMessage) error {
	body, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("falha ao serializar evento de webhook: %w", err)
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	if err := p.ensureConnected(); err != nil {
		return err
	}

	return p.ch.PublishWithContext(ctx, "", p.webhooksQueueName, false, false, amqp.Publishing{
		DeliveryMode:  amqp.Persistent,
		ContentType:   "application/json",
		MessageId:     msg.DeliveryID,
		CorrelationId: msg.CorrelationID,
		Timestamp:     time.Now().UTC(),
		Body:          body,
	})
}

// Ping verifica a conectividade ativa com o broker RabbitMQ.
func (p *RabbitMQPublisher) Ping(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.ensureConnected()
}

// Close encerra o canal e a conexão com o RabbitMQ.
func (p *RabbitMQPublisher) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	var errCh, errConn error
	if p.ch != nil {
		errCh = p.ch.Close()
		p.ch = nil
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
