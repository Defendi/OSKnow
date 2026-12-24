package application

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// SSRFURLValidator valida URLs contra SSRF e cria clientes HTTP seguros.
type SSRFURLValidator interface {
	ValidateURL(ctx context.Context, rawURL string) error
	NewSafeHTTPClient(timeout time.Duration) *http.Client
}

// SecretEncryptor cifra e decifra segredos de webhook em repouso.
type SecretEncryptor interface {
	Encrypt(plaintext string) (string, error)
	Decrypt(encoded string) (string, error)
}

// CreateWebhookInput representa o payload de criação de webhook.
type CreateWebhookInput struct {
	Name          string            `json:"name"`
	TargetURL     string            `json:"target_url"`
	Events        []string          `json:"events"`
	CustomHeaders map[string]string `json:"custom_headers"`
	Secret        string            `json:"secret"`
}

// CreateWebhookResult retorna o webhook criado e o segredo em texto claro uma única vez.
type CreateWebhookResult struct {
	Webhook domain.Webhook `json:"webhook"`
	Secret  string         `json:"secret"`
}

// UpdateWebhookInput representa os campos editáveis de um webhook.
type UpdateWebhookInput struct {
	Name          *string           `json:"name"`
	TargetURL     *string           `json:"target_url"`
	Events        []string          `json:"events"`
	CustomHeaders map[string]string `json:"custom_headers"`
	IsActive      *bool             `json:"is_active"`
	RotateSecret  bool              `json:"rotate_secret"`
}

// UpdateWebhookResult retorna o webhook atualizado e, opcionalmente, o novo segredo em caso de rotação.
type UpdateWebhookResult struct {
	Webhook domain.Webhook `json:"webhook"`
	Secret  string         `json:"secret,omitempty"`
}

// WebhookService gerencia CRUD, validação anti-SSRF, testes e histórico de entregas de webhooks.
type WebhookService struct {
	wsRepo     domain.WorkspaceRepository
	repo       domain.EcosystemRepository
	ssrf       SSRFURLValidator
	cipher     SecretEncryptor
	httpClient *http.Client
	nowFn      func() time.Time
}

// NewWebhookService cria uma instância do serviço de webhooks.
func NewWebhookService(
	wsRepo domain.WorkspaceRepository,
	repo domain.EcosystemRepository,
	ssrf SSRFURLValidator,
	cipher SecretEncryptor,
) *WebhookService {
	var client *http.Client
	if ssrf != nil {
		client = ssrf.NewSafeHTTPClient(10 * time.Second)
	} else {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &WebhookService{
		wsRepo:     wsRepo,
		repo:       repo,
		ssrf:       ssrf,
		cipher:     cipher,
		httpClient: client,
		nowFn:      func() time.Time { return time.Now().UTC() },
	}
}

// WithHTTPClient permite sobrescrever o cliente HTTP em testes unitários.
func (s *WebhookService) WithHTTPClient(client *http.Client) *WebhookService {
	if client != nil {
		s.httpClient = client
	}
	return s
}

// ListWebhooks lista os webhooks do workspace sem expor segredos e mascarando cabeçalhos sensíveis.
func (s *WebhookService) ListWebhooks(ctx context.Context, userID, workspaceID string) ([]domain.Webhook, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}
	if _, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	items, err := s.repo.ListWebhooks(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	for i := range items {
		items[i].SecretCipher = ""
		items[i].CustomHeaders = MaskSensitiveHeaders(items[i].CustomHeaders)
	}
	return items, nil
}

// CreateWebhook valida URL anti-SSRF, eventos, cifra o segredo e persiste o webhook.
func (s *WebhookService) CreateWebhook(ctx context.Context, userID, workspaceID string, input CreateWebhookInput) (*CreateWebhookResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) {
		return nil, fmt.Errorf("%w: workspace_id inválido", domain.ErrValidation)
	}

	ws, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if ws != nil && strings.EqualFold(ws.Status, "suspended") {
		return nil, domain.ErrWorkspaceSuspended
	}
	if ws != nil && ws.Role != domain.RoleAdministrator && !ws.IsPersonal {
		return nil, fmt.Errorf("%w: permissão de administrador necessária para criar webhooks", domain.ErrForbidden)
	}

	name := strings.TrimSpace(input.Name)
	if name == "" || len([]rune(name)) > 120 {
		return nil, fmt.Errorf("%w: nome do webhook é obrigatório (até 120 caracteres)", domain.ErrValidation)
	}

	targetURL := strings.TrimSpace(input.TargetURL)
	if s.ssrf != nil {
		if err := s.ssrf.ValidateURL(ctx, targetURL); err != nil {
			return nil, err
		}
	}

	events, err := sanitizeWebhookEvents(input.Events)
	if err != nil {
		return nil, err
	}

	headers, err := sanitizeCustomHeaders(input.CustomHeaders)
	if err != nil {
		return nil, err
	}

	rawSecret := strings.TrimSpace(input.Secret)
	if rawSecret == "" {
		rawSecret, err = generateWebhookSecret()
		if err != nil {
			return nil, fmt.Errorf("erro ao gerar segredo de webhook: %w", err)
		}
	}
	if len(rawSecret) < 12 || len(rawSecret) > 256 {
		return nil, fmt.Errorf("%w: segredo do webhook deve ter entre 12 e 256 caracteres", domain.ErrValidation)
	}

	cipherText := rawSecret
	if s.cipher != nil {
		cipherText, err = s.cipher.Encrypt(rawSecret)
		if err != nil {
			return nil, fmt.Errorf("erro ao cifrar segredo de webhook: %w", err)
		}
	}

	created, err := s.repo.CreateWebhook(ctx, domain.CreateWebhookParams{
		WorkspaceID:   workspaceID,
		Name:          name,
		TargetURL:     targetURL,
		SecretCipher:  cipherText,
		SecretPrefix:  webhookSecretPrefix(rawSecret),
		Events:        events,
		CustomHeaders: headers,
		CreatedBy:     userID,
	})
	if err != nil {
		return nil, err
	}

	created.SecretCipher = ""
	created.CustomHeaders = MaskSensitiveHeaders(created.CustomHeaders)
	return &CreateWebhookResult{
		Webhook: *created,
		Secret:  rawSecret,
	}, nil
}

// UpdateWebhook atualiza configurações de um webhook, revalidando anti-SSRF se target_url mudar.
func (s *WebhookService) UpdateWebhook(ctx context.Context, userID, workspaceID, webhookID string, input UpdateWebhookInput) (*UpdateWebhookResult, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(webhookID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	ws, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if ws != nil && strings.EqualFold(ws.Status, "suspended") {
		return nil, domain.ErrWorkspaceSuspended
	}
	if ws != nil && ws.Role != domain.RoleAdministrator && !ws.IsPersonal {
		return nil, fmt.Errorf("%w: permissão de administrador necessária", domain.ErrForbidden)
	}

	params := domain.UpdateWebhookParams{
		WorkspaceID: workspaceID,
		WebhookID:   webhookID,
		IsActive:    input.IsActive,
	}

	if input.Name != nil {
		n := strings.TrimSpace(*input.Name)
		if n == "" || len([]rune(n)) > 120 {
			return nil, fmt.Errorf("%w: nome do webhook inválido", domain.ErrValidation)
		}
		params.Name = &n
	}

	if input.TargetURL != nil {
		u := strings.TrimSpace(*input.TargetURL)
		if s.ssrf != nil {
			if err := s.ssrf.ValidateURL(ctx, u); err != nil {
				return nil, err
			}
		}
		params.TargetURL = &u
	}

	if input.Events != nil {
		events, err := sanitizeWebhookEvents(input.Events)
		if err != nil {
			return nil, err
		}
		params.Events = events
	}

	if input.CustomHeaders != nil {
		headers, err := sanitizeCustomHeaders(input.CustomHeaders)
		if err != nil {
			return nil, err
		}
		params.CustomHeaders = headers
		params.HasHeaders = true
	}

	var rotatedSecret string
	if input.RotateSecret {
		rotatedSecret, err = generateWebhookSecret()
		if err != nil {
			return nil, fmt.Errorf("erro ao rotacionar segredo de webhook: %w", err)
		}
		cipherText := rotatedSecret
		if s.cipher != nil {
			cipherText, err = s.cipher.Encrypt(rotatedSecret)
			if err != nil {
				return nil, fmt.Errorf("erro ao cifrar segredo rotacionado: %w", err)
			}
		}
		prefix := webhookSecretPrefix(rotatedSecret)
		params.SecretCipher = &cipherText
		params.SecretPrefix = &prefix
	}

	updated, err := s.repo.UpdateWebhook(ctx, params)
	if err != nil {
		return nil, err
	}

	updated.SecretCipher = ""
	updated.CustomHeaders = MaskSensitiveHeaders(updated.CustomHeaders)
	return &UpdateWebhookResult{
		Webhook: *updated,
		Secret:  rotatedSecret,
	}, nil
}

// DeleteWebhook remove um webhook do workspace.
func (s *WebhookService) DeleteWebhook(ctx context.Context, userID, workspaceID, webhookID string) error {
	if !IsValidUUID(userID) {
		return fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(webhookID) {
		return fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	ws, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
	if err != nil {
		return err
	}
	if ws != nil && ws.Role != domain.RoleAdministrator && !ws.IsPersonal {
		return fmt.Errorf("%w: permissão de administrador necessária", domain.ErrForbidden)
	}

	return s.repo.DeleteWebhook(ctx, workspaceID, webhookID)
}

// TestWebhook envia um evento sintético webhook.test assinado com HMAC-SHA256 e grava o histórico.
func (s *WebhookService) TestWebhook(ctx context.Context, userID, workspaceID, webhookID string) (*domain.WebhookDelivery, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(webhookID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}

	ws, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID)
	if err != nil {
		return nil, err
	}
	if ws != nil && strings.EqualFold(ws.Status, "suspended") {
		return nil, domain.ErrWorkspaceSuspended
	}

	wh, err := s.repo.GetWebhook(ctx, workspaceID, webhookID)
	if err != nil {
		return nil, err
	}

	if s.ssrf != nil {
		if err := s.ssrf.ValidateURL(ctx, wh.TargetURL); err != nil {
			return nil, err
		}
	}

	rawSecret := wh.SecretCipher
	if s.cipher != nil {
		rawSecret, err = s.cipher.Decrypt(wh.SecretCipher)
		if err != nil {
			return nil, fmt.Errorf("erro ao decifrar segredo do webhook: %w", err)
		}
	}

	deliveryID, err := generateRandomHex(16)
	if err != nil {
		deliveryID = fmt.Sprintf("test-%d", s.nowFn().UnixNano())
	}

	payload := map[string]any{
		"event":        domain.WebhookEventTest,
		"delivery_id":  deliveryID,
		"workspace_id": workspaceID,
		"webhook_id":   webhookID,
		"timestamp":    s.nowFn().Format(time.RFC3339),
		"data": map[string]any{
			"message": "Evento de teste enviado pelo OSKnow",
		},
	}
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("erro ao serializar payload de teste: %w", err)
	}

	signature := ComputeWebhookSignature(rawSecret, bodyBytes)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, wh.TargetURL, bytes.NewReader(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: URL de destino inválida", domain.ErrValidation)
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("User-Agent", "OSKnow-Webhooks/1.2")
	req.Header.Set("X-OSKnow-Event", domain.WebhookEventTest)
	req.Header.Set("X-OSKnow-Delivery", deliveryID)
	req.Header.Set("X-OSKnow-Delivery-ID", deliveryID)
	req.Header.Set("X-OSKnow-Signature-256", signature)
	for k, v := range wh.CustomHeaders {
		if isReservedWebhookHeader(k) {
			continue
		}
		req.Header.Set(k, v)
	}

	started := time.Now()
	resp, reqErr := s.httpClient.Do(req)
	durationMs := int(time.Since(started).Milliseconds())
	if durationMs < 0 {
		durationMs = 0
	}

	statusCode := 0
	errMsg := ""
	if reqErr != nil {
		errMsg = truncateWebhookError(reqErr.Error())
	} else {
		statusCode = resp.StatusCode
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		_ = resp.Body.Close()
		if statusCode < 200 || statusCode >= 300 {
			errMsg = fmt.Sprintf("HTTP %d", statusCode)
		}
	}

	return s.repo.CreateWebhookDelivery(ctx, domain.CreateWebhookDeliveryParams{
		WebhookID:    wh.ID,
		WorkspaceID:  workspaceID,
		EventType:    domain.WebhookEventTest,
		StatusCode:   statusCode,
		Attempt:      1,
		DurationMs:   durationMs,
		ErrorMessage: errMsg,
		DeliveredAt:  s.nowFn(),
	})
}

// ListDeliveries retorna o histórico de entregas de um webhook.
func (s *WebhookService) ListDeliveries(ctx context.Context, userID, workspaceID, webhookID string, limit int) ([]domain.WebhookDelivery, error) {
	if !IsValidUUID(userID) {
		return nil, fmt.Errorf("%w: user_id inválido", domain.ErrUnauthorized)
	}
	if !IsValidUUID(workspaceID) || !IsValidUUID(webhookID) {
		return nil, fmt.Errorf("%w: identificador inválido", domain.ErrValidation)
	}
	if _, err := s.wsRepo.GetWorkspaceForMember(ctx, workspaceID, userID); err != nil {
		return nil, err
	}
	if _, err := s.repo.GetWebhook(ctx, workspaceID, webhookID); err != nil {
		return nil, err
	}
	return s.repo.ListWebhookDeliveries(ctx, workspaceID, webhookID, limit)
}

// ComputeWebhookSignature calcula X-OSKnow-Signature-256: sha256=<hmac-sha256-hex>.
func ComputeWebhookSignature(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// MaskSensitiveHeaders mascara valores de cabeçalhos sensíveis (Authorization, Token, Key, Secret, Cookie).
func MaskSensitiveHeaders(in map[string]string) map[string]string {
	out := make(map[string]string, len(in))
	for k, v := range in {
		lower := strings.ToLower(strings.TrimSpace(k))
		if strings.Contains(lower, "auth") ||
			strings.Contains(lower, "token") ||
			strings.Contains(lower, "secret") ||
			strings.Contains(lower, "key") ||
			strings.Contains(lower, "cookie") ||
			strings.Contains(lower, "password") {
			out[k] = "••••••••"
		} else {
			out[k] = v
		}
	}
	return out
}

func sanitizeWebhookEvents(events []string) ([]string, error) {
	if len(events) == 0 {
		return nil, fmt.Errorf("%w: selecione ao menos um evento", domain.ErrValidation)
	}
	seen := make(map[string]struct{}, len(events))
	out := make([]string, 0, len(events))
	for _, ev := range events {
		trimmed := strings.TrimSpace(ev)
		if !domain.IsAllowedWebhookEvent(trimmed) {
			return nil, fmt.Errorf("%w: evento não suportado (%s)", domain.ErrValidation, trimmed)
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: selecione ao menos um evento válido", domain.ErrValidation)
	}
	return out, nil
}

func sanitizeCustomHeaders(in map[string]string) (map[string]string, error) {
	if len(in) > 20 {
		return nil, fmt.Errorf("%w: máximo de 20 cabeçalhos customizados", domain.ErrValidation)
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		key := strings.TrimSpace(k)
		val := strings.TrimSpace(v)
		if key == "" {
			continue
		}
		if len(key) > 100 || len(val) > 1000 || strings.ContainsAny(key, "\r\n:") || strings.ContainsAny(val, "\r\n") {
			return nil, fmt.Errorf("%w: cabeçalho customizado inválido (%s)", domain.ErrValidation, key)
		}
		if isReservedWebhookHeader(key) {
			continue
		}
		out[key] = val
	}
	return out, nil
}

func isReservedWebhookHeader(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return lower == "host" ||
		lower == "content-length" ||
		strings.HasPrefix(lower, "x-osknow-")
}

func generateWebhookSecret() (string, error) {
	hexPart, err := generateRandomHex(32)
	if err != nil {
		return "", err
	}
	return "whsec_" + hexPart, nil
}

func generateRandomHex(numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func webhookSecretPrefix(raw string) string {
	if len(raw) <= 12 {
		return raw
	}
	return raw[:12]
}

func truncateWebhookError(msg string) string {
	trimmed := strings.TrimSpace(msg)
	if len(trimmed) > 500 {
		return trimmed[:500]
	}
	return trimmed
}
