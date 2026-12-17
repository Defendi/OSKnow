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

func TestPostgresAuthRepository_Integration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL não definida; pulando teste de integração com PostgreSQL")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("falha ao conectar no PostgreSQL: %v", err)
	}
	defer pool.Close()

	repo := NewPostgresAuthRepository(pool)
	tokens := NewSecureTokenGenerator()

	email := "integ-auth-test@osknow.dev"
	slug := "integ-auth-test-ws"

	// Limpeza preventiva e ao final
	cleanup := func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_, _ = pool.Exec(cleanCtx, `DELETE FROM workspaces WHERE slug = $1`, slug)
		_, _ = pool.Exec(cleanCtx, `DELETE FROM users WHERE LOWER(email) = LOWER($1)`, email)
	}
	cleanup()
	t.Cleanup(cleanup)

	user, ws, err := repo.CreateUserWithPersonalWorkspace(ctx, domain.CreateUserWithWorkspaceParams{
		Email:         email,
		Name:          "Integ Test",
		PasswordHash:  "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		EmailVerified: false,
		WorkspaceName: "Workspace Integ",
		WorkspaceSlug: slug,
	})
	if err != nil {
		t.Fatalf("falha ao criar usuário + workspace: %v", err)
	}
	if user.ID == "" || ws.ID == "" || ws.Role != "Administrador" {
		t.Fatalf("dados retornados inválidos: user=%+v ws=%+v", user, ws)
	}

	// Duplicidade de e-mail case-insensitive
	_, _, err = repo.CreateUserWithPersonalWorkspace(ctx, domain.CreateUserWithWorkspaceParams{
		Email:         "INTEG-AUTH-TEST@osknow.dev",
		Name:          "Dup",
		PasswordHash:  "$argon2id$v=19$m=65536,t=3,p=2$c2FsdA$aGFzaA",
		WorkspaceName: "Dup",
		WorkspaceSlug: slug + "-2",
	})
	if !errors.Is(err, domain.ErrEmailAlreadyExists) {
		t.Fatalf("esperava ErrEmailAlreadyExists, obteve %v", err)
	}

	// Sessão com hash SHA-256
	_, tokenHash, err := tokens.Generate()
	if err != nil {
		t.Fatalf("falha ao gerar token: %v", err)
	}
	now := time.Now().UTC()
	_, err = repo.CreateSession(ctx, domain.CreateSessionParams{
		UserID:            user.ID,
		ActiveWorkspaceID: ws.ID,
		TokenHash:         tokenHash,
		UserAgent:         "go-test",
		IPAddress:         "127.0.0.1",
		ExpiresAt:         now.Add(1 * time.Hour),
	})
	if err != nil {
		t.Fatalf("falha ao criar sessão: %v", err)
	}

	info, err := repo.GetSessionByTokenHash(ctx, tokenHash, now)
	if err != nil || info == nil || info.Workspace == nil || info.Workspace.ID != ws.ID {
		t.Fatalf("sessão ativa esperada, obteve info=%+v err=%v", info, err)
	}

	if err := repo.RevokeSessionByTokenHash(ctx, tokenHash, now); err != nil {
		t.Fatalf("falha ao revogar sessão: %v", err)
	}

	infoAfter, err := repo.GetSessionByTokenHash(ctx, tokenHash, now)
	if err != nil || infoAfter != nil {
		t.Fatalf("sessão revogada não deveria ser retornada, obteve info=%+v err=%v", infoAfter, err)
	}
}
