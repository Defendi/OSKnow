package application

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

type memEcosystemRepo struct {
	webhooks   map[string]domain.Webhook
	deliveries []domain.WebhookDelivery
	schedules  map[string]domain.DocumentURLSchedule
}

func newMemEcosystemRepo() *memEcosystemRepo {
	return &memEcosystemRepo{
		webhooks:  make(map[string]domain.Webhook),
		schedules: make(map[string]domain.DocumentURLSchedule),
	}
}

func (r *memEcosystemRepo) ListWebhooks(_ context.Context, wsID string) ([]domain.Webhook, error) {
	out := make([]domain.Webhook, 0)
	for _, w := range r.webhooks {
		if w.WorkspaceID == wsID {
			out = append(out, w)
		}
	}
	return out, nil
}

func (r *memEcosystemRepo) GetWebhook(_ context.Context, wsID, id string) (*domain.Webhook, error) {
	w, ok := r.webhooks[id]
	if !ok || w.WorkspaceID != wsID {
		return nil, domain.ErrNotFound
	}
	cp := w
	return &cp, nil
}

func (r *memEcosystemRepo) CreateWebhook(_ context.Context, p domain.CreateWebhookParams) (*domain.Webhook, error) {
	id := "11111111-1111-4111-8111-111111111111"
	wh := domain.Webhook{
		ID:            id,
		WorkspaceID:   p.WorkspaceID,
		Name:          p.Name,
		TargetURL:     p.TargetURL,
		SecretCipher:  p.SecretCipher,
		SecretPrefix:  p.SecretPrefix,
		Events:        p.Events,
		CustomHeaders: p.CustomHeaders,
		IsActive:      true,
		CreatedBy:     p.CreatedBy,
		CreatedAt:     time.Now().UTC(),
	}
	r.webhooks[id] = wh
	return &wh, nil
}

func (r *memEcosystemRepo) UpdateWebhook(_ context.Context, p domain.UpdateWebhookParams) (*domain.Webhook, error) {
	w, ok := r.webhooks[p.WebhookID]
	if !ok || w.WorkspaceID != p.WorkspaceID {
		return nil, domain.ErrNotFound
	}
	if p.Name != nil {
		w.Name = *p.Name
	}
	if p.TargetURL != nil {
		w.TargetURL = *p.TargetURL
	}
	if p.SecretCipher != nil && p.SecretPrefix != nil {
		w.SecretCipher = *p.SecretCipher
		w.SecretPrefix = *p.SecretPrefix
	}
	if len(p.Events) > 0 {
		w.Events = p.Events
	}
	if p.HasHeaders {
		w.CustomHeaders = p.CustomHeaders
	}
	if p.IsActive != nil {
		w.IsActive = *p.IsActive
	}
	r.webhooks[p.WebhookID] = w
	return &w, nil
}

func (r *memEcosystemRepo) DeleteWebhook(_ context.Context, wsID, id string) error {
	w, ok := r.webhooks[id]
	if !ok || w.WorkspaceID != wsID {
		return domain.ErrNotFound
	}
	delete(r.webhooks, id)
	return nil
}

func (r *memEcosystemRepo) CreateWebhookDelivery(_ context.Context, p domain.CreateWebhookDeliveryParams) (*domain.WebhookDelivery, error) {
	d := domain.WebhookDelivery{
		ID:           "22222222-2222-4222-8222-222222222222",
		WebhookID:    p.WebhookID,
		WorkspaceID:  p.WorkspaceID,
		EventType:    p.EventType,
		StatusCode:   p.StatusCode,
		Attempt:      p.Attempt,
		DurationMs:   p.DurationMs,
		ErrorMessage: p.ErrorMessage,
		DeliveredAt:  p.DeliveredAt,
	}
	r.deliveries = append(r.deliveries, d)
	return &d, nil
}

func (r *memEcosystemRepo) ListWebhookDeliveries(_ context.Context, wsID, webhookID string, _ int) ([]domain.WebhookDelivery, error) {
	out := make([]domain.WebhookDelivery, 0)
	for _, d := range r.deliveries {
		if d.WorkspaceID == wsID && d.WebhookID == webhookID {
			out = append(out, d)
		}
	}
	return out, nil
}

func (r *memEcosystemRepo) GetDocumentURLSchedule(_ context.Context, wsID, docID string) (*domain.DocumentURLSchedule, error) {
	s, ok := r.schedules[docID]
	if !ok || s.WorkspaceID != wsID {
		return nil, nil
	}
	cp := s
	return &cp, nil
}

func (r *memEcosystemRepo) UpsertDocumentURLSchedule(_ context.Context, p domain.UpsertDocumentURLScheduleParams) (*domain.DocumentURLSchedule, error) {
	s := domain.DocumentURLSchedule{
		ID:           "33333333-3333-4333-8333-333333333333",
		WorkspaceID:  p.WorkspaceID,
		DocumentID:   p.DocumentID,
		SourceURL:    p.SourceURL,
		IntervalUnit: p.IntervalUnit,
		LastStatus:   "pending",
		NextRunAt:    p.NextRunAt,
		IsActive:     p.IsActive,
		CreatedBy:    p.CreatedBy,
		CreatedAt:    time.Now().UTC(),
	}
	r.schedules[p.DocumentID] = s
	return &s, nil
}

func (r *memEcosystemRepo) DeleteDocumentURLSchedule(_ context.Context, wsID, docID string) error {
	s, ok := r.schedules[docID]
	if !ok || s.WorkspaceID != wsID {
		return domain.ErrNotFound
	}
	delete(r.schedules, docID)
	return nil
}

type stubEcoWorkspaceRepo struct {
	domain.WorkspaceRepository
	ws *domain.Workspace
}

func (s *stubEcoWorkspaceRepo) GetWorkspaceForMember(_ context.Context, wsID, _ string) (*domain.Workspace, error) {
	if s.ws == nil || s.ws.ID != wsID {
		return nil, domain.ErrForbidden
	}
	return s.ws, nil
}

type stubSSRFValidator struct{}

func (stubSSRFValidator) ValidateURL(_ context.Context, rawURL string) error {
	if strings.Contains(rawURL, "169.254.169.254") || strings.Contains(rawURL, "localhost") {
		return domain.ErrSSRFBlocked
	}
	return nil
}

func (stubSSRFValidator) NewSafeHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout}
}

type stubSecretCipher struct{}

func (stubSecretCipher) Encrypt(plain string) (string, error) {
	return "enc:v1:" + plain, nil
}

func (stubSecretCipher) Decrypt(encoded string) (string, error) {
	return strings.TrimPrefix(encoded, "enc:v1:"), nil
}

func TestWebhookService_CreateMaskTestHMACAndSSRF(t *testing.T) {
	const (
		userID = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
		wsID   = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	)

	var receivedSig, receivedEvent, receivedAuth string
	var receivedBody []byte
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		receivedSig = r.Header.Get("X-OSKnow-Signature-256")
		receivedEvent = r.Header.Get("X-OSKnow-Event")
		receivedAuth = r.Header.Get("Authorization")
		receivedBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	repo := newMemEcosystemRepo()
	wsRepo := &stubEcoWorkspaceRepo{ws: &domain.Workspace{ID: wsID, Name: "Prod", Status: "active", Role: domain.RoleAdministrator}}
	svc := NewWebhookService(wsRepo, repo, stubSSRFValidator{}, stubSecretCipher{}).WithHTTPClient(targetSrv.Client())

	// 1. Metadata SSRF bloqueado
	_, err := svc.CreateWebhook(context.Background(), userID, wsID, CreateWebhookInput{
		Name:      "SSRF Attack",
		TargetURL: "http://169.254.169.254/latest/meta-data",
		Events:    []string{domain.WebhookEventDocumentCreated},
	})
	if !errors.Is(err, domain.ErrSSRFBlocked) {
		t.Fatalf("esperava ErrSSRFBlocked, obteve %v", err)
	}

	// 2. Criação válida gera segredo cifrado em repouso e mascara header Authorization
	created, err := svc.CreateWebhook(context.Background(), userID, wsID, CreateWebhookInput{
		Name:      "n8n Prod",
		TargetURL: targetSrv.URL,
		Events:    []string{domain.WebhookEventDocumentCreated, domain.WebhookEventDocumentVersioned},
		CustomHeaders: map[string]string{
			"Authorization": "Bearer super-secret-token",
			"X-Env":         "prod",
		},
	})
	if err != nil {
		t.Fatalf("erro ao criar webhook: %v", err)
	}
	if !strings.HasPrefix(created.Secret, "whsec_") {
		t.Fatalf("segredo deveria iniciar com whsec_, obteve %q", created.Secret)
	}
	if created.Webhook.CustomHeaders["Authorization"] != "••••••••" {
		t.Fatalf("Authorization deveria estar mascarado, obteve %q", created.Webhook.CustomHeaders["Authorization"])
	}
	if created.Webhook.CustomHeaders["X-Env"] != "prod" {
		t.Fatalf("X-Env não deveria estar mascarado")
	}
	stored := repo.webhooks[created.Webhook.ID]
	if !strings.HasPrefix(stored.SecretCipher, "enc:v1:") {
		t.Fatalf("segredo em repouso deveria estar cifrado")
	}

	// 3. TestWebhook assina corpo bruto com HMAC-SHA256 e envia cabeçalho real
	delivery, err := svc.TestWebhook(context.Background(), userID, wsID, created.Webhook.ID)
	if err != nil {
		t.Fatalf("erro ao testar webhook: %v", err)
	}
	if delivery.StatusCode != http.StatusOK {
		t.Fatalf("esperava 200, obteve %d", delivery.StatusCode)
	}
	if receivedEvent != domain.WebhookEventTest {
		t.Fatalf("evento inesperado: %q", receivedEvent)
	}
	if receivedAuth != "Bearer super-secret-token" {
		t.Fatalf("header real não enviado no teste: %q", receivedAuth)
	}
	expectedSig := ComputeWebhookSignature(created.Secret, receivedBody)
	if receivedSig != expectedSig {
		t.Fatalf("assinatura HMAC inválida: esperado %q, obtido %q", expectedSig, receivedSig)
	}
}
