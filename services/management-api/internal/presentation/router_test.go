package presentation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/shared/config"
	"github.com/osknow/osknow/services/shared/health"
)

func TestManagementAPIHealth_OK(t *testing.T) {
	router := NewRouter(map[string]health.DependencyCheck{})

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
