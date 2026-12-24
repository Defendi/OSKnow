package application

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/domain"
)

var allowedDLQTargets = map[string]string{
	"osknow.ingestion.dlq": "osknow.ingestion.jobs",
	"osknow.indexing.dlq":  "osknow.indexing.jobs",
	"osknow.audit.dlq":     "osknow.audit.events",
}

// RabbitMQOps define as operações de inspeção e reprocessamento de filas RabbitMQ.
type RabbitMQOps interface {
	ListQueues(ctx context.Context) ([]domain.QueueStatus, error)
	PeekDLQ(ctx context.Context, queue string, limit int) ([]domain.DLQMessage, error)
	ReprocessDLQ(ctx context.Context, queue, targetQueue string, count int) (int, error)
}

// OpsService agrega observabilidade dos 8 microsserviços e operações de filas/DLQ.
type OpsService struct {
	endpoints []ServiceEndpoint
	rabbit    RabbitMQOps
	client    *http.Client
}

// NewOpsService cria uma instância de OpsService.
func NewOpsService(endpoints []ServiceEndpoint, rabbit RabbitMQOps) *OpsService {
	return &OpsService{
		endpoints: endpoints,
		rabbit:    rabbit,
		client: &http.Client{
			Timeout: 1200 * time.Millisecond,
		},
	}
}

// GetOverview coleta saúde e métricas Prometheus de todos os serviços e o estado das filas RabbitMQ.
func (s *OpsService) GetOverview(ctx context.Context) domain.OpsOverview {
	globalCtx, cancel := context.WithTimeout(ctx, 1800*time.Millisecond)
	defer cancel()

	services := make([]domain.ServiceOverview, len(s.endpoints))
	var queues []domain.QueueStatus

	var wg sync.WaitGroup
	for i, ep := range s.endpoints {
		i, ep := i, ep
		wg.Add(1)
		go func() {
			defer wg.Done()
			services[i] = s.probeService(globalCtx, ep)
		}()
	}

	if s.rabbit != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			qList, err := s.rabbit.ListQueues(globalCtx)
			if err != nil {
				slog.Warn("ops_list_queues_failed", "error", err)
				return
			}
			if qList != nil {
				queues = qList
			}
		}()
	}

	wg.Wait()

	if queues == nil {
		queues = []domain.QueueStatus{}
	}

	return domain.OpsOverview{
		Services:    services,
		Queues:      queues,
		GeneratedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

// PeekDLQ inspeciona mensagens em uma DLQ permitida sem removê-las.
func (s *OpsService) PeekDLQ(ctx context.Context, queue string, limit int) (*domain.DLQPeekResponse, error) {
	trimmed := strings.TrimSpace(queue)
	if _, ok := allowedDLQTargets[trimmed]; !ok {
		return nil, domain.ErrInvalidDLQ
	}
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if s.rabbit == nil {
		return &domain.DLQPeekResponse{Queue: trimmed, Messages: []domain.DLQMessage{}}, nil
	}

	msgs, err := s.rabbit.PeekDLQ(ctx, trimmed, limit)
	if err != nil {
		return nil, err
	}
	if msgs == nil {
		msgs = []domain.DLQMessage{}
	}
	return &domain.DLQPeekResponse{
		Queue:    trimmed,
		Messages: msgs,
	}, nil
}

// ReprocessDLQ consome até count mensagens de uma DLQ permitida e republica na fila alvo.
func (s *OpsService) ReprocessDLQ(ctx context.Context, queue string, count int) (*domain.DLQReprocessResponse, error) {
	trimmed := strings.TrimSpace(queue)
	target, ok := allowedDLQTargets[trimmed]
	if !ok {
		return nil, domain.ErrInvalidDLQ
	}
	if count <= 0 {
		count = 10
	}
	if count > 100 {
		count = 100
	}
	if s.rabbit == nil {
		return &domain.DLQReprocessResponse{
			Queue:            trimmed,
			TargetQueue:      target,
			ReprocessedCount: 0,
		}, nil
	}

	reprocessed, err := s.rabbit.ReprocessDLQ(ctx, trimmed, target, count)
	if err != nil {
		return nil, err
	}
	return &domain.DLQReprocessResponse{
		Queue:            trimmed,
		TargetQueue:      target,
		ReprocessedCount: reprocessed,
	}, nil
}

func (s *OpsService) probeService(ctx context.Context, ep ServiceEndpoint) domain.ServiceOverview {
	base := strings.TrimRight(strings.TrimSpace(ep.URL), "/")
	base = strings.TrimSuffix(base, "/health")
	base = strings.TrimSuffix(base, "/metrics")

	startedAt := time.Now()
	healthURL := base + "/health"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, healthURL, nil)
	if err != nil {
		return domain.ServiceOverview{
			Name:   ep.Name,
			Status: ServiceStatusUnhealthy,
			Error:  "configuração de endpoint inválida",
		}
	}

	resp, err := s.client.Do(req)
	latencyMs := time.Since(startedAt).Milliseconds()
	if err != nil {
		return domain.ServiceOverview{
			Name:      ep.Name,
			Status:    ServiceStatusUnhealthy,
			LatencyMs: latencyMs,
			Error:     sanitizeRequestError(err),
		}
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	status := ServiceStatusHealthy
	errMsg := ""
	if resp.StatusCode != http.StatusOK {
		status = ServiceStatusUnhealthy
		errMsg = "serviço retornou status não saudável"
	}

	out := domain.ServiceOverview{
		Name:       ep.Name,
		Status:     status,
		StatusCode: resp.StatusCode,
		LatencyMs:  latencyMs,
		Error:      errMsg,
	}

	metricsReq, mErr := http.NewRequestWithContext(ctx, http.MethodGet, base+"/metrics", nil)
	if mErr != nil {
		return out
	}
	mResp, mDoErr := s.client.Do(metricsReq)
	if mDoErr != nil {
		return out
	}
	defer mResp.Body.Close()
	if mResp.StatusCode == http.StatusOK {
		bodyBytes, readErr := io.ReadAll(io.LimitReader(mResp.Body, 512*1024))
		if readErr == nil {
			reqTotal, errTotal, avgMs := parsePrometheusSummary(string(bodyBytes))
			out.RequestsTotal = reqTotal
			out.ErrorsTotal = errTotal
			out.AvgLatencyMs = avgMs
			if reqTotal > 0 {
				out.ErrorRate = float64(errTotal) / float64(reqTotal)
			}
		}
	}

	return out
}

func parsePrometheusSummary(raw string) (requestsTotal uint64, errorsTotal uint64, avgLatencyMs float64) {
	var durSum float64
	var durCount float64

	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		metricExpr, valStr, ok := splitPrometheusLine(line)
		if !ok {
			continue
		}
		val, err := strconv.ParseFloat(valStr, 64)
		if err != nil {
			continue
		}

		metricName := metricExpr
		if idx := strings.IndexByte(metricExpr, '{'); idx >= 0 {
			metricName = metricExpr[:idx]
		}

		switch metricName {
		case "http_requests_total":
			requestsTotal += uint64(val)
		case "http_errors_total":
			if is5xxErrorMetric(metricExpr) {
				errorsTotal += uint64(val)
			}
		case "http_request_duration_seconds_sum":
			durSum += val
		case "http_request_duration_seconds_count":
			durCount += val
		}
	}

	if durCount > 0 {
		avgLatencyMs = (durSum / durCount) * 1000.0
	}
	return requestsTotal, errorsTotal, avgLatencyMs
}

func splitPrometheusLine(line string) (metricExpr string, valStr string, ok bool) {
	if openIdx := strings.IndexByte(line, '{'); openIdx >= 0 {
		inQuotes := false
		escaped := false
		closeIdx := -1
		for i := openIdx + 1; i < len(line); i++ {
			c := line[i]
			if escaped {
				escaped = false
				continue
			}
			if c == '\\' && inQuotes {
				escaped = true
				continue
			}
			if c == '"' {
				inQuotes = !inQuotes
				continue
			}
			if c == '}' && !inQuotes {
				closeIdx = i
				break
			}
		}
		if closeIdx < 0 {
			return "", "", false
		}
		rest := strings.Fields(line[closeIdx+1:])
		if len(rest) == 0 {
			return "", "", false
		}
		return line[:closeIdx+1], rest[0], true
	}

	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", "", false
	}
	return fields[0], fields[1], true
}

// is5xxErrorMetric verifica se uma série Prometheus de http_errors_total representa erro 5xx.
// Suporta séries Go (status_class="5xx") e séries Python (status="500"/"503"/"5xx" sem status_class).
func is5xxErrorMetric(metricExpr string) bool {
	if statusClass, ok := extractPrometheusLabel(metricExpr, "status_class"); ok {
		return statusClass == "5xx"
	}
	if status, ok := extractPrometheusLabel(metricExpr, "status"); ok {
		return status == "5xx" || (len(status) == 3 && status[0] == '5' && status[1] >= '0' && status[1] <= '9' && status[2] >= '0' && status[2] <= '9')
	}
	return true
}

// extractPrometheusLabel retorna o valor de uma label específica (ex.: "status_class" ou "status")
// a partir de uma expressão Prometheus no formato metric{k1="v1",k2="v2"}.
func extractPrometheusLabel(metricExpr, labelName string) (string, bool) {
	openIdx := strings.IndexByte(metricExpr, '{')
	closeIdx := strings.LastIndexByte(metricExpr, '}')
	if openIdx < 0 || closeIdx <= openIdx {
		return "", false
	}

	labels := metricExpr[openIdx+1 : closeIdx]
	i := 0
	n := len(labels)
	for i < n {
		for i < n && (labels[i] == ' ' || labels[i] == '\t' || labels[i] == ',') {
			i++
		}
		if i >= n {
			break
		}

		keyStart := i
		for i < n && labels[i] != '=' && labels[i] != ',' {
			i++
		}
		if i >= n || labels[i] != '=' {
			for i < n && labels[i] != ',' {
				i++
			}
			continue
		}
		key := strings.TrimSpace(labels[keyStart:i])
		i++ // skip '='

		for i < n && (labels[i] == ' ' || labels[i] == '\t') {
			i++
		}
		if i >= n || labels[i] != '"' {
			for i < n && labels[i] != ',' {
				i++
			}
			continue
		}
		i++ // skip opening '"'

		var valBuf strings.Builder
		for i < n {
			c := labels[i]
			if c == '\\' && i+1 < n {
				next := labels[i+1]
				switch next {
				case 'n':
					valBuf.WriteByte('\n')
				case '"', '\\':
					valBuf.WriteByte(next)
				default:
					valBuf.WriteByte('\\')
					valBuf.WriteByte(next)
				}
				i += 2
				continue
			}
			if c == '"' {
				i++ // skip closing '"'
				break
			}
			valBuf.WriteByte(c)
			i++
		}

		if key == labelName {
			return valBuf.String(), true
		}
	}

	return "", false
}
