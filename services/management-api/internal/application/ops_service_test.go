package application

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"math"
	"strings"
	"testing"

	"github.com/osknow/osknow/services/management-api/internal/domain"
)

type failingRabbitOps struct {
	err error
}

func (f *failingRabbitOps) ListQueues(_ context.Context) ([]domain.QueueStatus, error) {
	return nil, f.err
}

func (f *failingRabbitOps) PeekDLQ(_ context.Context, _ string, _ int) ([]domain.DLQMessage, error) {
	return nil, f.err
}

func (f *failingRabbitOps) ReprocessDLQ(_ context.Context, _, _ string, _ int) (int, error) {
	return 0, f.err
}

func TestOpsService_GetOverview_LogsWarnOnListQueuesError(t *testing.T) {
	var logBuf bytes.Buffer
	prevLogger := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(prevLogger)

	svc := NewOpsService(nil, &failingRabbitOps{err: errors.New("rabbitmq management retornou status 500")})
	overview := svc.GetOverview(context.Background())

	if len(overview.Queues) != 0 {
		t.Fatalf("esperava queues vazio em erro, obtido %+v", overview.Queues)
	}

	logged := logBuf.String()
	if !strings.Contains(logged, "level=WARN") || !strings.Contains(logged, "ops_list_queues_failed") {
		t.Fatalf("esperava log WARN ops_list_queues_failed, obtido: %q", logged)
	}
	if !strings.Contains(logged, "rabbitmq management retornou status 500") {
		t.Fatalf("esperava mensagem de erro no log WARN, obtido: %q", logged)
	}
}

func TestParsePrometheusSummary_OnlyCounts5xxErrors(t *testing.T) {
	raw := `# HELP http_requests_total Total number of HTTP requests.
# TYPE http_requests_total counter
http_requests_total{service="core",method="GET",route="/api/v1/workspaces",status="200",status_class="2xx"} 10
http_requests_total{service="core",method="GET",route="/api/v1/workspaces/:id",status="404",status_class="4xx"} 5
http_requests_total{service="core",method="POST",route="/api/v1/workspaces",status="500",status_class="5xx"} 2
# TYPE http_errors_total counter
http_errors_total{service="core",method="GET",route="/api/v1/workspaces/:id",status="404",status_class="4xx"} 5
http_errors_total{service="core",method="POST",route="/api/v1/workspaces",status="500",status_class="5xx"} 2
http_errors_total{method="GET",path="/search",status="404"} 7
http_errors_total{method="GET",path="/search",status="500"} 1
http_errors_total{method="GET",path="/search,v2",status="503"} 3
http_errors_total{method="GET",path="/search with space",status="5xx"} 4
http_errors_total 1
http_request_duration_seconds_sum{service="core",method="GET",route="/api/v1/workspaces"} 1.5
http_request_duration_seconds_count{service="core",method="GET",route="/api/v1/workspaces"} 10
`

	reqTotal, errTotal, avgLatencyMs := parsePrometheusSummary(raw)

	if reqTotal != 17 {
		t.Errorf("esperava requestsTotal=17, obtido %d", reqTotal)
	}
	// 2 (status_class="5xx") + 1 (status="500") + 3 (status="503") + 4 (status="5xx") + 1 (sem labels) = 11
	if errTotal != 11 {
		t.Errorf("esperava errorsTotal=11 (apenas 5xx), obtido %d", errTotal)
	}
	if math.Abs(avgLatencyMs-150.0) > 0.001 {
		t.Errorf("esperava avgLatencyMs=150.0, obtido %.4f", avgLatencyMs)
	}
}
