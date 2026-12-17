package application

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	AggregateStatusHealthy  = "healthy"
	AggregateStatusDegraded = "degraded"

	ServiceStatusHealthy   = "healthy"
	ServiceStatusUnhealthy = "unhealthy"

	defaultPerServiceTimeout = 1000 * time.Millisecond
	defaultGlobalTimeout     = 1500 * time.Millisecond
)

// ServiceEndpoint define um microsserviço monitorado pelo agregador.
type ServiceEndpoint struct {
	Name string
	URL  string
}

// ServiceHealth representa o estado individual de saúde de um microsserviço.
type ServiceHealth struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	StatusCode int    `json:"status_code,omitempty"`
	LatencyMs  int64  `json:"latency_ms"`
	Error      string `json:"error,omitempty"`
}

// AggregatedHealth representa o relatório consolidado de saúde do ecossistema.
type AggregatedHealth struct {
	Status    string                   `json:"status"`
	LatencyMs int64                    `json:"latency_ms"`
	Services  map[string]ServiceHealth `json:"services"`
	Timestamp string                   `json:"timestamp"`
}

// HealthAggregator consulta múltiplos microsserviços em paralelo com orçamento estrito de tempo.
type HealthAggregator struct {
	endpoints         []ServiceEndpoint
	perServiceTimeout time.Duration
	globalTimeout     time.Duration
	client            *http.Client
}

// NewHealthAggregator cria uma instância configurada de agregador de saúde.
func NewHealthAggregator(endpoints []ServiceEndpoint, perServiceTimeout, globalTimeout time.Duration) *HealthAggregator {
	if perServiceTimeout <= 0 {
		perServiceTimeout = defaultPerServiceTimeout
	}
	if globalTimeout <= 0 {
		globalTimeout = defaultGlobalTimeout
	}
	if perServiceTimeout > globalTimeout {
		perServiceTimeout = globalTimeout
	}

	return &HealthAggregator{
		endpoints:         endpoints,
		perServiceTimeout: perServiceTimeout,
		globalTimeout:     globalTimeout,
		client: &http.Client{
			Timeout: perServiceTimeout,
		},
	}
}

// CheckAll consulta todos os serviços configurados em paralelo e retorna o status consolidado em < 2s.
func (a *HealthAggregator) CheckAll(ctx context.Context) AggregatedHealth {
	startedAt := time.Now()
	globalCtx, cancel := context.WithTimeout(ctx, a.globalTimeout)
	defer cancel()

	results := make(map[string]ServiceHealth, len(a.endpoints))
	var mu sync.Mutex
	var wg sync.WaitGroup

	for _, ep := range a.endpoints {
		ep := ep
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := a.checkOne(globalCtx, ep)
			mu.Lock()
			results[ep.Name] = res
			mu.Unlock()
		}()
	}

	wg.Wait()

	overallStatus := AggregateStatusHealthy
	for _, svc := range results {
		if svc.Status != ServiceStatusHealthy {
			overallStatus = AggregateStatusDegraded
			break
		}
	}

	return AggregatedHealth{
		Status:    overallStatus,
		LatencyMs: time.Since(startedAt).Milliseconds(),
		Services:  results,
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}
}

func (a *HealthAggregator) checkOne(parentCtx context.Context, ep ServiceEndpoint) ServiceHealth {
	startedAt := time.Now()
	healthURL := strings.TrimRight(strings.TrimSpace(ep.URL), "/")
	if !strings.HasSuffix(healthURL, "/health") {
		healthURL += "/health"
	}

	svcCtx, cancel := context.WithTimeout(parentCtx, a.perServiceTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(svcCtx, http.MethodGet, healthURL, nil)
	if err != nil {
		return ServiceHealth{
			Name:      ep.Name,
			Status:    ServiceStatusUnhealthy,
			LatencyMs: time.Since(startedAt).Milliseconds(),
			Error:     "configuração de endpoint inválida",
		}
	}

	resp, err := a.client.Do(req)
	latencyMs := time.Since(startedAt).Milliseconds()
	if err != nil {
		return ServiceHealth{
			Name:      ep.Name,
			Status:    ServiceStatusUnhealthy,
			LatencyMs: latencyMs,
			Error:     sanitizeRequestError(err),
		}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)

	if resp.StatusCode != http.StatusOK {
		return ServiceHealth{
			Name:       ep.Name,
			Status:     ServiceStatusUnhealthy,
			StatusCode: resp.StatusCode,
			LatencyMs:  latencyMs,
			Error:      "serviço retornou status não saudável",
		}
	}

	return ServiceHealth{
		Name:       ep.Name,
		Status:     ServiceStatusHealthy,
		StatusCode: resp.StatusCode,
		LatencyMs:  latencyMs,
	}
}

func sanitizeRequestError(err error) string {
	if errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err) {
		return "timeout ao consultar serviço"
	}
	return "serviço inacessível"
}
