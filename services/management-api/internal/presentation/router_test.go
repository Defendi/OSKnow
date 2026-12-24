package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/application"
	"github.com/osknow/osknow/services/management-api/internal/domain"
	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
)

func TestManagementAPIHealth_OK(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{}, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obtido %d", rec.Code)
	}

	var resp health.Response
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if resp.Service != "management-api" || resp.Status != health.StatusHealthy {
		t.Errorf("resposta inesperada: %+v", resp)
	}
}

func TestManagementAPIConfig_FailClosed(t *testing.T) {
	t.Setenv("PORT", "8083")
	t.Setenv("GATEWAY_SERVICE_URL", "")
	t.Setenv("AUTH_SERVICE_URL", "http://auth:8081")
	t.Setenv("CORE_SERVICE_URL", "http://core:8082")

	_, err := config.LoadServiceConfig("management-api", []string{
		"GATEWAY_SERVICE_URL",
		"AUTH_SERVICE_URL",
		"CORE_SERVICE_URL",
	})
	if err == nil {
		t.Fatal("esperava falha fail-closed quando GATEWAY_SERVICE_URL está ausente")
	}
}

func TestAggregatedHealth_AllHealthy(t *testing.T) {
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer gw.Close()
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer auth.Close()
	core := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer core.Close()

	agg := application.NewHealthAggregator([]application.ServiceEndpoint{
		{Name: "gateway", URL: gw.URL},
		{Name: "auth", URL: auth.URL},
		{Name: "core", URL: core.URL},
	}, 800*time.Millisecond, 1500*time.Millisecond)

	router := NewRouter(nil, agg)

	for _, path := range []string{"/api/v1/services/health", "/services/health"} {
		start := time.Now()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		elapsed := time.Since(start)

		if rec.Code != http.StatusOK {
			t.Fatalf("%s: esperava 200 OK, obtido %d", path, rec.Code)
		}
		if elapsed >= 2*time.Second {
			t.Fatalf("%s: esperava resposta em < 2s, levou %v", path, elapsed)
		}

		var resp application.AggregatedHealth
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("%s: JSON inválido: %v", path, err)
		}
		if resp.Status != application.AggregateStatusHealthy {
			t.Errorf("%s: esperava status=healthy, obtido %s", path, resp.Status)
		}
		for _, name := range []string{"gateway", "auth", "core"} {
			if resp.Services[name].Status != application.ServiceStatusHealthy {
				t.Errorf("%s: serviço %s deveria estar healthy, obtido %+v", path, name, resp.Services[name])
			}
		}
	}
}

func TestAggregatedHealth_ServiceUnavailableAndSanitized(t *testing.T) {
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer gw.Close()
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer auth.Close()

	// Simula serviço inacessível fechando imediatamente o servidor.
	core := httptest.NewServer(http.NotFoundHandler())
	coreURL := core.URL
	core.Close()

	agg := application.NewHealthAggregator([]application.ServiceEndpoint{
		{Name: "gateway", URL: gw.URL},
		{Name: "auth", URL: auth.URL},
		{Name: "core", URL: coreURL},
	}, 800*time.Millisecond, 1500*time.Millisecond)

	router := NewRouter(nil, agg)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/services/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK com relatório degradado, obtido %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), coreURL) {
		t.Fatalf("resposta não deve expor URL interna: %s", rec.Body.String())
	}

	var resp application.AggregatedHealth
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if resp.Status != application.AggregateStatusDegraded {
		t.Errorf("esperava status=degraded, obtido %s", resp.Status)
	}
	if resp.Services["gateway"].Status != application.ServiceStatusHealthy {
		t.Errorf("gateway deveria estar healthy, obtido %+v", resp.Services["gateway"])
	}
	if resp.Services["auth"].Status != application.ServiceStatusUnhealthy || resp.Services["auth"].StatusCode != http.StatusServiceUnavailable {
		t.Errorf("auth deveria estar unhealthy com 503, obtido %+v", resp.Services["auth"])
	}
	if resp.Services["core"].Status != application.ServiceStatusUnhealthy {
		t.Errorf("core deveria estar unhealthy, obtido %+v", resp.Services["core"])
	}
}

func TestAggregatedHealth_SlowServiceTimesOutUnder2Seconds(t *testing.T) {
	gw := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer gw.Close()
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer auth.Close()
	coreSlow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(5 * time.Second):
			w.WriteHeader(http.StatusOK)
		case <-r.Context().Done():
		}
	}))
	defer coreSlow.Close()

	agg := application.NewHealthAggregator([]application.ServiceEndpoint{
		{Name: "gateway", URL: gw.URL},
		{Name: "auth", URL: auth.URL},
		{Name: "core", URL: coreSlow.URL},
	}, 600*time.Millisecond, 1500*time.Millisecond)

	router := NewRouter(nil, agg)

	start := time.Now()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/services/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	elapsed := time.Since(start)

	if elapsed >= 2*time.Second {
		t.Fatalf("SLA violado: agregação demorou %v (esperado < 2s)", elapsed)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obtido %d", rec.Code)
	}

	var resp application.AggregatedHealth
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if resp.Status != application.AggregateStatusDegraded {
		t.Errorf("esperava status=degraded, obtido %s", resp.Status)
	}
	if resp.Services["gateway"].Status != application.ServiceStatusHealthy || resp.Services["auth"].Status != application.ServiceStatusHealthy {
		t.Errorf("serviços rápidos deveriam estar healthy: %+v", resp.Services)
	}
	if resp.Services["core"].Status != application.ServiceStatusUnhealthy {
		t.Errorf("core lento deveria estar unhealthy por timeout, obtido %+v", resp.Services["core"])
	}
}

type stubAdminChecker struct {
	adminUserID string
}

func (s *stubAdminChecker) IsPlatformAdmin(_ context.Context, userID string) (bool, error) {
	return userID == s.adminUserID, nil
}

type stubRabbitOps struct {
	queues           []domain.QueueStatus
	dlqMessages      []domain.DLQMessage
	reprocessedCount int
	lastTargetQueue  string
}

func (s *stubRabbitOps) ListQueues(_ context.Context) ([]domain.QueueStatus, error) {
	return s.queues, nil
}

func (s *stubRabbitOps) PeekDLQ(_ context.Context, _ string, _ int) ([]domain.DLQMessage, error) {
	return s.dlqMessages, nil
}

func (s *stubRabbitOps) ReprocessDLQ(_ context.Context, _, targetQueue string, _ int) (int, error) {
	s.lastTargetQueue = targetQueue
	return s.reprocessedCount, nil
}

func TestOpsOverview_AggregatesMetricsAndQueues(t *testing.T) {
	svcSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(http.StatusOK)
		case "/metrics":
			w.Header().Set("Content-Type", "text/plain; version=0.0.4")
			_, _ = w.Write([]byte(`# TYPE http_requests_total counter
http_requests_total{service="core",method="GET",route="/api/v1/workspaces",status="200",status_class="2xx"} 10
http_requests_total{service="core",method="GET",route="/api/v1/workspaces/:id",status="404",status_class="4xx"} 5
http_errors_total{service="core",method="GET",route="/api/v1/workspaces/:id",status="404",status_class="4xx"} 5
http_errors_total{service="core",method="POST",route="/api/v1/workspaces",status="500",status_class="5xx"} 2
http_request_duration_seconds_sum{service="core",method="GET",route="/api/v1/workspaces"} 0.5
http_request_duration_seconds_count{service="core",method="GET",route="/api/v1/workspaces"} 10
`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer svcSrv.Close()

	rabbit := &stubRabbitOps{
		queues: []domain.QueueStatus{
			{Name: "osknow.ingestion.jobs", Messages: 3, Consumers: 1, IsDLQ: false},
			{Name: "osknow.ingestion.dlq", Messages: 1, Consumers: 0, IsDLQ: true},
		},
	}

	opsSvc := application.NewOpsService([]application.ServiceEndpoint{
		{Name: "core", URL: svcSrv.URL},
	}, rabbit)

	router := NewRouter(nil, nil, OpsRouterConfig{
		OpsService:   opsSvc,
		AdminChecker: &stubAdminChecker{adminUserID: "admin-1"},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v1/ops/overview", nil)
	req.Header.Set("X-User-ID", "admin-1")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK, obtido %d (%s)", rec.Code, rec.Body.String())
	}

	var overview domain.OpsOverview
	if err := json.Unmarshal(rec.Body.Bytes(), &overview); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if len(overview.Services) != 1 || overview.Services[0].RequestsTotal != 15 || overview.Services[0].ErrorsTotal != 2 {
		t.Fatalf("métricas agregadas inesperadas: %+v", overview.Services)
	}
	wantRate := 2.0 / 15.0
	if diff := overview.Services[0].ErrorRate - wantRate; diff < -0.0001 || diff > 0.0001 {
		t.Fatalf("error_rate inesperado: obtido %.6f, esperava %.6f", overview.Services[0].ErrorRate, wantRate)
	}
	if len(overview.Queues) != 2 || !overview.Queues[1].IsDLQ {
		t.Fatalf("filas inesperadas: %+v", overview.Queues)
	}
}

func TestOpsDLQ_AuthAllowlistAndReprocess(t *testing.T) {
	rabbit := &stubRabbitOps{
		dlqMessages: []domain.DLQMessage{
			{Index: 0, RoutingKey: "osknow.ingestion.jobs", PayloadPreview: `{"job_id":"j1"}`},
		},
		reprocessedCount: 1,
	}
	opsSvc := application.NewOpsService(nil, rabbit)
	router := NewRouter(nil, nil, OpsRouterConfig{
		OpsService:   opsSvc,
		AdminChecker: &stubAdminChecker{adminUserID: "admin-1"},
	})

	// 1. Sem X-User-ID -> 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/v1/ops/dlq?queue=osknow.ingestion.dlq", nil)
	unauthRec := httptest.NewRecorder()
	router.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401, obtido %d", unauthRec.Code)
	}

	// 2. Não-Admin -> 403
	nonAdminReq := httptest.NewRequest(http.MethodGet, "/api/v1/ops/dlq?queue=osknow.ingestion.dlq", nil)
	nonAdminReq.Header.Set("X-User-ID", "member-2")
	nonAdminRec := httptest.NewRecorder()
	router.ServeHTTP(nonAdminRec, nonAdminReq)
	if nonAdminRec.Code != http.StatusForbidden {
		t.Fatalf("esperava 403, obtido %d", nonAdminRec.Code)
	}

	// 3. Fila fora da allowlist -> 400
	badQueueReq := httptest.NewRequest(http.MethodGet, "/api/v1/ops/dlq?queue=other.queue", nil)
	badQueueReq.Header.Set("X-User-ID", "admin-1")
	badQueueRec := httptest.NewRecorder()
	router.ServeHTTP(badQueueRec, badQueueReq)
	if badQueueRec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para fila inválida, obtido %d", badQueueRec.Code)
	}

	// 4. Peek válido -> 200
	peekReq := httptest.NewRequest(http.MethodGet, "/api/v1/ops/dlq?queue=osknow.ingestion.dlq&limit=10", nil)
	peekReq.Header.Set("X-User-ID", "admin-1")
	peekRec := httptest.NewRecorder()
	router.ServeHTTP(peekRec, peekReq)
	if peekRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 no peek DLQ, obtido %d (%s)", peekRec.Code, peekRec.Body.String())
	}

	// 5. Reprocessamento inválido -> 400
	badReprocReq := httptest.NewRequest(http.MethodPost, "/api/v1/ops/dlq/reprocess", bytes.NewBufferString(`{"queue":"invalid.dlq","count":5}`))
	badReprocReq.Header.Set("X-User-ID", "admin-1")
	badReprocRec := httptest.NewRecorder()
	router.ServeHTTP(badReprocRec, badReprocReq)
	if badReprocRec.Code != http.StatusBadRequest {
		t.Fatalf("esperava 400 para reprocessamento de fila inválida, obtido %d", badReprocRec.Code)
	}

	// 6. Reprocessamento válido -> 200 com target_queue osknow.ingestion.jobs
	reprocReq := httptest.NewRequest(http.MethodPost, "/api/v1/ops/dlq/reprocess", bytes.NewBufferString(`{"queue":"osknow.ingestion.dlq","count":5}`))
	reprocReq.Header.Set("X-User-ID", "admin-1")
	reprocRec := httptest.NewRecorder()
	router.ServeHTTP(reprocRec, reprocReq)
	if reprocRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 no reprocessamento, obtido %d (%s)", reprocRec.Code, reprocRec.Body.String())
	}
	var reprocResp domain.DLQReprocessResponse
	if err := json.Unmarshal(reprocRec.Body.Bytes(), &reprocResp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if reprocResp.TargetQueue != "osknow.ingestion.jobs" || reprocResp.ReprocessedCount != 1 {
		t.Fatalf("resposta de reprocessamento inesperada: %+v", reprocResp)
	}
}

func TestOpsDLQReprocess_PayloadTooLarge_Returns413(t *testing.T) {
	rabbit := &stubRabbitOps{reprocessedCount: 1}
	opsSvc := application.NewOpsService(nil, rabbit)
	router := NewRouter(nil, nil, OpsRouterConfig{
		OpsService:   opsSvc,
		AdminChecker: &stubAdminChecker{adminUserID: "admin-1"},
	})

	oversizedQueue := strings.Repeat("a", (64<<10)+1024)
	body := `{"queue":"` + oversizedQueue + `","count":1}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/ops/dlq/reprocess", strings.NewReader(body))
	req.Header.Set("X-User-ID", "admin-1")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("esperava 413 Request Entity Too Large para payload > 64KiB, obtido %d (%s)", rec.Code, rec.Body.String())
	}
}
