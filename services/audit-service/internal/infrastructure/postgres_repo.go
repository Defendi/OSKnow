package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/audit-service/internal/domain"
	"github.com/osknow/osknow/services/shared/audit"
)

// PostgresAuditRepository implementa AuditRepository sobre PostgreSQL.
type PostgresAuditRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresAuditRepository cria uma instância de PostgresAuditRepository.
func NewPostgresAuditRepository(pool *pgxpool.Pool) *PostgresAuditRepository {
	return &PostgresAuditRepository{pool: pool}
}

// Insert grava um evento imutável na tabela audit_events.
func (r *PostgresAuditRepository) Insert(ctx context.Context, ev audit.AuditEvent, retainUntil *time.Time) error {
	meta := ev.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return fmt.Errorf("audit repo: falha ao serializar metadata: %w", err)
	}

	var credPrefix *string
	if strings.TrimSpace(ev.CredentialPrefix) != "" {
		v := ev.CredentialPrefix
		credPrefix = &v
	}
	var resID *string
	if strings.TrimSpace(ev.ResourceID) != "" {
		v := ev.ResourceID
		resID = &v
	}

	const q = `
		INSERT INTO audit_events (
			workspace_id, actor_type, actor_id, credential_prefix,
			resource_type, resource_id, action, outcome,
			correlation_id, metadata, retain_until, occurred_at
		) VALUES (
			$1, $2, $3, $4,
			$5, $6, $7, $8,
			$9, $10::jsonb, $11, $12
		)
	`
	_, err = r.pool.Exec(ctx, q,
		ev.WorkspaceID, ev.ActorType, ev.ActorID, credPrefix,
		ev.ResourceType, resID, ev.Action, ev.Outcome,
		ev.CorrelationID, string(metaBytes), retainUntil, ev.OccurredAt.UTC(),
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && (pgErr.Code == "23503" || pgErr.Code == "22P02" || pgErr.Code == "23514") {
			return fmt.Errorf("%w: %s", domain.ErrInvalidInput, pgErr.Message)
		}
		return fmt.Errorf("audit repo: falha ao inserir evento: %w", err)
	}
	return nil
}

// IsWorkspaceAdmin verifica se o usuário possui papel Administrador no workspace.
func (r *PostgresAuditRepository) IsWorkspaceAdmin(ctx context.Context, workspaceID, userID string) (bool, error) {
	const q = `
		SELECT EXISTS (
			SELECT 1
			FROM workspace_members
			WHERE workspace_id = $1 AND user_id = $2 AND role = 'Administrador'
		)
	`
	var isAdmin bool
	if err := r.pool.QueryRow(ctx, q, workspaceID, userID).Scan(&isAdmin); err != nil {
		return false, fmt.Errorf("audit repo: falha ao verificar papel de administrador: %w", err)
	}
	return isAdmin, nil
}

// List consulta eventos dentro da janela de retenção aplicando filtros multi-tenant.
func (r *PostgresAuditRepository) List(ctx context.Context, filter domain.AuditFilter) (*domain.AuditPage, error) {
	clauses := []string{
		"workspace_id = $1",
		"(retain_until IS NULL OR retain_until > now())",
	}
	args := []any{filter.WorkspaceID}
	argIdx := 2

	if filter.ActorType != "" {
		clauses = append(clauses, fmt.Sprintf("actor_type = $%d", argIdx))
		args = append(args, filter.ActorType)
		argIdx++
	}
	if filter.Outcome != "" {
		clauses = append(clauses, fmt.Sprintf("outcome = $%d", argIdx))
		args = append(args, filter.Outcome)
		argIdx++
	}
	if filter.Action != "" {
		clauses = append(clauses, fmt.Sprintf("action = $%d", argIdx))
		args = append(args, filter.Action)
		argIdx++
	}
	if filter.ResourceType != "" {
		clauses = append(clauses, fmt.Sprintf("resource_type = $%d", argIdx))
		args = append(args, filter.ResourceType)
		argIdx++
	}
	if filter.CorrelationID != "" {
		clauses = append(clauses, fmt.Sprintf("correlation_id = $%d", argIdx))
		args = append(args, filter.CorrelationID)
		argIdx++
	}
	if filter.From != nil {
		clauses = append(clauses, fmt.Sprintf("occurred_at >= $%d", argIdx))
		args = append(args, filter.From.UTC())
		argIdx++
	}
	if filter.To != nil {
		clauses = append(clauses, fmt.Sprintf("occurred_at <= $%d", argIdx))
		args = append(args, filter.To.UTC())
		argIdx++
	}

	whereSQL := strings.Join(clauses, " AND ")

	var total int64
	countSQL := fmt.Sprintf("SELECT COUNT(*) FROM audit_events WHERE %s", whereSQL)
	if err := r.pool.QueryRow(ctx, countSQL, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("audit repo: falha ao contar eventos: %w", err)
	}

	listArgs := append(append([]any{}, args...), filter.Limit, filter.Offset)
	listSQL := fmt.Sprintf(`
		SELECT id, workspace_id, actor_type, actor_id, coalesce(credential_prefix, ''),
		       resource_type, coalesce(resource_id, ''), action, outcome,
		       correlation_id, metadata, retain_until, occurred_at
		FROM audit_events
		WHERE %s
		ORDER BY occurred_at DESC
		LIMIT $%d OFFSET $%d
	`, whereSQL, argIdx, argIdx+1)

	rows, err := r.pool.Query(ctx, listSQL, listArgs...)
	if err != nil {
		return nil, fmt.Errorf("audit repo: falha ao listar eventos: %w", err)
	}
	defer rows.Close()

	items := make([]domain.StoredAuditEvent, 0)
	for rows.Next() {
		var item domain.StoredAuditEvent
		var metaRaw []byte
		if err := rows.Scan(
			&item.ID, &item.WorkspaceID, &item.ActorType, &item.ActorID, &item.CredentialPrefix,
			&item.ResourceType, &item.ResourceID, &item.Action, &item.Outcome,
			&item.CorrelationID, &metaRaw, &item.RetainUntil, &item.OccurredAt,
		); err != nil {
			return nil, fmt.Errorf("audit repo: falha ao ler linha de auditoria: %w", err)
		}
		if len(metaRaw) > 0 {
			_ = json.Unmarshal(metaRaw, &item.Metadata)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("audit repo: erro ao iterar eventos: %w", err)
	}

	return &domain.AuditPage{
		Items:  items,
		Total:  total,
		Limit:  filter.Limit,
		Offset: filter.Offset,
	}, nil
}
