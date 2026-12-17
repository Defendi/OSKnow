package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/osknow/osknow/services/gateway/internal/domain"
)

const (
	sessionCookieName    = "osknow_session"
	defaultAuthTimeout   = 3 * time.Second
	maxAuthResponseBytes = 1 << 20 // 1 MiB
)

// AuthClient consulta o serviço auth para validação fail-closed de sessões.
type AuthClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewAuthClient cria um cliente HTTP reutilizável com timeout curto para o serviço auth.
func NewAuthClient(baseURL string, timeout time.Duration) *AuthClient {
	if timeout <= 0 {
		timeout = defaultAuthTimeout
	}
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   2 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       60 * time.Second,
		TLSHandshakeTimeout:   3 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &AuthClient{
		baseURL: strings.TrimRight(strings.TrimSpace(baseURL), "/"),
		httpClient: &http.Client{
			Timeout:   timeout,
			Transport: transport,
		},
	}
}

// ValidateSession consulta GET /auth/me no serviço auth encaminhando o cookie de sessão.
func (c *AuthClient) ValidateSession(ctx context.Context, sessionToken string, correlationID string) (*domain.SessionInfo, error) {
	token := strings.TrimSpace(sessionToken)
	if token == "" {
		return nil, domain.ErrUnauthorized
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/auth/me", nil)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrAuthUnavailable, err)
	}

	req.AddCookie(&http.Cookie{
		Name:  sessionCookieName,
		Value: token,
	})
	if strings.TrimSpace(correlationID) != "" {
		req.Header.Set("X-Correlation-ID", correlationID)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrAuthUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, domain.ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status inesperado %d", domain.ErrAuthUnavailable, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAuthResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: erro ao ler resposta de sessão: %v", domain.ErrAuthUnavailable, err)
	}

	var info domain.SessionInfo
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("%w: payload de sessão inválido: %v", domain.ErrAuthUnavailable, err)
	}

	if strings.TrimSpace(info.User.ID) == "" || info.Workspace == nil || strings.TrimSpace(info.Workspace.ID) == "" {
		return nil, domain.ErrUnauthorized
	}

	return &info, nil
}
