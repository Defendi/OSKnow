package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	migrationAdvisoryLockID int64 = 7463829104
	defaultConnectTimeout         = 10 * time.Second
)

// MigrationFile representa um arquivo SQL de migração ordenado por versão.
type MigrationFile struct {
	Version string
	SQL     string
}

// Result resume as migrações aplicadas e ignoradas em uma execução.
type Result struct {
	Applied []string
	Skipped []string
}

// LoadMigrations lê e ordena lexicograficamente todos os arquivos .sql da raiz de fsys.
func LoadMigrations(fsys fs.FS) ([]MigrationFile, error) {
	if fsys == nil {
		return nil, errors.New("migrate: filesystem não pode ser nulo")
	}

	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate: falha ao ler diretório de migrações: %w", err)
	}

	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(strings.ToLower(name), ".sql") {
			names = append(names, name)
		}
	}

	sort.Strings(names)

	migrations := make([]MigrationFile, 0, len(names))
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("migrate: falha ao ler arquivo %q: %w", name, err)
		}
		content := strings.TrimSpace(string(raw))
		if content == "" {
			return nil, fmt.Errorf("migrate: arquivo de migração %q está vazio", name)
		}
		migrations = append(migrations, MigrationFile{
			Version: name,
			SQL:     content,
		})
	}

	return migrations, nil
}

// Run aplica de forma idempotente todas as migrações .sql encontradas em fsys sobre db.
// Utiliza pg_advisory_lock em conexão dedicada para serializar execuções concorrentes.
func Run(ctx context.Context, db *sql.DB, fsys fs.FS) (*Result, error) {
	if db == nil {
		return nil, errors.New("migrate: conexão *sql.DB não pode ser nula")
	}

	migrations, err := LoadMigrations(fsys)
	if err != nil {
		return nil, err
	}

	conn, err := db.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("migrate: falha ao obter conexão dedicada: %w", err)
	}
	defer conn.Close()

	if _, err := conn.ExecContext(ctx, "SELECT pg_advisory_lock($1)", migrationAdvisoryLockID); err != nil {
		return nil, fmt.Errorf("migrate: falha ao adquirir advisory lock: %w", err)
	}
	defer func() {
		unlockCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = conn.ExecContext(unlockCtx, "SELECT pg_advisory_unlock($1)", migrationAdvisoryLockID)
	}()

	const createSchemaMigrationsSQL = `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version TEXT PRIMARY KEY,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT now()
		);
	`
	if _, err := conn.ExecContext(ctx, createSchemaMigrationsSQL); err != nil {
		return nil, fmt.Errorf("migrate: falha ao garantir tabela schema_migrations: %w", err)
	}

	result := &Result{}
	for _, m := range migrations {
		var exists bool
		err := conn.QueryRowContext(
			ctx,
			"SELECT EXISTS (SELECT 1 FROM schema_migrations WHERE version = $1)",
			m.Version,
		).Scan(&exists)
		if err != nil {
			return nil, fmt.Errorf("migrate: falha ao consultar versão %q: %w", m.Version, err)
		}

		if exists {
			result.Skipped = append(result.Skipped, m.Version)
			continue
		}

		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return nil, fmt.Errorf("migrate: falha ao iniciar transação para %q: %w", m.Version, err)
		}

		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			_ = tx.Rollback()
			return nil, fmt.Errorf("migrate: falha ao executar migração %q: %w", m.Version, err)
		}

		if _, err := tx.ExecContext(
			ctx,
			"INSERT INTO schema_migrations (version) VALUES ($1) ON CONFLICT (version) DO NOTHING",
			m.Version,
		); err != nil {
			_ = tx.Rollback()
			return nil, fmt.Errorf("migrate: falha ao registrar versão %q: %w", m.Version, err)
		}

		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("migrate: falha ao confirmar migração %q: %w", m.Version, err)
		}

		result.Applied = append(result.Applied, m.Version)
	}

	return result, nil
}

// RunDir abre conexão PostgreSQL via databaseURL e aplica as migrações do diretório dir.
func RunDir(ctx context.Context, databaseURL, dir string) (*Result, error) {
	if strings.TrimSpace(databaseURL) == "" {
		return nil, errors.New("migrate: DATABASE_URL obrigatória")
	}
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("migrate: diretório de migrações obrigatório")
	}

	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("migrate: diretório %q inacessível: %w", dir, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("migrate: caminho %q não é um diretório", dir)
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		return nil, fmt.Errorf("migrate: falha ao abrir driver pgx: %w", err)
	}
	defer db.Close()

	pingCtx, cancel := context.WithTimeout(ctx, defaultConnectTimeout)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		return nil, fmt.Errorf("migrate: falha ao conectar no PostgreSQL: %w", err)
	}

	return Run(ctx, db, os.DirFS(dir))
}
