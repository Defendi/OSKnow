package metrics

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRegistry_MetricsFormatAndErrorTracking(t *testing.T) {
	reg := NewRegistry("core")

	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", reg.Handler())
	mux.HandleFunc("/api/v1/workspaces/11111111-1111-4111-8111-111111111111/documents/22222222-2222-4222-8222-222222222222", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/v1/workspaces/99999999-9999-4999-8999-999999999999/documents/fail", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})

	handler := reg.Middleware(mux)

	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/workspaces/11111111-1111-4111-8111-111111111111/documents/22222222-2222-4222-8222-222222222222", nil)
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("esperava 200, obtido %d", rec1.Code)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/workspaces/99999999-9999-4999-8999-999999999999/documents/fail", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusInternalServerError {
		t.Fatalf("esperava 500, obtido %d", rec2.Code)
	}

	mReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	mRec := httptest.NewRecorder()
	handler.ServeHTTP(mRec, mReq)

	if mRec.Code != http.StatusOK {
		t.Fatalf("esperava 200 em /metrics, obtido %d", mRec.Code)
	}
	if ct := mRec.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain; version=0.0.4") {
		t.Errorf("Content-Type inesperado: %q", ct)
	}

	body := mRec.Body.String()
	expectedSubstrings := []string{
		`service_info{service="core"} 1`,
		`# TYPE http_requests_total counter`,
		`http_requests_total{service="core",method="GET",route="/api/v1/workspaces/:id/documents/:id",status="200",status_class="2xx"} 1`,
		`http_errors_total{service="core",method="POST",route="/api/v1/workspaces/:id/documents/:id",status="500",status_class="5xx"} 1`,
		`# TYPE http_request_duration_seconds histogram`,
		`http_request_duration_seconds_bucket{service="core",method="GET",route="/api/v1/workspaces/:id/documents/:id",le="+Inf"} 1`,
		`http_request_duration_seconds_count{service="core",method="GET",route="/api/v1/workspaces/:id/documents/:id"} 1`,
	}
	for _, sub := range expectedSubstrings {
		if !strings.Contains(body, sub) {
			t.Errorf("métrica esperada ausente: %q\nbody:\n%s", sub, body)
		}
	}

	// Garante ausência de IDs brutos (alta cardinalidade / PII)
	if strings.Contains(body, "11111111-1111-4111-8111-111111111111") || strings.Contains(body, "99999999-9999-4999-8999-999999999999") {
		t.Fatalf("UUID bruto vazou nas labels de /metrics:\n%s", body)
	}
}

func TestRegistry_ErrorsCountOnly5xx(t *testing.T) {
	reg := NewRegistry("core")

	mux := http.NewServeMux()
	mux.HandleFunc("/metrics", reg.Handler())
	mux.HandleFunc("/api/v1/ok", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/api/v1/bad-request", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	})
	mux.HandleFunc("/api/v1/unauthorized", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("/api/v1/not-found", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	mux.HandleFunc("/api/v1/internal-error", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	mux.HandleFunc("/api/v1/unavailable", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	})

	handler := reg.Middleware(mux)

	paths := []string{
		"/api/v1/ok",
		"/api/v1/bad-request",
		"/api/v1/unauthorized",
		"/api/v1/not-found",
		"/api/v1/internal-error",
		"/api/v1/unavailable",
	}
	for _, p := range paths {
		req := httptest.NewRequest(http.MethodGet, p, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
	}

	mReq := httptest.NewRequest(http.MethodGet, "/metrics", nil)
	mRec := httptest.NewRecorder()
	handler.ServeHTTP(mRec, mReq)

	body := mRec.Body.String()

	expected := []string{
		`# HELP http_errors_total Total number of HTTP server error responses (5xx).`,
		`http_requests_total{service="core",method="GET",route="/api/v1/ok",status="200",status_class="2xx"} 1`,
		`http_requests_total{service="core",method="GET",route="/api/v1/bad-request",status="400",status_class="4xx"} 1`,
		`http_requests_total{service="core",method="GET",route="/api/v1/unauthorized",status="401",status_class="4xx"} 1`,
		`http_requests_total{service="core",method="GET",route="/api/v1/not-found",status="404",status_class="4xx"} 1`,
		`http_requests_total{service="core",method="GET",route="/api/v1/internal-error",status="500",status_class="5xx"} 1`,
		`http_requests_total{service="core",method="GET",route="/api/v1/unavailable",status="503",status_class="5xx"} 1`,
		`http_errors_total{service="core",method="GET",route="/api/v1/internal-error",status="500",status_class="5xx"} 1`,
		`http_errors_total{service="core",method="GET",route="/api/v1/unavailable",status="503",status_class="5xx"} 1`,
	}
	for _, sub := range expected {
		if !strings.Contains(body, sub) {
			t.Errorf("métrica esperada ausente: %q\nbody:\n%s", sub, body)
		}
	}

	forbidden := []string{
		`http_errors_total{service="core",method="GET",route="/api/v1/bad-request"`,
		`http_errors_total{service="core",method="GET",route="/api/v1/unauthorized"`,
		`http_errors_total{service="core",method="GET",route="/api/v1/not-found"`,
		`http_errors_total{service="core",method="GET",route="/api/v1/ok"`,
	}
	for _, sub := range forbidden {
		if strings.Contains(body, sub) {
			t.Errorf("métrica 4xx/2xx não deveria aparecer em http_errors_total: %q\nbody:\n%s", sub, body)
		}
	}
}

func TestNormalizeRoute_LowCardinalityAndNoPII(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"/health", "/health"},
		{"/metrics", "/metrics"},
		{"/api/v1/workspaces/ws-abc-123/documents/doc-999/versions/12?raw=true", "/api/v1/workspaces/:id/documents/:id/versions/:id"},
		{"/api/v1/workspaces/11111111-1111-4111-8111-111111111111/members/maria@osknow.dev", "/api/v1/workspaces/:id/members/:id"},
		{"/api/v1/workspaces/ws-1/documents/move", "/api/v1/workspaces/:id/documents/move"},
		{"/auth/login", "/auth/login"},
		{"/wp-admin/install.php", "/*"},
	}

	for _, tc := range cases {
		if got := NormalizeRoute(tc.in); got != tc.want {
			t.Errorf("NormalizeRoute(%q) = %q, esperava %q", tc.in, got, tc.want)
		}
	}
}

func TestMiddleware_TraceparentAndCorrelationIDPropagation(t *testing.T) {
	reg := NewRegistry("gateway")

	var ctxCorrID, ctxTraceparent string
	h := reg.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctxCorrID = CorrelationIDFromContext(r.Context())
		ctxTraceparent = TraceparentFromContext(r.Context())
		w.WriteHeader(http.StatusNoContent)
	}))

	// 1. Sem headers: gera novos X-Correlation-ID e traceparent W3C
	req1 := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec1 := httptest.NewRecorder()
	h.ServeHTTP(rec1, req1)

	if ctxCorrID == "" || rec1.Header().Get(HeaderCorrelationID) != ctxCorrID {
		t.Errorf("X-Correlation-ID não propagado corretamente: ctx=%q hdr=%q", ctxCorrID, rec1.Header().Get(HeaderCorrelationID))
	}
	parts1 := strings.Split(ctxTraceparent, "-")
	if len(parts1) != 4 || parts1[0] != "00" || len(parts1[1]) != 32 || len(parts1[2]) != 16 || parts1[3] != "01" {
		t.Errorf("traceparent W3C inválido: %q", ctxTraceparent)
	}
	if rec1.Header().Get(HeaderTraceparent) != ctxTraceparent {
		t.Errorf("traceparent ausente no header de resposta")
	}

	// 2. Com traceparent válido: preserva trace_id e gera novo span_id
	incomingTraceID := "4bf92f3577b34da6a3ce929d0e0e4736"
	incomingSpanID := "00f067aa0ba902b7"
	req2 := httptest.NewRequest(http.MethodGet, "/health", nil)
	req2.Header.Set(HeaderCorrelationID, "corr-12345678")
	req2.Header.Set(HeaderTraceparent, "00-"+incomingTraceID+"-"+incomingSpanID+"-01")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)

	if ctxCorrID != "corr-12345678" {
		t.Errorf("esperava preservação de X-Correlation-ID, obtido %q", ctxCorrID)
	}
	parts2 := strings.Split(ctxTraceparent, "-")
	if len(parts2) != 4 || parts2[1] != incomingTraceID || parts2[2] == incomingSpanID {
		t.Errorf("esperava mesmo trace_id (%s) e novo span_id, obtido %q", incomingTraceID, ctxTraceparent)
	}
}

func TestRegistry_OTLPAsyncExport(t *testing.T) {
	received := make(chan bool, 1)
	otlpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/traces" && r.Method == http.MethodPost {
			select {
			case received <- true:
			default:
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer otlpSrv.Close()

	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", otlpSrv.URL)
	reg := NewRegistry("auth")
	h := reg.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	select {
	case ok := <-received:
		if !ok {
			t.Fatal("exportação OTLP falhou")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timeout aguardando exportação assíncrona de span OTLP")
	}
}
