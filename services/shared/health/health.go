package health

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"
)

const (
	StatusHealthy     = "saudável"
	StatusDegraded    = "degradado"
	StatusUnavailable = "indisponível"

	defaultCheckTimeout = 1500 * time.Millisecond
)

// DependencyCheck representa a verificação de uma dependência crítica com contexto.
type DependencyCheck func(ctx context.Context) error

// Response representa o payload JSON padrão do endpoint /health.
type Response struct {
	Service      string            `json:"service"`
	Status       string            `json:"status"`
	Dependencies map[string]string `json:"dependencies,omitempty"`
	Timestamp    string            `json:"timestamp"`
}

// Handler retorna um http.HandlerFunc fail-closed para /health.
// Se qualquer dependência crítica falhar, responde HTTP 503 com status "indisponível".
func Handler(serviceName string, checks map[string]DependencyCheck, timeout time.Duration) http.HandlerFunc {
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		deps := make(map[string]string, len(checks))
		allHealthy := true

		for name, fn := range checks {
			if fn == nil {
				deps[name] = "down"
				allHealthy = false
				continue
			}
			if err := fn(ctx); err != nil {
				deps[name] = "down"
				allHealthy = false
				continue
			}
			deps[name] = "up"
		}

		status := StatusHealthy
		httpCode := http.StatusOK
		if !allHealthy {
			status = StatusUnavailable
			httpCode = http.StatusServiceUnavailable
		}

		payload := Response{
			Service:      serviceName,
			Status:       status,
			Dependencies: deps,
			Timestamp:    time.Now().UTC().Format(time.RFC3339),
		}

		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(httpCode)
		_ = json.NewEncoder(w).Encode(payload)
	}
}

// TCPCheckFromURL valida a URL de conexão (ex.: postgres://...) e retorna um DependencyCheck
// que verifica conectividade TCP até o host:port alvo.
func TCPCheckFromURL(rawURL string, defaultPort string) (DependencyCheck, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return nil, fmt.Errorf("health: URL inválida: %w", err)
	}
	host := parsed.Hostname()
	if host == "" {
		return nil, fmt.Errorf("health: host ausente na URL")
	}
	port := parsed.Port()
	if port == "" {
		port = defaultPort
	}
	if port == "" {
		return nil, fmt.Errorf("health: porta ausente na URL")
	}
	addr := net.JoinHostPort(host, port)

	return func(ctx context.Context) error {
		dialer := net.Dialer{}
		conn, dialErr := dialer.DialContext(ctx, "tcp", addr)
		if dialErr != nil {
			return fmt.Errorf("falha ao conectar em %s: %w", addr, dialErr)
		}
		_ = conn.Close()
		return nil
	}, nil
}

// WriteGuard bloqueia requisições de escrita (POST, PUT, PATCH, DELETE) em modo fail-closed
// com HTTP 503 quando a verificação da dependência crítica falhar.
func WriteGuard(check DependencyCheck) func(http.Handler) http.Handler {
	return WriteGuardWithTimeout(check, defaultCheckTimeout)
}

// WriteGuardWithTimeout é a variante configurável de WriteGuard com timeout explícito.
func WriteGuardWithTimeout(check DependencyCheck, timeout time.Duration) func(http.Handler) http.Handler {
	if timeout <= 0 {
		timeout = defaultCheckTimeout
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if next == nil {
				http.NotFound(w, r)
				return
			}
			if check == nil || !isWriteMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			ctx, cancel := context.WithTimeout(r.Context(), timeout)
			defer cancel()

			if err := check(ctx); err != nil {
				w.Header().Set("Content-Type", "application/json; charset=utf-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				_ = json.NewEncoder(w).Encode(map[string]string{
					"error": "serviço temporariamente indisponível",
				})
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

func isWriteMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}
