package presentation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/audit-service/internal/application"
	"github.com/osknow/osknow/services/audit-service/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
	"github.com/osknow/osknow/services/shared/health"
)

type stubAuditRepo struct {
	admins map[string]bool
	items  []domain.StoredAuditEvent
}

func (r *stubAuditRepo) Insert(_ context.Context, ev audit.AuditEvent, retainUntil *time.Time) error {
	r.items = append(r.items, domain.StoredAuditEvent{
		ID:               "ev-1",
		WorkspaceID:      ev.WorkspaceID,
		ActorType:        ev.ActorType,
		ActorID:          ev.ActorID,
		CredentialPrefix: ev.CredentialPrefix,
		ResourceType:     ev.ResourceType,
		ResourceID:       ev.ResourceID,
		Action:           ev.Action,
		Outcome:          ev.Outcome,
		CorrelationID:    ev.CorrelationID,
		Metadata:         ev.Metadata,
		RetainUntil:      retainUntil,
		OccurredAt:       ev.OccurredAt,
	})
	return nil
}

func (r *stubAuditRepo) IsWorkspaceAdmin(_ context.Context, workspaceID, userID string) (bool, error) {
	return r.admins[workspaceID+":"+userID], nil
}

func (r *stubAuditRepo) List(_ context.Context, filter domain.AuditFilter) (*domain.AuditPage, error) {
	return &domain.AuditPage{
		Items:  r.items,
		Total:  int64(len(r.items)),
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}, nil
}

func TestAuditHealthFailClosed(t *testing.T) {
	svc := application.NewService(&stubAuditRepo{}, 90)
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(context.Context) error { return nil },
		"rabbitmq": func(context.Context) error { return errors.New("down") },
	}, svc, nil)

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("esperava 503 em falha do rabbitmq, obteve %d", rec.Code)
	}
}

func TestAuditQueryAndExportAuthorizationAndCSV(t *testing.T) {
	repo := &stubAuditRepo{
		admins: map[string]bool{
			"ws-1:admin-1": true,
		},
		items: []domain.StoredAuditEvent{
			{
				ID:               "ev-1",
				WorkspaceID:      "ws-1",
				ActorType:        audit.ActorSystem,
				ActorID:          "rest-client",
				CredentialPrefix: "osk_api_1234",
				ResourceType:     "document",
				Action:           "=cmd('calc')",
				Outcome:          audit.OutcomeDenied,
				CorrelationID:    "corr-1",
				OccurredAt:       time.Now().UTC(),
			},
		},
	}
	svc := application.NewService(repo, 90)
	router := NewRouter(map[string]health.DependencyCheck{
		"postgres": func(context.Context) error { return nil },
	}, svc, nil)

	// 1. Sem X-User-ID -> 401
	reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/audit-events", nil)
	recUnauth := httptest.NewRecorder()
	router.ServeHTTP(recUnauth, reqUnauth)
	if recUnauth.Code != http.StatusUnauthorized {
		t.Fatalf("esperava 401 sem X-User-ID, obteve %d", recUnauth.Code)
	}

	// 2. Usuário não-admin -> 403
	reqMember := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/audit-events", nil)
	reqMember.Header.Set("X-User-ID", "member-1")
	recMember := httptest.NewRecorder()
	router.ServeHTTP(recMember, reqMember)
	if recMember.Code != http.StatusForbidden {
		t.Fatalf("esperava 403 para não-admin, obteve %d", recMember.Code)
	}

	// 3. Admin consulta JSON -> 200
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/audit-events?outcome=negado", nil)
	reqAdmin.Header.Set("X-User-ID", "admin-1")
	recAdmin := httptest.NewRecorder()
	router.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("esperava 200 para admin, obteve %d: %s", recAdmin.Code, recAdmin.Body.String())
	}
	var page domain.AuditPage
	if err := json.Unmarshal(recAdmin.Body.Bytes(), &page); err != nil {
		t.Fatalf("falha ao decodificar resposta: %v", err)
	}
	if page.Total != 1 || len(page.Items) != 1 {
		t.Fatalf("esperava 1 item, obteve %+v", page)
	}

	// 4. Admin exporta CSV com neutralização de fórmula
	reqCSV := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/ws-1/audit-events/export?format=csv", nil)
	reqCSV.Header.Set("X-User-ID", "admin-1")
	recCSV := httptest.NewRecorder()
	router.ServeHTTP(recCSV, reqCSV)
	if recCSV.Code != http.StatusOK {
		t.Fatalf("esperava 200 no export CSV, obteve %d", recCSV.Code)
	}
	if !strings.Contains(recCSV.Body.String(), "'=cmd('calc')") {
		t.Fatalf("esperava neutralização de fórmula CSV, obteve: %s", recCSV.Body.String())
	}
}
