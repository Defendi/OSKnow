package infrastructure

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/osknow/osknow/services/auth/internal/domain"
)

const (
	defaultGoogleAuthURL     = "https://accounts.google.com/o/oauth2/v2/auth"
	defaultGoogleTokenURL    = "https://oauth2.googleapis.com/token"
	defaultGoogleUserInfoURL = "https://openidconnect.googleapis.com/v1/userinfo"
)

// GoogleOAuthConfig define os parâmetros de integração OAuth 2.0 / OIDC do Google.
type GoogleOAuthConfig struct {
	ClientID     string
	ClientSecret string
	RedirectURI  string
	AuthURL      string
	TokenURL     string
	UserInfoURL  string
	HTTPClient   *http.Client
}

// GoogleOAuthProvider implementa domain.OAuthProvider para Google OAuth 2.0 / OIDC.
type GoogleOAuthProvider struct {
	cfg        GoogleOAuthConfig
	httpClient *http.Client
}

// NewGoogleOAuthProvider instancia o provedor OAuth Google com defaults seguros.
func NewGoogleOAuthProvider(cfg GoogleOAuthConfig) *GoogleOAuthProvider {
	if strings.TrimSpace(cfg.AuthURL) == "" {
		cfg.AuthURL = defaultGoogleAuthURL
	}
	if strings.TrimSpace(cfg.TokenURL) == "" {
		cfg.TokenURL = defaultGoogleTokenURL
	}
	if strings.TrimSpace(cfg.UserInfoURL) == "" {
		cfg.UserInfoURL = defaultGoogleUserInfoURL
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &GoogleOAuthProvider{
		cfg:        cfg,
		httpClient: client,
	}
}

// AuthCodeURL constrói a URL de autorização OIDC com state e nonce.
func (p *GoogleOAuthProvider) AuthCodeURL(state, nonce string) string {
	q := url.Values{}
	q.Set("client_id", p.cfg.ClientID)
	q.Set("redirect_uri", p.cfg.RedirectURI)
	q.Set("response_type", "code")
	q.Set("scope", "openid email profile")
	q.Set("state", state)
	if nonce != "" {
		q.Set("nonce", nonce)
	}
	q.Set("access_type", "online")
	q.Set("prompt", "select_account")

	sep := "?"
	if strings.Contains(p.cfg.AuthURL, "?") {
		sep = "&"
	}
	return p.cfg.AuthURL + sep + q.Encode()
}

type googleTokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
}

type googleUserInfoResponse struct {
	Sub           string `json:"sub"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Name          string `json:"name"`
}

// ExchangeAndFetchUserInfo troca o authorization code pelo access token e consulta o endpoint userinfo.
func (p *GoogleOAuthProvider) ExchangeAndFetchUserInfo(ctx context.Context, code string) (*domain.OAuthUserInfo, error) {
	form := url.Values{}
	form.Set("code", code)
	form.Set("client_id", p.cfg.ClientID)
	form.Set("client_secret", p.cfg.ClientSecret)
	form.Set("redirect_uri", p.cfg.RedirectURI)
	form.Set("grant_type", "authorization_code")

	tokenReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.TokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("%w: falha ao construir requisição de token", domain.ErrOAuthExchangeFailed)
	}
	tokenReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokenReq.Header.Set("Accept", "application/json")

	tokenResp, err := p.httpClient.Do(tokenReq)
	if err != nil {
		return nil, fmt.Errorf("%w: erro de rede ao trocar authorization code", domain.ErrOAuthExchangeFailed)
	}
	defer tokenResp.Body.Close()

	if tokenResp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(tokenResp.Body, 4096))
		return nil, fmt.Errorf("%w: provedor retornou status %d na troca de token", domain.ErrOAuthExchangeFailed, tokenResp.StatusCode)
	}

	var tok googleTokenResponse
	if err := json.NewDecoder(io.LimitReader(tokenResp.Body, 1<<20)).Decode(&tok); err != nil || strings.TrimSpace(tok.AccessToken) == "" {
		return nil, fmt.Errorf("%w: resposta de token inválida", domain.ErrOAuthExchangeFailed)
	}

	userReq, err := http.NewRequestWithContext(ctx, http.MethodGet, p.cfg.UserInfoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("%w: falha ao construir requisição userinfo", domain.ErrOAuthExchangeFailed)
	}
	userReq.Header.Set("Authorization", "Bearer "+tok.AccessToken)
	userReq.Header.Set("Accept", "application/json")

	userResp, err := p.httpClient.Do(userReq)
	if err != nil {
		return nil, fmt.Errorf("%w: erro de rede ao consultar userinfo", domain.ErrOAuthExchangeFailed)
	}
	defer userResp.Body.Close()

	if userResp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(userResp.Body, 4096))
		return nil, fmt.Errorf("%w: provedor retornou status %d no userinfo", domain.ErrOAuthExchangeFailed, userResp.StatusCode)
	}

	var info googleUserInfoResponse
	if err := json.NewDecoder(io.LimitReader(userResp.Body, 1<<20)).Decode(&info); err != nil {
		return nil, fmt.Errorf("%w: payload userinfo inválido", domain.ErrOAuthExchangeFailed)
	}

	return &domain.OAuthUserInfo{
		Sub:           strings.TrimSpace(info.Sub),
		Email:         strings.TrimSpace(info.Email),
		EmailVerified: info.EmailVerified,
		Name:          strings.TrimSpace(info.Name),
	}, nil
}
