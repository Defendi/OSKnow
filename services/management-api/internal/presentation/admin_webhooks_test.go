package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/osknow/osknow/services/management-api/internal/application"
)

type webhookAdminChecker struct {
	allowed map[string]bool
}

func (c webhookAdminChecker) IsPlatformAdmin(_ context.Context, userID string) (bool, error) {
	return c.allowed[userID], nil
}

func TestAdminWebhooks_RBACAndEndpoints(t *testing.T) {
	adminSvc := application.NewAdminService(&mockAdminRepo{}, nil)
	router := NewRouter(nil, nil, OpsRouterConfig{
		AdminService: adminSvc,
		AdminChecker: webhookAdminChecker{allowed: map[string]bool{hdlAdminID: true}},
	})

	// Usuário não-admin recebe 403
	reqUser := httptest.NewRequest(http.MethodGet, "/api/v1/admin/webhooks", nil)
	reqUser.Header.Set("X-User-ID", hdlUserID)
	recUser := httptest.NewRecorder()
	router.ServeHTTP(recUser, reqUser)
	if recUser.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para não-admin, obtido %d", recUser.Code)
	}

	// Admin lista webhooks globais sem segredos
	reqList := httptest.NewRequest(http.MethodGet, "/api/v1/admin/webhooks", nil)
	reqList.Header.Set("X-User-ID", hdlAdminID)
	recList := httptest.NewRecorder()
	router.ServeHTTP(recList, reqList)
	if recList.Code != http.StatusOK {
		t.Fatalf("esperava 200 ao listar webhooks, obtido %d: %s", recList.Code, recList.Body.String())
	}
	var listResp struct {
		Webhooks []map[string]any `json:"webhooks"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if len(listResp.Webhooks) != 1 {
		t.Fatalf("esperava 1 webhook, obtido %d", len(listResp.Webhooks))
	}
	if _, hasSecret := listResp.Webhooks[0]["secret"]; hasSecret {
		t.Fatalf("campo secret não deve ser exposto em GET /api/v1/admin/webhooks")
	}

	// Admin pausa webhook
	reqPatch := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/webhooks/55555555-5555-4555-8555-555555555555", bytes.NewBufferString(`{"is_active":false}`))
	reqPatch.Header.Set("X-User-ID", hdlAdminID)
	recPatch := httptest.NewRecorder()
	router.ServeHTTP(recPatch, reqPatch)
	if recPatch.Code != http.StatusOK {
		t.Fatalf("esperava 200 no PATCH, obtido %d: %s", recPatch.Code, recPatch.Body.String())
	}

	// Admin consulta entregas
	reqDeliv := httptest.NewRequest(http.MethodGet, "/api/v1/admin/webhooks/55555555-5555-4555-8555-555555555555/deliveries", nil)
	reqDeliv.Header.Set("X-User-ID", hdlAdminID)
	recDeliv := httptest.NewRecorder()
	router.ServeHTTP(recDeliv, reqDeliv)
	if recDeliv.Code != http.StatusOK {
		t.Fatalf("esperava 200 nas entregas, obtido %d: %s", recDeliv.Code, recDeliv.Body.String())
	}

	// Admin remove webhook
	reqDel := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/webhooks/55555555-5555-4555-8555-555555555555", nil)
	reqDel.Header.Set("X-User-ID", hdlAdminID)
	recDel := httptest.NewRecorder()
	router.ServeHTTP(recDel, reqDel)
	if recDel.Code != http.StatusNoContent {
		t.Fatalf("esperava 204 no DELETE, obtido %d: %s", recDel.Code, recDel.Body.String())
	}
}
