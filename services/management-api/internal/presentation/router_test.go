package presentation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/management-api/internal/application"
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
