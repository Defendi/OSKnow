package infrastructure

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/osknow/osknow/services/auth/internal/domain"
)

func TestPostgresCredentialsRepository_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração com PostgreSQL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("falha ao conectar no PostgreSQL: %v", err)
	}
	defer pool.Close()

	authRepo := NewPostgresAuthRepository(pool)
	credRepo := NewPostgresCredentialsRepository(pool)
	tokens := NewSecureTokenGenerator()

	adminEmail := "integ-cred-admin@osknow.dev"
	memberEmail := "integ-cred-member@osknow.dev"
	wsSlug := "integ-cred-ws"

	cleanup := func() {
		cctx, ccancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer ccancel()
		_, _ = pool.Exec(cctx, `DELETE FROM workspaces WHERE slug = $1`, wsSlug)
		_, _ = pool.Exec(cctx, `DELETE FROM users WHERE LOWER(email) IN (LOWER($1), LOWER($2))`, adminEmail, memberEmail)
	}
	cleanup()
	t.Cleanup(cleanup)

	admin, ws, err := authRepo.CreateUserWithPersonalWorkspace(ctx, domain.CreateUserWithWorkspaceParams{
		Email:         adminEmail,
		Name:          "Cred Admin",
		PasswordHash:  "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		EmailVerified: true,
		WorkspaceName: "WS Cred",
		WorkspaceSlug: wsSlug,
	})
	if err != nil {
		t.Fatalf("falha ao criar admin + workspace: %v", err)
	}

	// Cria membro comum e vincula ao workspace
	var memberID string
	err = pool.QueryRow(ctx, `
		INSERT INTO users (email, name, password_hash, email_verified, is_active)
		VALUES ($1, 'Cred Member', '$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA', true, true)
		RETURNING id::text
	`, memberEmail).Scan(&memberID)
	if err != nil {
		t.Fatalf("falha ao criar membro: %v", err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1::uuid, $2::uuid, 'Membro')`, ws.ID, memberID)
	if err != nil {
		t.Fatalf("falha ao vincular membro: %v", err)
	}

	// Cria 1 coleção e 2 cadernos (nb1 e nb2)
	var colID, nb1ID, nb2ID string
	err = pool.QueryRow(ctx, `
		INSERT INTO collections (workspace_id, name, created_by_user_id)
		VALUES ($1::uuid, 'Col Integ', $2::uuid) RETURNING id::text
	`, ws.ID, admin.ID).Scan(&colID)
	if err != nil {
		t.Fatalf("falha ao criar coleção: %v", err)
	}
	err = pool.QueryRow(ctx, `
		INSERT INTO notebooks (workspace_id, collection_id, name, created_by_user_id)
		VALUES ($1::uuid, $2::uuid, 'NB1', $3::uuid) RETURNING id::text
	`, ws.ID, colID, admin.ID).Scan(&nb1ID)
	if err != nil {
		t.Fatalf("falha ao criar nb1: %v", err)
	}
	err = pool.QueryRow(ctx, `
		INSERT INTO notebooks (workspace_id, collection_id, name, created_by_user_id)
		VALUES ($1::uuid, $2::uuid, 'NB2', $3::uuid) RETURNING id::text
	`, ws.ID, colID, admin.ID).Scan(&nb2ID)
	if err != nil {
		t.Fatalf("falha ao criar nb2: %v", err)
	}

	// Concede permissão ao membro apenas no NB1
	_, err = pool.Exec(ctx, `
		INSERT INTO permissions (workspace_id, user_id, resource_type, notebook_id, access_level, granted_by_user_id)
		VALUES ($1::uuid, $2::uuid, 'notebook', $3::uuid, 'Leitura', $4::uuid)
	`, ws.ID, memberID, nb1ID, admin.ID)
	if err != nil {
		t.Fatalf("falha ao conceder permissão em NB1: %v", err)
	}

	// 1. Testa API Key (criar, listar, validar, rotacionar, revogar)
	_, akHash1, _ := tokens.Generate()
	ak, err := credRepo.CreateAPIKey(ctx, domain.CreateAPIKeyParams{
		WorkspaceID:     ws.ID,
		CreatedByUserID: admin.ID,
		Name:            "API Integ",
		KeyPrefix:       "osk_live_integ01",
		SecretHash:      akHash1,
		Scopes:          []string{"knowledge:read"},
		ReadOnly:        true,
	})
	if err != nil {
		t.Fatalf("CreateAPIKey falhou: %v", err)
	}

	akVal, err := credRepo.ValidateAPIKey(ctx, akHash1, time.Now().UTC())
	if err != nil || akVal == nil || !akVal.Valid || akVal.WorkspaceID != ws.ID {
		t.Fatalf("ValidateAPIKey falhou: val=%+v err=%v", akVal, err)
	}

	_, akHash2, _ := tokens.Generate()
	akRot, err := credRepo.RotateAPIKey(ctx, ws.ID, ak.ID, "osk_live_integ02", akHash2, time.Now().UTC())
	if err != nil || akRot.ID == ak.ID {
		t.Fatalf("RotateAPIKey falhou: %+v err=%v", akRot, err)
	}
	if oldVal, _ := credRepo.ValidateAPIKey(ctx, akHash1, time.Now().UTC()); oldVal != nil {
		t.Fatal("API Key antiga deveria estar revogada após rotação")
	}

	if err := credRepo.RevokeAPIKey(ctx, ws.ID, akRot.ID, time.Now().UTC()); err != nil {
		t.Fatalf("RevokeAPIKey falhou: %v", err)
	}
	if !errors.Is(credRepo.RevokeAPIKey(ctx, ws.ID, akRot.ID, time.Now().UTC()), domain.ErrNotFound) {
		t.Fatal("segunda revogação deveria retornar ErrNotFound")
	}

	// 2. Testa Token MCP com interseção dinâmica de permissões
	_, mcpHash, _ := tokens.Generate()
	_, err = credRepo.CreateMCPToken(ctx, domain.CreateMCPTokenParams{
		WorkspaceID: ws.ID,
		UserID:      memberID,
		Name:        "MCP Integ",
		TokenPrefix: "osk_mcp_integ001",
		SecretHash:  mcpHash,
		Scopes: domain.MCPTokenScopes{
			NotebookIDs: []string{nb1ID, nb2ID}, // token declara NB1 e NB2, mas usuário só tem NB1
		},
		ReadOnly: true,
	})
	if err != nil {
		t.Fatalf("CreateMCPToken falhou: %v", err)
	}

	mcpVal1, err := credRepo.ValidateMCPToken(ctx, mcpHash, time.Now().UTC())
	if err != nil || mcpVal1 == nil {
		t.Fatalf("ValidateMCPToken falhou: %+v err=%v", mcpVal1, err)
	}
	if len(mcpVal1.EffectiveScopes.NotebookIDs) != 1 || mcpVal1.EffectiveScopes.NotebookIDs[0] != nb1ID {
		t.Fatalf("interseção dinâmica deveria retornar apenas [%s], obteve %v", nb1ID, mcpVal1.EffectiveScopes.NotebookIDs)
	}

	// Remove permissão do usuário em NB1 -> token perde acesso imediatamente
	_, err = pool.Exec(ctx, `DELETE FROM permissions WHERE workspace_id = $1::uuid AND user_id = $2::uuid AND notebook_id = $3::uuid`, ws.ID, memberID, nb1ID)
	if err != nil {
		t.Fatalf("falha ao remover permissão: %v", err)
	}
	mcpVal2, err := credRepo.ValidateMCPToken(ctx, mcpHash, time.Now().UTC())
	if err != nil || mcpVal2 == nil {
		t.Fatalf("ValidateMCPToken após remoção falhou: %v", err)
	}
	if len(mcpVal2.EffectiveScopes.NotebookIDs) != 0 {
		t.Fatalf("após perda de permissão, effective_scopes.notebook_ids deveria estar vazio, obteve %v", mcpVal2.EffectiveScopes.NotebookIDs)
	}
}
