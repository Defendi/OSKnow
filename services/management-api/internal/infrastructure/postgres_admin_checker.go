package infrastructure

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresAdminChecker verifica no PostgreSQL se um usuário é Administrador em pelo menos um workspace.
type PostgresAdminChecker struct {
	pool *pgxpool.Pool
}

// NewPostgresAdminChecker cria uma instância de PostgresAdminChecker.
func NewPostgresAdminChecker(pool *pgxpool.Pool) *PostgresAdminChecker {
	return &PostgresAdminChecker{pool: pool}
}

// IsWorkspaceAdmin retorna true se userID possuir papel 'Administrador' em algum workspace.
func (c *PostgresAdminChecker) IsWorkspaceAdmin(ctx context.Context, userID string) (bool, error) {
	trimmed := strings.TrimSpace(userID)
	if !isValidUUID(trimmed) {
		return false, nil
	}

	var isAdmin bool
	err := c.pool.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM workspace_members
			WHERE user_id = $1 AND role = 'Administrador'
		)`,
		trimmed,
	).Scan(&isAdmin)
	if err != nil {
		return false, err
	}
	return isAdmin, nil
}

func isValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if ch != '-' {
				return false
			}
			continue
		}
		isHex := (ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')
		if !isHex {
			return false
		}
	}
	return true
}
