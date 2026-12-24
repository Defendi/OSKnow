package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/osknow/osknow/services/management-api/internal/domain"
)

var sensitiveFieldPattern = regexp.MustCompile(`(?i)("?(?:password|token|secret|api_key|apikey|authorization|cookie)"?\s*:\s*)"[^"]*"`)

// RabbitMQClient integra-se com a HTTP Management API e AMQP do RabbitMQ para inspeção e reprocessamento de filas.
type RabbitMQClient struct {
	managementURL string
	user          string
	pass          string
	amqpURL       string
	vhost         string
	httpClient    *http.Client
}

// NewRabbitMQClient cria um cliente RabbitMQ configurado para HTTP Management API e AMQP.
func NewRabbitMQClient(managementURL, user, pass, amqpURL string) *RabbitMQClient {
	trimmedAMQP := strings.TrimSpace(amqpURL)
	return &RabbitMQClient{
		managementURL: strings.TrimRight(strings.TrimSpace(managementURL), "/"),
		user:          strings.TrimSpace(user),
		pass:          pass,
		amqpURL:       trimmedAMQP,
		vhost:         extractVhost(trimmedAMQP),
		httpClient:    &http.Client{Timeout: 3 * time.Second},
	}
}

// extractVhost extrai o vhost da URI AMQP, retornando "/" como fallback seguro.
func extractVhost(amqpURL string) string {
	trimmed := strings.TrimSpace(amqpURL)
	if trimmed == "" {
		return "/"
	}
	uri, err := amqp.ParseURI(trimmed)
	if err != nil || uri.Vhost == "" {
		return "/"
	}
	return uri.Vhost
}

func (c *RabbitMQClient) encodedVhost() string {
	vhost := c.vhost
	if vhost == "" {
		vhost = "/"
	}
	return url.PathEscape(vhost)
}

type rabbitQueueAPIItem struct {
	Name                   string `json:"name"`
	Messages               int    `json:"messages"`
	MessagesReady          int    `json:"messages_ready"`
	MessagesUnacknowledged int    `json:"messages_unacknowledged"`
	Consumers              int    `json:"consumers"`
}

type rabbitGetMessage struct {
	RoutingKey  string `json:"routing_key"`
	Redelivered bool   `json:"redelivered"`
	Payload     string `json:"payload"`
	Properties  struct {
		Headers map[string]any `json:"headers"`
	} `json:"properties"`
}

// ListQueues consulta GET /api/queues/{vhost} no RabbitMQ Management API.
func (c *RabbitMQClient) ListQueues(ctx context.Context) ([]domain.QueueStatus, error) {
	if c.managementURL == "" {
		return nil, errors.New("RABBITMQ_MANAGEMENT_URL não configurada")
	}

	endpoint := fmt.Sprintf("%s/api/queues/%s", c.managementURL, c.encodedVhost())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	if c.user != "" {
		req.SetBasicAuth(c.user, c.pass)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("rabbitmq management retornou status %d", resp.StatusCode)
	}

	var raw []rabbitQueueAPIItem
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	out := make([]domain.QueueStatus, 0, len(raw))
	for _, q := range raw {
		out = append(out, domain.QueueStatus{
			Name:                   q.Name,
			Messages:               q.Messages,
			MessagesReady:          q.MessagesReady,
			MessagesUnacknowledged: q.MessagesUnacknowledged,
			Consumers:              q.Consumers,
			IsDLQ:                  strings.HasSuffix(q.Name, ".dlq"),
		})
	}
	return out, nil
}

// PeekDLQ realiza leitura não destrutiva (ack_requeue_true) na fila DLQ mascarando dados sensíveis.
func (c *RabbitMQClient) PeekDLQ(ctx context.Context, queue string, limit int) ([]domain.DLQMessage, error) {
	if c.managementURL == "" {
		return nil, errors.New("RABBITMQ_MANAGEMENT_URL não configurada")
	}

	bodyBytes, err := json.Marshal(map[string]any{
		"count":    limit,
		"ackmode":  "ack_requeue_true",
		"encoding": "auto",
		"truncate": 50000,
	})
	if err != nil {
		return nil, err
	}

	endpoint := fmt.Sprintf("%s/api/queues/%s/%s/get", c.managementURL, c.encodedVhost(), url.PathEscape(queue))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.user != "" {
		req.SetBasicAuth(c.user, c.pass)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("rabbitmq management retornou status %d", resp.StatusCode)
	}

	var raw []rabbitGetMessage
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, err
	}

	out := make([]domain.DLQMessage, 0, len(raw))
	for i, msg := range raw {
		out = append(out, domain.DLQMessage{
			Index:          i,
			RoutingKey:     msg.RoutingKey,
			Redelivered:    msg.Redelivered,
			PayloadPreview: maskPayloadPreview(msg.Payload),
			Headers:        sanitizeHeaders(msg.Properties.Headers),
		})
	}
	return out, nil
}

// ReprocessDLQ consome até count mensagens da DLQ e republica na fila alvo preservando correlation_id e resetando retry.
func (c *RabbitMQClient) ReprocessDLQ(ctx context.Context, queue, targetQueue string, count int) (int, error) {
	if c.amqpURL == "" {
		return c.reprocessViaHTTP(ctx, queue, targetQueue, count)
	}

	conn, err := amqp.Dial(c.amqpURL)
	if err != nil {
		return 0, fmt.Errorf("falha ao conectar AMQP: %w", err)
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		return 0, fmt.Errorf("falha ao abrir canal AMQP: %w", err)
	}
	defer ch.Close()

	reprocessed := 0
	for i := 0; i < count; i++ {
		if ctx.Err() != nil {
			return reprocessed, ctx.Err()
		}

		delivery, ok, getErr := ch.Get(queue, false)
		if getErr != nil {
			return reprocessed, fmt.Errorf("falha ao ler DLQ: %w", getErr)
		}
		if !ok {
			break
		}

		headers := amqp.Table{}
		for k, v := range delivery.Headers {
			headers[k] = v
		}
		headers["x-retry-count"] = int32(0)
		prevReprocess := int32(0)
		if rawVal, exists := headers["x-reprocess-count"]; exists {
			switch n := rawVal.(type) {
			case int32:
				prevReprocess = n
			case int64:
				prevReprocess = int32(n)
			case int:
				prevReprocess = int32(n)
			}
		}
		headers["x-reprocess-count"] = prevReprocess + 1

		pubErr := ch.PublishWithContext(ctx, "", targetQueue, false, false, amqp.Publishing{
			ContentType:   delivery.ContentType,
			DeliveryMode:  amqp.Persistent,
			CorrelationId: delivery.CorrelationId,
			MessageId:     delivery.MessageId,
			Timestamp:     time.Now().UTC(),
			Headers:       headers,
			Body:          delivery.Body,
		})
		if pubErr != nil {
			_ = delivery.Nack(false, true)
			return reprocessed, fmt.Errorf("falha ao republicar na fila alvo: %w", pubErr)
		}

		if ackErr := delivery.Ack(false); ackErr != nil {
			return reprocessed, fmt.Errorf("falha ao confirmar ack na DLQ: %w", ackErr)
		}
		reprocessed++
	}

	return reprocessed, nil
}

func (c *RabbitMQClient) reprocessViaHTTP(ctx context.Context, queue, targetQueue string, count int) (int, error) {
	if c.managementURL == "" {
		return 0, errors.New("RABBITMQ_MANAGEMENT_URL não configurada")
	}

	bodyBytes, err := json.Marshal(map[string]any{
		"count":    count,
		"ackmode":  "ack_requeue_false",
		"encoding": "auto",
		"truncate": 50000,
	})
	if err != nil {
		return 0, err
	}

	endpoint := fmt.Sprintf("%s/api/queues/%s/%s/get", c.managementURL, c.encodedVhost(), url.PathEscape(queue))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.user != "" {
		req.SetBasicAuth(c.user, c.pass)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return 0, fmt.Errorf("rabbitmq management retornou status %d", resp.StatusCode)
	}

	var msgs []rabbitGetMessage
	if err := json.NewDecoder(resp.Body).Decode(&msgs); err != nil {
		return 0, err
	}

	reprocessed := 0
	pubEndpoint := fmt.Sprintf("%s/api/exchanges/%s/amq.default/publish", c.managementURL, c.encodedVhost())
	for _, msg := range msgs {
		headers := map[string]any{}
		for k, v := range msg.Properties.Headers {
			headers[k] = v
		}
		headers["x-retry-count"] = 0

		pubPayload, _ := json.Marshal(map[string]any{
			"properties": map[string]any{
				"delivery_mode": 2,
				"headers":       headers,
			},
			"routing_key":      targetQueue,
			"payload":          msg.Payload,
			"payload_encoding": "string",
		})
		pubReq, err := http.NewRequestWithContext(ctx, http.MethodPost, pubEndpoint, bytes.NewReader(pubPayload))
		if err != nil {
			return reprocessed, err
		}
		pubReq.Header.Set("Content-Type", "application/json")
		if c.user != "" {
			pubReq.SetBasicAuth(c.user, c.pass)
		}
		pubResp, err := c.httpClient.Do(pubReq)
		if err != nil {
			return reprocessed, err
		}
		_ = pubResp.Body.Close()
		if pubResp.StatusCode != http.StatusOK {
			return reprocessed, fmt.Errorf("falha ao republicar via HTTP: status %d", pubResp.StatusCode)
		}
		reprocessed++
	}
	return reprocessed, nil
}

func maskPayloadPreview(raw string) string {
	masked := sensitiveFieldPattern.ReplaceAllString(raw, `${1}"***"`)
	const maxLen = 512
	if len(masked) > maxLen {
		return masked[:maxLen] + "..."
	}
	return masked
}

func sanitizeHeaders(raw map[string]any) map[string]string {
	if len(raw) == 0 {
		return nil
	}
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "token") || strings.Contains(lower, "secret") ||
			strings.Contains(lower, "password") || strings.Contains(lower, "auth") ||
			strings.Contains(lower, "cookie") || strings.Contains(lower, "key") {
			out[k] = "***"
			continue
		}
		out[k] = fmt.Sprintf("%v", v)
	}
	return out
}
