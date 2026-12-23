package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/osknow/osknow/services/audit-service/internal/application"
	"github.com/osknow/osknow/services/audit-service/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

// RabbitMQConsumer consome eventos da fila de auditoria e persiste via Service.
type RabbitMQConsumer struct {
	url       string
	queueName string
	svc       *application.Service
	logger    *slog.Logger

	mu   sync.Mutex
	conn *amqp.Connection
	ch   *amqp.Channel
}

// NewRabbitMQConsumer cria um consumidor durável para a fila osknow.audit.events.
func NewRabbitMQConsumer(amqpURL, queueName string, svc *application.Service, logger *slog.Logger) (*RabbitMQConsumer, error) {
	if strings.TrimSpace(amqpURL) == "" {
		return nil, errors.New("audit consumer: RABBITMQ_URL obrigatória")
	}
	if strings.TrimSpace(queueName) == "" {
		queueName = audit.DefaultQueueName
	}
	if logger == nil {
		logger = slog.Default()
	}

	c := &RabbitMQConsumer{
		url:       strings.TrimSpace(amqpURL),
		queueName: strings.TrimSpace(queueName),
		svc:       svc,
		logger:    logger,
	}
	if err := c.ensureConnected(); err != nil {
		return nil, err
	}
	return c, nil
}

// Start inicia o loop de consumo até que ctx seja cancelado.
func (c *RabbitMQConsumer) Start(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		if err := c.consumeOnce(ctx); err != nil && ctx.Err() == nil {
			c.logger.Warn("audit consumer disconnected; retrying", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
		}
	}
}

func (c *RabbitMQConsumer) consumeOnce(ctx context.Context) error {
	c.mu.Lock()
	err := c.ensureConnected()
	ch := c.ch
	c.mu.Unlock()
	if err != nil {
		return err
	}

	msgs, err := ch.Consume(c.queueName, "osknow-audit-service", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("falha ao registrar consumidor RabbitMQ: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case d, ok := <-msgs:
			if !ok {
				return errors.New("canal RabbitMQ fechado")
			}
			c.handleDelivery(ctx, d)
		}
	}
}

func (c *RabbitMQConsumer) handleDelivery(ctx context.Context, d amqp.Delivery) {
	var ev audit.AuditEvent
	if err := json.Unmarshal(d.Body, &ev); err != nil {
		c.logger.Error("invalid audit event payload; routing to DLQ", "error", err)
		_ = d.Nack(false, false)
		return
	}

	recCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if err := c.svc.Record(recCtx, ev); err != nil {
		if errors.Is(err, domain.ErrInvalidInput) {
			c.logger.Warn("invalid audit event discarded to DLQ", "error", err, "correlation_id", ev.CorrelationID)
			_ = d.Nack(false, false)
			return
		}
		c.logger.Error("failed to persist audit event; requeueing", "error", err, "correlation_id", ev.CorrelationID)
		_ = d.Nack(false, true)
		return
	}

	_ = d.Ack(false)
}

// Ping verifica conectividade ativa com o RabbitMQ.
func (c *RabbitMQConsumer) Ping(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ensureConnected()
}

// Close encerra canal e conexão AMQP.
func (c *RabbitMQConsumer) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	var errCh, errConn error
	if c.ch != nil {
		errCh = c.ch.Close()
		c.ch = nil
	}
	if c.conn != nil {
		errConn = c.conn.Close()
		c.conn = nil
	}
	if errCh != nil {
		return errCh
	}
	return errConn
}

func (c *RabbitMQConsumer) ensureConnected() error {
	if c.conn != nil && !c.conn.IsClosed() && c.ch != nil && !c.ch.IsClosed() {
		return nil
	}
	if c.ch != nil {
		_ = c.ch.Close()
		c.ch = nil
	}
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}

	conn, err := amqp.DialConfig(c.url, amqp.Config{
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
	if err := ch.Qos(20, 0, false); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return fmt.Errorf("falha ao configurar QoS RabbitMQ: %w", err)
	}
	if err := audit.DeclareAuditTopology(ch, c.queueName, audit.DefaultDLXName, audit.DefaultDLQName); err != nil {
		_ = ch.Close()
		_ = conn.Close()
		return err
	}

	c.conn = conn
	c.ch = ch
	return nil
}
