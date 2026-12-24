package presentation

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

type fakeExportUseCases struct {
	res *domain.ExportResult
	err error
}

func (f *fakeExportUseCases) Export(_ context.Context, _, _ string, _ domain.ExportRequest) (*domain.ExportResult, error) {
	return f.res, f.err
}

type fakeShareUseCases struct {
	doc *domain.PublicSharedDocument
	err error
}

func (f *fakeShareUseCases) ListShareLinks(_ context.Context, _, _, _ string) ([]domain.ShareLink, error) {
	return []domain.ShareLink{}, nil
}

func (f *fakeShareUseCases) CreateShareLink(_ context.Context, _, _, _ string, _ domain.CreateShareLinkInput) (*domain.CreateShareLinkResult, error) {
	return &domain.CreateShareLinkResult{
		ShareLink: domain.ShareLink{ID: "link-1", DocumentID: "doc-1", IsActive: true, CreatedAt: time.Now().UTC()},
		Token:     "tok12345678901234567890123456789012345678901",
		ShareURL:  "/share/tok12345678901234567890123456789012345678901",
	}, nil
}

func (f *fakeShareUseCases) RevokeShareLink(_ context.Context, _, _, _, _ string) error {
	return nil
}

func (f *fakeShareUseCases) GetPublicSharedDocument(_ context.Context, _ string) (*domain.PublicSharedDocument, error) {
	return f.doc, f.err
}

func (f *fakeShareUseCases) DownloadPublicSharedAttachment(_ context.Context, _, _ string) (io.ReadCloser, *domain.DocumentAttachment, error) {
	return nil, nil, domain.ErrNotFound
}

type captureAuditPub struct {
	events []audit.AuditEvent
}

func (c *captureAuditPub) Publish(ev audit.AuditEvent) {
	c.events = append(c.events, ev)
}

func (c *captureAuditPub) Close() error              { return nil }
func (c *captureAuditPub) Ping(_ context.Context) error { return nil }

func TestRouterPublicShareDoesNotRequireUserContextAndSetsNoIndex(t *testing.T) {
	shareSvc := &fakeShareUseCases{
		doc: &domain.PublicSharedDocument{
			Title:       "Nota Pública",
			Content:     "# Conteúdo",
			UpdatedAt:   time.Now().UTC(),
			Attachments: []domain.PublicSharedAttachment{},
		},
	}
	handler := NewPortabilityHandler(&fakeExportUseCases{}, shareSvc, nil)
	router := NewRouter(nil, RouterHandlers{Portability: handler}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/public/share/abc12345678901234567890", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK na rota pública sem sessão, obteve %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Robots-Tag"); got != "noindex, nofollow" {
		t.Fatalf("X-Robots-Tag inesperado: %q", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control inesperado: %q", got)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	docMap, _ := payload["document"].(map[string]any)
	if _, leakedWS := docMap["workspace_id"]; leakedWS {
		t.Fatal("workspace_id não pode vazar na resposta pública")
	}
}

func TestRouterExportAuditsExportExecute(t *testing.T) {
	pub := &captureAuditPub{}
	exportSvc := &fakeExportUseCases{
		res: &domain.ExportResult{
			Filename:    "nota.md",
			ContentType: "text/markdown; charset=utf-8",
			Data:        []byte("---\ntitle: \"Nota\"\n---\n"),
		},
	}
	handler := NewPortabilityHandler(exportSvc, &fakeShareUseCases{}, nil)
	router := NewRouter(nil, RouterHandlers{
		Portability:    handler,
		AuditPublisher: pub,
	}, nil)

	body := bytes.NewBufferString(`{"scope":"document","format":"markdown","document_id":"66666666-6666-4666-8666-666666666666"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/22222222-2222-4222-8222-222222222222/exports", body)
	req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("esperava 200 OK na exportação, obteve %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), `filename="nota.md"`) {
		t.Fatalf("Content-Disposition inesperado: %s", rec.Header().Get("Content-Disposition"))
	}
	if len(pub.events) != 1 || pub.events[0].Action != "export.execute" {
		t.Fatalf("Evento de auditoria export.execute esperado, obteve: %+v", pub.events)
	}
}
