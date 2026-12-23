package metrics

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	HeaderCorrelationID = "X-Correlation-ID"
	HeaderTraceparent   = "traceparent"
)

type contextKey string

const (
	correlationIDContextKey contextKey = "metrics_correlation_id"
	traceparentContextKey   contextKey = "metrics_traceparent"
)

var defaultBuckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

var idParentSegments = map[string]bool{
	"workspaces":  true,
	"collections": true,
	"notebooks":   true,
	"documents":   true,
	"members":     true,
	"invitations": true,
	"permissions": true,
	"api-keys":    true,
	"mcp-tokens":  true,
	"imports":     true,
	"jobs":        true,
	"relations":   true,
	"versions":    true,
}

type requestMetricKey struct {
	Method      string
	Route       string
	Status      string
	StatusClass string
}

type durationMetricKey struct {
	Method string
	Route  string
}

type durationStats struct {
	BucketCounts []uint64
	Sum          float64
	Count        uint64
}

type spanPayload struct {
	TraceID    string
	SpanID     string
	ParentID   string
	Name       string
	Service    string
	StartNano  int64
	EndNano    int64
	StatusCode int
}

// Registry armazena métricas HTTP em memória no formato Prometheus/OpenMetrics
// e gerencia propagação de traceparent e X-Correlation-ID.
type Registry struct {
	serviceName  string
	buckets      []float64
	mu           sync.RWMutex
	requests     map[requestMetricKey]uint64
	errors       map[requestMetricKey]uint64
	durations    map[durationMetricKey]*durationStats
	otlpEndpoint string
	otlpClient   *http.Client
	spanCh       chan spanPayload
}

// NewRegistry cria um registro de métricas para o serviço informado.
func NewRegistry(serviceName string) *Registry {
	r := &Registry{
		serviceName:  strings.TrimSpace(serviceName),
		buckets:      append([]float64(nil), defaultBuckets...),
		requests:     make(map[requestMetricKey]uint64),
		errors:       make(map[requestMetricKey]uint64),
		durations:    make(map[durationMetricKey]*durationStats),
		otlpEndpoint: strings.TrimRight(strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")), "/"),
		otlpClient:   &http.Client{Timeout: 2 * time.Second},
	}
	if r.serviceName == "" {
		r.serviceName = "unknown"
	}
	if r.otlpEndpoint != "" {
		r.spanCh = make(chan spanPayload, 256)
		go r.spanWorker()
	}
	return r
}

// CorrelationIDFromContext retorna o X-Correlation-ID armazenado pelo middleware.
func CorrelationIDFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(correlationIDContextKey).(string); ok {
		return v
	}
	return ""
}

// TraceparentFromContext retorna o header traceparent armazenado pelo middleware.
func TraceparentFromContext(ctx context.Context) string {
	if v, ok := ctx.Value(traceparentContextKey).(string); ok {
		return v
	}
	return ""
}

// Middleware instrumenta requisições HTTP com métricas, X-Correlation-ID e W3C traceparent.
func (r *Registry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		startedAt := time.Now()

		corrID := sanitizeOrGenerateCorrelationID(req.Header.Get(HeaderCorrelationID))
		traceID, parentSpanID, spanID, traceparent := resolveTraceparent(req.Header.Get(HeaderTraceparent))

		req.Header.Set(HeaderCorrelationID, corrID)
		req.Header.Set(HeaderTraceparent, traceparent)
		w.Header().Set(HeaderCorrelationID, corrID)
		w.Header().Set(HeaderTraceparent, traceparent)

		ctx := context.WithValue(req.Context(), correlationIDContextKey, corrID)
		ctx = context.WithValue(ctx, traceparentContextKey, traceparent)

		rec := &statusRecorder{ResponseWriter: w, statusCode: http.StatusOK}
		next.ServeHTTP(rec, req.WithContext(ctx))

		elapsed := time.Since(startedAt)
		route := NormalizeRoute(req.URL.Path)
		r.record(req.Method, route, rec.statusCode, elapsed.Seconds())

		if r.spanCh != nil {
			select {
			case r.spanCh <- spanPayload{
				TraceID:    traceID,
				SpanID:     spanID,
				ParentID:   parentSpanID,
				Name:       req.Method + " " + route,
				Service:    r.serviceName,
				StartNano:  startedAt.UnixNano(),
				EndNano:    startedAt.Add(elapsed).UnixNano(),
				StatusCode: rec.statusCode,
			}:
			default:
			}
		}
	})
}

// Handler expõe as métricas coletadas no formato Prometheus/OpenMetrics (text/plain; version=0.0.4).
func (r *Registry) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, req *http.Request) {
		if req.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		var buf bytes.Buffer
		r.writePrometheus(&buf)

		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(buf.Bytes())
	}
}

func (r *Registry) record(method, route string, statusCode int, durationSec float64) {
	statusStr := strconv.Itoa(statusCode)
	statusClass := fmt.Sprintf("%dxx", statusCode/100)
	reqKey := requestMetricKey{
		Method:      method,
		Route:       route,
		Status:      statusStr,
		StatusClass: statusClass,
	}
	durKey := durationMetricKey{
		Method: method,
		Route:  route,
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	r.requests[reqKey]++
	if statusCode >= 400 {
		r.errors[reqKey]++
	}

	ds, ok := r.durations[durKey]
	if !ok {
		ds = &durationStats{
			BucketCounts: make([]uint64, len(r.buckets)),
		}
		r.durations[durKey] = ds
	}
	ds.Count++
	ds.Sum += durationSec
	for i, bound := range r.buckets {
		if durationSec <= bound {
			ds.BucketCounts[i]++
		}
	}
}

func (r *Registry) writePrometheus(buf *bytes.Buffer) {
	svc := escapeLabel(r.serviceName)

	buf.WriteString("# HELP service_info Static information about the service.\n")
	buf.WriteString("# TYPE service_info gauge\n")
	fmt.Fprintf(buf, "service_info{service=%q} 1\n", svc)

	r.mu.RLock()
	defer r.mu.RUnlock()

	reqKeys := make([]requestMetricKey, 0, len(r.requests))
	for k := range r.requests {
		reqKeys = append(reqKeys, k)
	}
	sort.Slice(reqKeys, func(i, j int) bool {
		if reqKeys[i].Method != reqKeys[j].Method {
			return reqKeys[i].Method < reqKeys[j].Method
		}
		if reqKeys[i].Route != reqKeys[j].Route {
			return reqKeys[i].Route < reqKeys[j].Route
		}
		return reqKeys[i].Status < reqKeys[j].Status
	})

	buf.WriteString("# HELP http_requests_total Total number of HTTP requests.\n")
	buf.WriteString("# TYPE http_requests_total counter\n")
	for _, k := range reqKeys {
		fmt.Fprintf(buf,
			"http_requests_total{service=%q,method=%q,route=%q,status=%q,status_class=%q} %d\n",
			svc, escapeLabel(k.Method), escapeLabel(k.Route), escapeLabel(k.Status), escapeLabel(k.StatusClass), r.requests[k],
		)
	}

	errKeys := make([]requestMetricKey, 0, len(r.errors))
	for k := range r.errors {
		errKeys = append(errKeys, k)
	}
	sort.Slice(errKeys, func(i, j int) bool {
		if errKeys[i].Method != errKeys[j].Method {
			return errKeys[i].Method < errKeys[j].Method
		}
		if errKeys[i].Route != errKeys[j].Route {
			return errKeys[i].Route < errKeys[j].Route
		}
		return errKeys[i].Status < errKeys[j].Status
	})

	buf.WriteString("# HELP http_errors_total Total number of HTTP error responses (4xx and 5xx).\n")
	buf.WriteString("# TYPE http_errors_total counter\n")
	for _, k := range errKeys {
		fmt.Fprintf(buf,
			"http_errors_total{service=%q,method=%q,route=%q,status=%q,status_class=%q} %d\n",
			svc, escapeLabel(k.Method), escapeLabel(k.Route), escapeLabel(k.Status), escapeLabel(k.StatusClass), r.errors[k],
		)
	}

	durKeys := make([]durationMetricKey, 0, len(r.durations))
	for k := range r.durations {
		durKeys = append(durKeys, k)
	}
	sort.Slice(durKeys, func(i, j int) bool {
		if durKeys[i].Method != durKeys[j].Method {
			return durKeys[i].Method < durKeys[j].Method
		}
		return durKeys[i].Route < durKeys[j].Route
	})

	buf.WriteString("# HELP http_request_duration_seconds HTTP request latency distribution in seconds.\n")
	buf.WriteString("# TYPE http_request_duration_seconds histogram\n")
	for _, k := range durKeys {
		ds := r.durations[k]
		m := escapeLabel(k.Method)
		rt := escapeLabel(k.Route)
		for i, bound := range r.buckets {
			fmt.Fprintf(buf,
				"http_request_duration_seconds_bucket{service=%q,method=%q,route=%q,le=%q} %d\n",
				svc, m, rt, strconv.FormatFloat(bound, 'g', -1, 64), ds.BucketCounts[i],
			)
		}
		fmt.Fprintf(buf,
			"http_request_duration_seconds_bucket{service=%q,method=%q,route=%q,le=\"+Inf\"} %d\n",
			svc, m, rt, ds.Count,
		)
		fmt.Fprintf(buf,
			"http_request_duration_seconds_sum{service=%q,method=%q,route=%q} %.6f\n",
			svc, m, rt, ds.Sum,
		)
		fmt.Fprintf(buf,
			"http_request_duration_seconds_count{service=%q,method=%q,route=%q} %d\n",
			svc, m, rt, ds.Count,
		)
	}
}

// NormalizeRoute converte paths com IDs ou parâmetros dinâmicos em templates de baixa cardinalidade.
func NormalizeRoute(rawPath string) string {
	path := strings.SplitN(strings.TrimSpace(rawPath), "?", 2)[0]
	if path == "" || path == "/" {
		return "/"
	}

	knownPrefixes := []string{"/api/", "/api", "/auth/", "/auth", "/health", "/metrics", "/services/", "/internal/", "/login"}
	known := false
	for _, p := range knownPrefixes {
		if path == p || strings.HasPrefix(path, p) {
			known = true
			break
		}
	}
	if !known {
		return "/*"
	}

	parts := strings.Split(strings.Trim(path, "/"), "/")
	out := make([]string, 0, len(parts))
	for i, seg := range parts {
		if seg == "" {
			continue
		}
		if i > 0 && idParentSegments[parts[i-1]] && !isStaticSubresource(seg) {
			out = append(out, ":id")
			continue
		}
		if isDynamicSegment(seg) {
			out = append(out, ":id")
			continue
		}
		out = append(out, seg)
	}

	return "/" + strings.Join(out, "/")
}

func isStaticSubresource(seg string) bool {
	switch seg {
	case "accept", "move", "diff", "restore", "validate", "export", "health":
		return true
	default:
		return false
	}
}

func isDynamicSegment(seg string) bool {
	if _, err := strconv.Atoi(seg); err == nil {
		return true
	}
	if isUUID(seg) {
		return true
	}
	if strings.Contains(seg, "@") {
		return true
	}
	return false
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !isHexChar(c) {
			return false
		}
	}
	return true
}

func isHexChar(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func escapeLabel(v string) string {
	v = strings.ReplaceAll(v, `\`, `\\`)
	v = strings.ReplaceAll(v, `"`, `\"`)
	v = strings.ReplaceAll(v, "\n", `\n`)
	return v
}

func sanitizeOrGenerateCorrelationID(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 8 && len(trimmed) <= 64 {
		valid := true
		for i := 0; i < len(trimmed); i++ {
			c := trimmed[i]
			if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_') {
				valid = false
				break
			}
		}
		if valid {
			return trimmed
		}
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("req-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func resolveTraceparent(raw string) (traceID, parentSpanID, spanID, header string) {
	spanID = randomHex(8)
	trimmed := strings.TrimSpace(raw)
	parts := strings.Split(trimmed, "-")
	if len(parts) == 4 && len(parts[0]) == 2 && len(parts[1]) == 32 && len(parts[2]) == 16 && len(parts[3]) == 2 &&
		isAllHex(parts[1]) && isAllHex(parts[2]) && !isAllZero(parts[1]) && !isAllZero(parts[2]) {
		traceID = strings.ToLower(parts[1])
		parentSpanID = strings.ToLower(parts[2])
		return traceID, parentSpanID, spanID, fmt.Sprintf("00-%s-%s-01", traceID, spanID)
	}
	traceID = randomHex(16)
	return traceID, "", spanID, fmt.Sprintf("00-%s-%s-01", traceID, spanID)
}

func randomHex(numBytes int) string {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%0*x", numBytes*2, time.Now().UnixNano())[:numBytes*2]
	}
	return hex.EncodeToString(b)
}

func isAllHex(s string) bool {
	for i := 0; i < len(s); i++ {
		if !isHexChar(s[i]) {
			return false
		}
	}
	return true
}

func isAllZero(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] != '0' {
			return false
		}
	}
	return true
}

func (r *Registry) spanWorker() {
	endpoint := r.otlpEndpoint
	if !strings.HasSuffix(endpoint, "/v1/traces") {
		endpoint += "/v1/traces"
	}

	for sp := range r.spanCh {
		payload := map[string]any{
			"resourceSpans": []map[string]any{
				{
					"resource": map[string]any{
						"attributes": []map[string]any{
							{"key": "service.name", "value": map[string]string{"stringValue": sp.Service}},
						},
					},
					"scopeSpans": []map[string]any{
						{
							"spans": []map[string]any{
								{
									"traceId":           sp.TraceID,
									"spanId":            sp.SpanID,
									"parentSpanId":      sp.ParentID,
									"name":              sp.Name,
									"kind":              2,
									"startTimeUnixNano": strconv.FormatInt(sp.StartNano, 10),
									"endTimeUnixNano":   strconv.FormatInt(sp.EndNano, 10),
									"attributes": []map[string]any{
										{"key": "http.status_code", "value": map[string]int{"intValue": sp.StatusCode}},
									},
								},
							},
						},
					},
				},
			},
		}

		body, err := json.Marshal(payload)
		if err != nil {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			resp, doErr := r.otlpClient.Do(req)
			if doErr == nil {
				_ = resp.Body.Close()
			}
		}
		cancel()
	}
}

type statusRecorder struct {
	http.ResponseWriter
	statusCode int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.statusCode = code
	s.ResponseWriter.WriteHeader(code)
}
