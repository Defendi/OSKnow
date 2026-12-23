package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/auth/internal/domain"
)

// PostgresCredentialsRepository implementa CredentialsRepository usando PostgreSQL.
type PostgresCredentialsRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresCredentialsRepository cria uma instância do repositório de API Keys e Tokens MCP.
func NewPostgresCredentialsRepository(pool *pgxpool.Pool) *PostgresCredentialsRepository {
	return &PostgresCredentialsRepository{pool: pool}
}

// GetWorkspaceMemberRole retorna a role do usuário no workspace ou vazio se não for membro.
func (r *PostgresCredentialsRepository) GetWorkspaceMemberRole(ctx context.Context, workspaceID, userID string) (string, error) {
	var role string
	err := r.pool.QueryRow(ctx, `
		SELECT role
		FROM workspace_members
		WHERE workspace_id = $1::uuid AND user_id = $2::uuid
		LIMIT 1
	`, workspaceID, userID).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("falha ao consultar vínculo no workspace: %w", err)
	}
	return role, nil
}

// CreateAPIKey persiste uma nova API Key com hash SHA-256 e prefixo mascarado.
func (r *PostgresCredentialsRepository) CreateAPIKey(ctx context.Context, params domain.CreateAPIKeyParams) (*domain.APIKey, error) {
	scopesJSON, err := json.Marshal(nonNilStrings(params.Scopes))
	if err != nil {
		return nil, fmt.Errorf("falha ao serializar escopos da API Key: %w", err)
	}

	var k domain.APIKey
	var rawScopes []byte
	err = r.pool.QueryRow(ctx, `
		INSERT INTO api_keys (workspace_id, created_by_user_id, name, key_prefix, secret_hash, scopes, read_only, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7, $8)
		RETURNING id::text, workspace_id::text, created_by_user_id::text, name, key_prefix, scopes, read_only, expires_at, revoked_at, last_used_at, created_at
	`, params.WorkspaceID, params.CreatedByUserID, params.Name, params.KeyPrefix, params.SecretHash, string(scopesJSON), params.ReadOnly, params.ExpiresAt).Scan(
		&k.ID, &k.WorkspaceID, &k.CreatedByUserID, &k.Name, &k.KeyPrefix,
		&rawScopes, &k.ReadOnly, &k.ExpiresAt, &k.RevokedAt, &k.LastUsedAt, &k.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao criar API Key: %w", err)
	}
	if err := json.Unmarshal(rawScopes, &k.Scopes); err != nil {
		k.Scopes = []string{}
	}
	k.Scopes = nonNilStrings(k.Scopes)
	return &k, nil
}

// ListAPIKeys lista os metadados das API Keys do workspace sem expor hashes ou segredos.
func (r *PostgresCredentialsRepository) ListAPIKeys(ctx context.Context, workspaceID string) ([]domain.APIKey, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, created_by_user_id::text, name, key_prefix, scopes, read_only, expires_at, revoked_at, last_used_at, created_at
		FROM api_keys
		WHERE workspace_id = $1::uuid
		ORDER BY created_at DESC
	`, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("falha ao listar API Keys: %w", err)
	}
	defer rows.Close()

	keys := make([]domain.APIKey, 0)
	for rows.Next() {
		var k domain.APIKey
		var rawScopes []byte
		if err := rows.Scan(
			&k.ID, &k.WorkspaceID, &k.CreatedByUserID, &k.Name, &k.KeyPrefix,
			&rawScopes, &k.ReadOnly, &k.ExpiresAt, &k.RevokedAt, &k.LastUsedAt, &k.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("falha ao ler API Key: %w", err)
		}
		if err := json.Unmarshal(rawScopes, &k.Scopes); err != nil {
			k.Scopes = []string{}
		}
		k.Scopes = nonNilStrings(k.Scopes)
		keys = append(keys, k)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar API Keys: %w", err)
	}
	return keys, nil
}

// RotateAPIKey revoga a chave atual e emite uma nova em transação atômica.
func (r *PostgresCredentialsRepository) RotateAPIKey(
	ctx context.Context,
	workspaceID, keyID, newPrefix, newHash string,
	rotatedAt time.Time,
) (*domain.APIKey, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("falha ao iniciar rotação de API Key: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		createdBy string
		name      string
		rawScopes []byte
		readOnly  bool
		expiresAt *time.Time
	)
	err = tx.QueryRow(ctx, `
		UPDATE api_keys
		SET revoked_at = $3
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND revoked_at IS NULL
		RETURNING created_by_user_id::text, name, scopes, read_only, expires_at
	`, keyID, workspaceID, rotatedAt).Scan(&createdBy, &name, &rawScopes, &readOnly, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("falha ao revogar API Key anterior na rotação: %w", err)
	}

	var next domain.APIKey
	var nextScopes []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO api_keys (workspace_id, created_by_user_id, name, key_prefix, secret_hash, scopes, read_only, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7, $8)
		RETURNING id::text, workspace_id::text, created_by_user_id::text, name, key_prefix, scopes, read_only, expires_at, revoked_at, last_used_at, created_at
	`, workspaceID, createdBy, name, newPrefix, newHash, string(rawScopes), readOnly, expiresAt).Scan(
		&next.ID, &next.WorkspaceID, &next.CreatedByUserID, &next.Name, &next.KeyPrefix,
		&nextScopes, &next.ReadOnly, &next.ExpiresAt, &next.RevokedAt, &next.LastUsedAt, &next.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao inserir nova API Key na rotação: %w", err)
	}
	if err := json.Unmarshal(nextScopes, &next.Scopes); err != nil {
		next.Scopes = []string{}
	}
	next.Scopes = nonNilStrings(next.Scopes)

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("falha ao confirmar rotação de API Key: %w", err)
	}
	return &next, nil
}

// RevokeAPIKey define revoked_at na API Key ativa do workspace.
func (r *PostgresCredentialsRepository) RevokeAPIKey(ctx context.Context, workspaceID, keyID string, revokedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE api_keys
		SET revoked_at = $3
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND revoked_at IS NULL
	`, keyID, workspaceID, revokedAt)
	if err != nil {
		return fmt.Errorf("falha ao revogar API Key: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ValidateAPIKey valida uma API Key pelo hash SHA-256 e atualiza last_used_at.
func (r *PostgresCredentialsRepository) ValidateAPIKey(ctx context.Context, secretHash string, now time.Time) (*domain.APIKeyValidation, error) {
	var (
		keyID           string
		workspaceID     string
		createdByUserID string
		rawScopes       []byte
		readOnly        bool
	)
	err := r.pool.QueryRow(ctx, `
		UPDATE api_keys
		SET last_used_at = $2
		WHERE secret_hash = $1
		  AND revoked_at IS NULL
		  AND (expires_at IS NULL OR expires_at > $2)
		RETURNING id::text, workspace_id::text, created_by_user_id::text, scopes, read_only
	`, secretHash, now).Scan(&keyID, &workspaceID, &createdByUserID, &rawScopes, &readOnly)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("falha ao validar API Key: %w", err)
	}

	var scopes []string
	if err := json.Unmarshal(rawScopes, &scopes); err != nil {
		scopes = []string{}
	}
	return &domain.APIKeyValidation{
		Valid:           true,
		KeyID:           keyID,
		WorkspaceID:     workspaceID,
		CreatedByUserID: createdByUserID,
		Scopes:          nonNilStrings(scopes),
		ReadOnly:        readOnly,
	}, nil
}

// CreateMCPToken persiste um novo Token MCP vinculado ao par (workspace_id, user_id).
func (r *PostgresCredentialsRepository) CreateMCPToken(ctx context.Context, params domain.CreateMCPTokenParams) (*domain.MCPToken, error) {
	normScopes := domain.MCPTokenScopes{
		CollectionIDs: nonNilStrings(params.Scopes.CollectionIDs),
		NotebookIDs:   nonNilStrings(params.Scopes.NotebookIDs),
	}
	scopesJSON, err := json.Marshal(normScopes)
	if err != nil {
		return nil, fmt.Errorf("falha ao serializar escopos do Token MCP: %w", err)
	}

	var tok domain.MCPToken
	var rawScopes []byte
	err = r.pool.QueryRow(ctx, `
		INSERT INTO mcp_tokens (workspace_id, user_id, name, token_prefix, secret_hash, scopes, read_only, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7, $8)
		RETURNING id::text, workspace_id::text, user_id::text, name, token_prefix, scopes, read_only, expires_at, revoked_at, last_used_at, created_at
	`, params.WorkspaceID, params.UserID, params.Name, params.TokenPrefix, params.SecretHash, string(scopesJSON), params.ReadOnly, params.ExpiresAt).Scan(
		&tok.ID, &tok.WorkspaceID, &tok.UserID, &tok.Name, &tok.TokenPrefix,
		&rawScopes, &tok.ReadOnly, &tok.ExpiresAt, &tok.RevokedAt, &tok.LastUsedAt, &tok.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao criar Token MCP: %w", err)
	}
	tok.Scopes = decodeMCPScopes(rawScopes)
	return &tok, nil
}

// ListMCPTokens lista os Tokens MCP do usuário no workspace sem expor hashes ou segredos.
func (r *PostgresCredentialsRepository) ListMCPTokens(ctx context.Context, workspaceID, userID string) ([]domain.MCPToken, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id::text, workspace_id::text, user_id::text, name, token_prefix, scopes, read_only, expires_at, revoked_at, last_used_at, created_at
		FROM mcp_tokens
		WHERE workspace_id = $1::uuid AND user_id = $2::uuid
		ORDER BY created_at DESC
	`, workspaceID, userID)
	if err != nil {
		return nil, fmt.Errorf("falha ao listar Tokens MCP: %w", err)
	}
	defer rows.Close()

	tokens := make([]domain.MCPToken, 0)
	for rows.Next() {
		var tok domain.MCPToken
		var rawScopes []byte
		if err := rows.Scan(
			&tok.ID, &tok.WorkspaceID, &tok.UserID, &tok.Name, &tok.TokenPrefix,
			&rawScopes, &tok.ReadOnly, &tok.ExpiresAt, &tok.RevokedAt, &tok.LastUsedAt, &tok.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("falha ao ler Token MCP: %w", err)
		}
		tok.Scopes = decodeMCPScopes(rawScopes)
		tokens = append(tokens, tok)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("erro ao iterar Tokens MCP: %w", err)
	}
	return tokens, nil
}

// RotateMCPToken revoga o Token MCP anterior e emite um novo com mesmos escopos e perfil em transação atômica.
func (r *PostgresCredentialsRepository) RotateMCPToken(
	ctx context.Context,
	workspaceID, userID, tokenID, newPrefix, newHash string,
	rotatedAt time.Time,
) (*domain.MCPToken, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, fmt.Errorf("falha ao iniciar rotação de Token MCP: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		name      string
		rawScopes []byte
		readOnly  bool
		expiresAt *time.Time
	)
	err = tx.QueryRow(ctx, `
		UPDATE mcp_tokens
		SET revoked_at = $4
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND user_id = $3::uuid AND revoked_at IS NULL
		RETURNING name, scopes, read_only, expires_at
	`, tokenID, workspaceID, userID, rotatedAt).Scan(&name, &rawScopes, &readOnly, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("falha ao revogar Token MCP anterior na rotação: %w", err)
	}

	var next domain.MCPToken
	var nextScopes []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO mcp_tokens (workspace_id, user_id, name, token_prefix, secret_hash, scopes, read_only, expires_at)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6::jsonb, $7, $8)
		RETURNING id::text, workspace_id::text, user_id::text, name, token_prefix, scopes, read_only, expires_at, revoked_at, last_used_at, created_at
	`, workspaceID, userID, name, newPrefix, newHash, string(rawScopes), readOnly, expiresAt).Scan(
		&next.ID, &next.WorkspaceID, &next.UserID, &next.Name, &next.TokenPrefix,
		&nextScopes, &next.ReadOnly, &next.ExpiresAt, &next.RevokedAt, &next.LastUsedAt, &next.CreatedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("falha ao inserir novo Token MCP na rotação: %w", err)
	}
	next.Scopes = decodeMCPScopes(nextScopes)

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("falha ao confirmar rotação de Token MCP: %w", err)
	}
	return &next, nil
}

// RevokeMCPToken define revoked_at no Token MCP ativo do usuário no workspace.
func (r *PostgresCredentialsRepository) RevokeMCPToken(ctx context.Context, workspaceID, userID, tokenID string, revokedAt time.Time) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE mcp_tokens
		SET revoked_at = $4
		WHERE id = $1::uuid AND workspace_id = $2::uuid AND user_id = $3::uuid AND revoked_at IS NULL
	`, tokenID, workspaceID, userID, revokedAt)
	if err != nil {
		return fmt.Errorf("falha ao revogar Token MCP: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ValidateMCPToken valida o Token MCP e calcula dinamicamente a interseção entre os escopos do token e as permissões atuais do usuário.
func (r *PostgresCredentialsRepository) ValidateMCPToken(ctx context.Context, secretHash string, now time.Time) (*domain.MCPTokenValidation, error) {
	var (
		tokenID     string
		workspaceID string
		userID      string
		role        string
		readOnly    bool
		rawScopes   []byte
	)

	err := r.pool.QueryRow(ctx, `
		SELECT t.id::text, t.workspace_id::text, t.user_id::text, wm.role, t.read_only, t.scopes
		FROM mcp_tokens t
		JOIN users u ON u.id = t.user_id
		JOIN workspace_members wm ON wm.workspace_id = t.workspace_id AND wm.user_id = t.user_id
		WHERE t.secret_hash = $1
		  AND t.revoked_at IS NULL
		  AND (t.expires_at IS NULL OR t.expires_at > $2)
		  AND u.is_active = true
		LIMIT 1
	`, secretHash, now).Scan(&tokenID, &workspaceID, &userID, &role, &readOnly, &rawScopes)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("falha ao validar Token MCP: %w", err)
	}

	_, err = r.pool.Exec(ctx, `UPDATE mcp_tokens SET last_used_at = $2 WHERE id = $1::uuid`, tokenID, now)
	if err != nil {
		return nil, fmt.Errorf("falha ao atualizar last_used_at do Token MCP: %w", err)
	}

	declared := decodeMCPScopes(rawScopes)
	allowedCols, allowedNotebooks, err := r.listUserPermittedResources(ctx, workspaceID, userID, role)
	if err != nil {
		return nil, err
	}

	effective := computeEffectiveMCPScopes(declared, allowedCols, allowedNotebooks)

	return &domain.MCPTokenValidation{
		Valid:           true,
		TokenID:         tokenID,
		WorkspaceID:     workspaceID,
		UserID:          userID,
		Role:            role,
		ReadOnly:        readOnly,
		DeclaredScopes:  declared,
		EffectiveScopes: effective,
	}, nil
}

type notebookMeta struct {
	ID           string
	CollectionID string
}

func (r *PostgresCredentialsRepository) listUserPermittedResources(
	ctx context.Context,
	workspaceID, userID, role string,
) (map[string]struct{}, map[string]notebookMeta, error) {
	allowedCols := make(map[string]struct{})
	allowedNotebooks := make(map[string]notebookMeta)

	if role == "Administrador" {
		colRows, err := r.pool.Query(ctx, `SELECT id::text FROM collections WHERE workspace_id = $1::uuid`, workspaceID)
		if err != nil {
			return nil, nil, fmt.Errorf("falha ao listar coleções do workspace: %w", err)
		}
		defer colRows.Close()
		for colRows.Next() {
			var id string
			if err := colRows.Scan(&id); err != nil {
				return nil, nil, err
			}
			allowedCols[id] = struct{}{}
		}
		if err := colRows.Err(); err != nil {
			return nil, nil, err
		}

		nbRows, err := r.pool.Query(ctx, `SELECT id::text, collection_id::text FROM notebooks WHERE workspace_id = $1::uuid`, workspaceID)
		if err != nil {
			return nil, nil, fmt.Errorf("falha ao listar cadernos do workspace: %w", err)
		}
		defer nbRows.Close()
		for nbRows.Next() {
			var id, colID string
			if err := nbRows.Scan(&id, &colID); err != nil {
				return nil, nil, err
			}
			allowedNotebooks[id] = notebookMeta{ID: id, CollectionID: colID}
		}
		if err := nbRows.Err(); err != nil {
			return nil, nil, err
		}
		return allowedCols, allowedNotebooks, nil
	}

	colRows, err := r.pool.Query(ctx, `
		SELECT collection_id::text
		FROM permissions
		WHERE workspace_id = $1::uuid AND user_id = $2::uuid AND resource_type = 'collection' AND collection_id IS NOT NULL
	`, workspaceID, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("falha ao consultar permissões de coleções: %w", err)
	}
	defer colRows.Close()
	for colRows.Next() {
		var id string
		if err := colRows.Scan(&id); err != nil {
			return nil, nil, err
		}
		allowedCols[id] = struct{}{}
	}
	if err := colRows.Err(); err != nil {
		return nil, nil, err
	}

	nbRows, err := r.pool.Query(ctx, `
		SELECT n.id::text, n.collection_id::text
		FROM notebooks n
		WHERE n.workspace_id = $1::uuid
		  AND (
		    EXISTS (
		      SELECT 1 FROM permissions p
		      WHERE p.workspace_id = $1::uuid AND p.user_id = $2::uuid
		        AND p.resource_type = 'notebook' AND p.notebook_id = n.id
		    )
		    OR EXISTS (
		      SELECT 1 FROM permissions p
		      WHERE p.workspace_id = $1::uuid AND p.user_id = $2::uuid
		        AND p.resource_type = 'collection' AND p.collection_id = n.collection_id
		    )
		  )
	`, workspaceID, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("falha ao consultar permissões de cadernos: %w", err)
	}
	defer nbRows.Close()
	for nbRows.Next() {
		var id, colID string
		if err := nbRows.Scan(&id, &colID); err != nil {
			return nil, nil, err
		}
		allowedNotebooks[id] = notebookMeta{ID: id, CollectionID: colID}
	}
	if err := nbRows.Err(); err != nil {
		return nil, nil, err
	}

	return allowedCols, allowedNotebooks, nil
}

func computeEffectiveMCPScopes(
	declared domain.MCPTokenScopes,
	allowedCols map[string]struct{},
	allowedNotebooks map[string]notebookMeta,
) domain.MCPTokenScopes {
	effective := domain.MCPTokenScopes{
		CollectionIDs: []string{},
		NotebookIDs:   []string{},
	}

	if len(declared.CollectionIDs) == 0 && len(declared.NotebookIDs) == 0 {
		for colID := range allowedCols {
			effective.CollectionIDs = append(effective.CollectionIDs, colID)
		}
		for nbID := range allowedNotebooks {
			effective.NotebookIDs = append(effective.NotebookIDs, nbID)
		}
		return effective
	}

	effColSet := make(map[string]struct{})
	for _, colID := range declared.CollectionIDs {
		if _, ok := allowedCols[colID]; ok {
			if _, seen := effColSet[colID]; !seen {
				effColSet[colID] = struct{}{}
				effective.CollectionIDs = append(effective.CollectionIDs, colID)
			}
		}
	}

	if len(declared.NotebookIDs) > 0 {
		seenNb := make(map[string]struct{})
		for _, nbID := range declared.NotebookIDs {
			if _, ok := allowedNotebooks[nbID]; ok {
				if _, seen := seenNb[nbID]; !seen {
					seenNb[nbID] = struct{}{}
					effective.NotebookIDs = append(effective.NotebookIDs, nbID)
				}
			}
		}
	} else {
		for nbID, meta := range allowedNotebooks {
			if _, ok := effColSet[meta.CollectionID]; ok {
				effective.NotebookIDs = append(effective.NotebookIDs, nbID)
			}
		}
	}

	return effective
}

func decodeMCPScopes(raw []byte) domain.MCPTokenScopes {
	var s domain.MCPTokenScopes
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &s)
	}
	s.CollectionIDs = nonNilStrings(s.CollectionIDs)
	s.NotebookIDs = nonNilStrings(s.NotebookIDs)
	return s
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}
