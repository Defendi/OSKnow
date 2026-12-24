package infrastructure

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// PostgresAdminChecker verifica no PostgreSQL se um usuário possui papel global de administrador ativo.
type PostgresAdminChecker struct {
	pool *pgxpool.Pool
}

// NewPostgresAdminChecker cria uma instância de PostgresAdminChecker.
func NewPostgresAdminChecker(pool *pgxpool.Pool) *PostgresAdminChecker {
	return &PostgresAdminChecker{pool: pool}
}

// IsPlatformAdmin retorna true somente se o usuário existir, estiver ativo e possuir platform_role = 'admin'.
func (c *PostgresAdminChecker) IsPlatformAdmin(ctx context.Context, userID string) (bool, error) {
	trimmed := strings.TrimSpace(userID)
	if !isValidUUID(trimmed) {
		return false, nil
	}

	var isAdmin bool
	err := c.pool.QueryRow(ctx,
		`SELECT EXISTS (
			SELECT 1
			FROM users
			WHERE id = $1
			  AND platform_role = 'admin'
			  AND is_active = true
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
