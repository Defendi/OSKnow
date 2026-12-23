package domain

import "errors"

var (
	// ErrInvalidDLQ indica que a fila DLQ informada não pertence à allowlist permitida.
	ErrInvalidDLQ = errors.New("fila DLQ inválida ou não permitida")
)

// ServiceOverview representa o estado consolidado de saúde e métricas de um microsserviço.
type ServiceOverview struct {
	Name          string  `json:"name"`
	Status        string  `json:"status"`
	StatusCode    int     `json:"status_code,omitempty"`
	LatencyMs     int64   `json:"latency_ms"`
	AvgLatencyMs  float64 `json:"avg_latency_ms"`
	RequestsTotal uint64  `json:"requests_total"`
	ErrorsTotal   uint64  `json:"errors_total"`
	ErrorRate     float64 `json:"error_rate"`
	Error         string  `json:"error,omitempty"`
}

// QueueStatus representa o estado de profundidade e consumidores de uma fila RabbitMQ.
type QueueStatus struct {
	Name                   string `json:"name"`
	Messages               int    `json:"messages"`
	MessagesReady          int    `json:"messages_ready"`
	MessagesUnacknowledged int    `json:"messages_unacknowledged"`
	Consumers              int    `json:"consumers"`
	IsDLQ                  bool   `json:"is_dlq"`
}

// OpsOverview representa a visão consolidada de serviços e filas para operadores.
type OpsOverview struct {
	Services    []ServiceOverview `json:"services"`
	Queues      []QueueStatus     `json:"queues"`
	GeneratedAt string            `json:"generated_at"`
}

// DLQMessage representa uma mensagem inspecionada de forma não destrutiva na DLQ.
type DLQMessage struct {
	Index          int               `json:"index"`
	RoutingKey     string            `json:"routing_key"`
	Redelivered    bool              `json:"redelivered"`
	PayloadPreview string            `json:"payload_preview"`
	Headers        map[string]string `json:"headers,omitempty"`
}

// DLQPeekResponse representa a resposta da inspeção de mensagens em uma DLQ.
type DLQPeekResponse struct {
	Queue    string       `json:"queue"`
	Messages []DLQMessage `json:"messages"`
}

// DLQReprocessRequest define os parâmetros de reprocessamento seguro de uma DLQ.
type DLQReprocessRequest struct {
	Queue string `json:"queue"`
	Count int    `json:"count"`
}

// DLQReprocessResponse representa o resultado do reprocessamento de mensagens da DLQ.
type DLQReprocessResponse struct {
	Queue            string `json:"queue"`
	TargetQueue      string `json:"target_queue"`
	ReprocessedCount int    `json:"reprocessed_count"`
}
