package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// PostgresEcosystemRepository implementa persistência de webhooks, entregas e agendamentos de recaptura.
type PostgresEcosystemRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresEcosystemRepository cria uma nova instância do repositório de ecossistema.
func NewPostgresEcosystemRepository(pool *pgxpool.Pool) *PostgresEcosystemRepository {
	return &PostgresEcosystemRepository{pool: pool}
}

func (r *PostgresEcosystemRepository) ListWebhooks(ctx context.Context, workspaceID string) ([]domain.Webhook, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, name, target_url, secret_ciphertext_or_value,
		       secret_prefix, events, custom_headers, is_active, created_by::text, created_at
		FROM webhooks
		WHERE workspace_id = $1::uuid
		ORDER BY created_at DESC
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar webhooks: %w", err)
	}
	defer rows.Close()

	out := make([]domain.Webhook, 0)
	for rows.Next() {
		wh, scanErr := scanWebhook(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, wh)
	}
	return out, rows.Err()
}

func (r *PostgresEcosystemRepository) GetWebhook(ctx context.Context, workspaceID, webhookID string) (*domain.Webhook, error) {
	row := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, name, target_url, secret_ciphertext_or_value,
		       secret_prefix, events, custom_headers, is_active, created_by::text, created_at
		FROM webhooks
		WHERE workspace_id = $1::uuid AND id = $2::uuid
	`, workspaceID, webhookID)

	wh, err := scanWebhook(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao buscar webhook: %w", err)
	}
	return &wh, nil
}

func (r *PostgresEcosystemRepository) CreateWebhook(ctx context.Context, params domain.CreateWebhookParams) (*domain.Webhook, error) {
	headersJSON, err := json.Marshal(nonNilHeaders(params.CustomHeaders))
	if err != nil {
		return nil, fmt.Errorf("erro ao serializar cabeçalhos: %w", err)
	}

	row := r.pool.QueryRow(ctx, `
		INSERT INTO webhooks (
			workspace_id, name, target_url, secret_ciphertext_or_value,
			secret_prefix, events, custom_headers, is_active, created_by
		)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::jsonb, true, $8::uuid)
		RETURNING id::text, workspace_id::text, name, target_url, secret_ciphertext_or_value,
		          secret_prefix, events, custom_headers, is_active, created_by::text, created_at
	`, params.WorkspaceID, params.Name, params.TargetURL, params.SecretCipher, params.SecretPrefix, params.Events, string(headersJSON), params.CreatedBy)

	wh, err := scanWebhook(row)
	if err != nil {
		return nil, fmt.Errorf("erro ao criar webhook: %w", err)
	}
	return &wh, nil
}

func (r *PostgresEcosystemRepository) UpdateWebhook(ctx context.Context, params domain.UpdateWebhookParams) (*domain.Webhook, error) {
	sets := make([]string, 0, 7)
	args := make([]any, 0, 9)
	idx := 1

	if params.Name != nil {
		sets = append(sets, fmt.Sprintf("name = $%d", idx))
		args = append(args, *params.Name)
		idx++
	}
	if params.TargetURL != nil {
		sets = append(sets, fmt.Sprintf("target_url = $%d", idx))
		args = append(args, *params.TargetURL)
		idx++
	}
	if params.SecretCipher != nil && params.SecretPrefix != nil {
		sets = append(sets, fmt.Sprintf("secret_ciphertext_or_value = $%d", idx))
		args = append(args, *params.SecretCipher)
		idx++
		sets = append(sets, fmt.Sprintf("secret_prefix = $%d", idx))
		args = append(args, *params.SecretPrefix)
		idx++
	}
	if len(params.Events) > 0 {
		sets = append(sets, fmt.Sprintf("events = $%d", idx))
		args = append(args, params.Events)
		idx++
	}
	if params.HasHeaders {
		headersJSON, err := json.Marshal(nonNilHeaders(params.CustomHeaders))
		if err != nil {
			return nil, fmt.Errorf("erro ao serializar cabeçalhos: %w", err)
		}
		sets = append(sets, fmt.Sprintf("custom_headers = $%d::jsonb", idx))
		args = append(args, string(headersJSON))
		idx++
	}
	if params.IsActive != nil {
		sets = append(sets, fmt.Sprintf("is_active = $%d", idx))
		args = append(args, *params.IsActive)
		idx++
	}

	if len(sets) == 0 {
		return r.GetWebhook(ctx, params.WorkspaceID, params.WebhookID)
	}

	args = append(args, params.WorkspaceID, params.WebhookID)
	query := fmt.Sprintf(`
		UPDATE webhooks
		SET %s
		WHERE workspace_id = $%d::uuid AND id = $%d::uuid
		RETURNING id::text, workspace_id::text, name, target_url, secret_ciphertext_or_value,
		          secret_prefix, events, custom_headers, is_active, created_by::text, created_at
	`, strings.Join(sets, ", "), idx, idx+1)

	row := r.pool.QueryRow(ctx, query, args...)
	wh, err := scanWebhook(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotFound
		}
		return nil, fmt.Errorf("erro ao atualizar webhook: %w", err)
	}
	return &wh, nil
}

func (r *PostgresEcosystemRepository) DeleteWebhook(ctx context.Context, workspaceID, webhookID string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM webhooks
		WHERE workspace_id = $1::uuid AND id = $2::uuid
	`, workspaceID, webhookID)
	if err != nil {
		return fmt.Errorf("erro ao remover webhook: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *PostgresEcosystemRepository) CreateWebhookDelivery(ctx context.Context, params domain.CreateWebhookDeliveryParams) (*domain.WebhookDelivery, error) {
	var d domain.WebhookDelivery
	err := r.pool.QueryRow(ctx, `
		INSERT INTO webhook_deliveries (
			webhook_id, workspace_id, event_type, status_code, attempt, duration_ms, error_message, delivered_at
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8)
		RETURNING id::text, webhook_id::text, workspace_id::text, event_type, status_code, attempt, duration_ms, error_message, delivered_at
	`, params.WebhookID, params.WorkspaceID, params.EventType, params.StatusCode, params.Attempt, params.DurationMs, params.ErrorMessage, params.DeliveredAt).Scan(
		&d.ID, &d.WebhookID, &d.WorkspaceID, &d.EventType, &d.StatusCode, &d.Attempt, &d.DurationMs, &d.ErrorMessage, &d.DeliveredAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao registrar entrega de webhook: %w", err)
	}
	return &d, nil
}

func (r *PostgresEcosystemRepository) ListWebhookDeliveries(ctx context.Context, workspaceID, webhookID string, limit int) ([]domain.WebhookDelivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, webhook_id::text, workspace_id::text, event_type, status_code, attempt, duration_ms, error_message, delivered_at
		FROM webhook_deliveries
		WHERE workspace_id = $1::uuid AND webhook_id = $2::uuid
		ORDER BY delivered_at DESC
		LIMIT $3
	`, workspaceID, webhookID, limit)
	if err != nil {
		return nil, fmt.Errorf("erro ao listar entregas de webhook: %w", err)
	}
	defer rows.Close()

	out := make([]domain.WebhookDelivery, 0)
	for rows.Next() {
		var d domain.WebhookDelivery
		if err := rows.Scan(&d.ID, &d.WebhookID, &d.WorkspaceID, &d.EventType, &d.StatusCode, &d.Attempt, &d.DurationMs, &d.ErrorMessage, &d.DeliveredAt); err != nil {
			return nil, fmt.Errorf("erro ao ler entrega de webhook: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *PostgresEcosystemRepository) GetDocumentURLSchedule(ctx context.Context, workspaceID, documentID string) (*domain.DocumentURLSchedule, error) {
	var s domain.DocumentURLSchedule
	err := r.pool.QueryRow(ctx, `
		SELECT id::text, workspace_id::text, document_id::text, source_url, interval_unit,
		       last_content_hash, last_status, last_error, last_run_at, next_run_at,
		       is_active, created_by::text, created_at
		FROM document_url_schedules
		WHERE workspace_id = $1::uuid AND document_id = $2::uuid
	`, workspaceID, documentID).Scan(
		&s.ID, &s.WorkspaceID, &s.DocumentID, &s.SourceURL, &s.IntervalUnit,
		&s.LastContentHash, &s.LastStatus, &s.LastError, &s.LastRunAt, &s.NextRunAt,
		&s.IsActive, &s.CreatedBy, &s.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("erro ao buscar agendamento de recaptura: %w", err)
	}
	return &s, nil
}

func (r *PostgresEcosystemRepository) UpsertDocumentURLSchedule(ctx context.Context, params domain.UpsertDocumentURLScheduleParams) (*domain.DocumentURLSchedule, error) {
	var s domain.DocumentURLSchedule
	err := r.pool.QueryRow(ctx, `
		INSERT INTO document_url_schedules (
			workspace_id, document_id, source_url, interval_unit, next_run_at, is_active, created_by
		)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7::uuid)
		ON CONFLICT (document_id)
		DO UPDATE SET
			source_url = EXCLUDED.source_url,
			interval_unit = EXCLUDED.interval_unit,
			next_run_at = EXCLUDED.next_run_at,
			is_active = EXCLUDED.is_active
		RETURNING id::text, workspace_id::text, document_id::text, source_url, interval_unit,
		          last_content_hash, last_status, last_error, last_run_at, next_run_at,
		          is_active, created_by::text, created_at
	`, params.WorkspaceID, params.DocumentID, params.SourceURL, params.IntervalUnit, params.NextRunAt, params.IsActive, params.CreatedBy).Scan(
		&s.ID, &s.WorkspaceID, &s.DocumentID, &s.SourceURL, &s.IntervalUnit,
		&s.LastContentHash, &s.LastStatus, &s.LastError, &s.LastRunAt, &s.NextRunAt,
		&s.IsActive, &s.CreatedBy, &s.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao salvar agendamento de recaptura: %w", err)
	}
	return &s, nil
}

func (r *PostgresEcosystemRepository) DeleteDocumentURLSchedule(ctx context.Context, workspaceID, documentID string) error {
	tag, err := r.pool.Exec(ctx, `
		DELETE FROM document_url_schedules
		WHERE workspace_id = $1::uuid AND document_id = $2::uuid
	`, workspaceID, documentID)
	if err != nil {
		return fmt.Errorf("erro ao remover agendamento de recaptura: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

type webhookRowScanner interface {
	Scan(dest ...any) error
}

func scanWebhook(row webhookRowScanner) (domain.Webhook, error) {
	var wh domain.Webhook
	var rawHeaders []byte
	if err := row.Scan(
		&wh.ID, &wh.WorkspaceID, &wh.Name, &wh.TargetURL, &wh.SecretCipher,
		&wh.SecretPrefix, &wh.Events, &rawHeaders, &wh.IsActive, &wh.CreatedBy, &wh.CreatedAt,
	); err != nil {
		return domain.Webhook{}, err
	}
	wh.CustomHeaders = make(map[string]string)
	if len(rawHeaders) > 0 {
		_ = json.Unmarshal(rawHeaders, &wh.CustomHeaders)
	}
	if wh.Events == nil {
		wh.Events = []string{}
	}
	return wh, nil
}

func nonNilHeaders(in map[string]string) map[string]string {
	if in == nil {
		return map[string]string{}
	}
	return in
}
