package migrate

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestLoadMigrationsOrdersSQLFilesAndIgnoresOthers(t *testing.T) {
	fsys := fstest.MapFS{
		"0002_indexes.sql":  {Data: []byte("CREATE INDEX idx_x ON y(z);")},
		"0001_init.sql":     {Data: []byte("CREATE TABLE t (id INT);")},
		"README.md":         {Data: []byte("# ignore")},
		"subdir/nested.sql": {Data: []byte("SELECT 1;")},
	}

	got, err := LoadMigrations(fsys)
	if err != nil {
		t.Fatalf("LoadMigrations falhou inesperadamente: %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("esperava 2 migrações, obteve %d", len(got))
	}
	if got[0].Version != "0001_init.sql" {
		t.Errorf("primeira migração esperada 0001_init.sql, obteve %s", got[0].Version)
	}
	if got[1].Version != "0002_indexes.sql" {
		t.Errorf("segunda migração esperada 0002_indexes.sql, obteve %s", got[1].Version)
	}
}

func TestLoadMigrationsRejectsNilFSAndEmptySQL(t *testing.T) {
	if _, err := LoadMigrations(nil); err == nil {
		t.Fatal("esperava erro para fs.FS nulo")
	}

	emptyFS := fstest.MapFS{
		"0001_empty.sql": {Data: []byte("   \n\t  ")},
	}
	if _, err := LoadMigrations(emptyFS); err == nil {
		t.Fatal("esperava erro para arquivo SQL vazio")
	}
}

func TestRunValidatesInputs(t *testing.T) {
	ctx := context.Background()
	if _, err := Run(ctx, nil, fstest.MapFS{}); err == nil {
		t.Fatal("esperava erro quando *sql.DB é nulo")
	}

	if _, err := RunDir(ctx, "", "/tmp"); err == nil {
		t.Fatal("esperava erro quando DATABASE_URL está vazia")
	}
	if _, err := RunDir(ctx, "postgres://localhost/db", ""); err == nil {
		t.Fatal("esperava erro quando dir está vazio")
	}
	if _, err := RunDir(ctx, "postgres://localhost/db", filepath.Join(t.TempDir(), "nao-existe")); err == nil {
		t.Fatal("esperava erro quando diretório não existe")
	}
}

func TestIntegrationMigrationsAndConstraints(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("OSKNOW_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("OSKNOW_TEST_DATABASE_URL não definida; pulando teste de integração PostgreSQL")
	}

	migrationsDir := os.Getenv("OSKNOW_TEST_MIGRATIONS_DIR")
	if migrationsDir == "" {
		migrationsDir = filepath.Join("..", "..", "..", "migrations")
	}

	ctx := context.Background()

	// 1. Execução limpa
	res1, err := RunDir(ctx, dsn, migrationsDir)
	if err != nil {
		t.Fatalf("primeira execução de RunDir falhou: %v", err)
	}
	if len(res1.Applied) == 0 && len(res1.Skipped) == 0 {
		t.Fatal("nenhuma migração encontrada no diretório")
	}

	// 2. Idempotência (segunda execução não deve reaplicar)
	res2, err := RunDir(ctx, dsn, migrationsDir)
	if err != nil {
		t.Fatalf("segunda execução de RunDir falhou: %v", err)
	}
	if len(res2.Applied) != 0 {
		t.Fatalf("esperava 0 migrações aplicadas na segunda execução, obteve %v", res2.Applied)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("falha ao abrir conexão pgx: %v", err)
	}
	defer db.Close()

	// 3. Validar existência das 12 tabelas + document_tags + schema_migrations
	requiredTables := []string{
		"schema_migrations",
		"users",
		"oauth_identities",
		"sessions",
		"workspaces",
		"workspace_members",
		"invitations",
		"collections",
		"notebooks",
		"permissions",
		"documents",
		"document_versions",
		"tags",
		"document_tags",
		"document_chunks",
		"document_relations",
		"api_keys",
		"mcp_tokens",
		"audit_events",
	}
	for _, table := range requiredTables {
		var regclass sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.' || $1)", table).Scan(&regclass); err != nil {
			t.Fatalf("erro ao verificar tabela %s: %v", table, err)
		}
		if !regclass.Valid {
			t.Fatalf("tabela obrigatória %q não existe no schema public", table)
		}
	}

	// 4. Validar bloqueio cross-tenant (notebook apontando para collection de outro workspace)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatalf("falha ao iniciar transação de teste: %v", err)
	}
	defer tx.Rollback()

	var userID, wsA, wsB, colB string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO users (email, name) VALUES ('tenant-test@osknow.local', 'Tenant Test') RETURNING id`,
	).Scan(&userID); err != nil {
		t.Fatalf("falha ao inserir usuário de teste: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO workspaces (name, slug, owner_user_id) VALUES ('Workspace A', 'ws-a-test', $1) RETURNING id`,
		userID,
	).Scan(&wsA); err != nil {
		t.Fatalf("falha ao inserir workspace A: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO workspaces (name, slug, owner_user_id) VALUES ('Workspace B', 'ws-b-test', $1) RETURNING id`,
		userID,
	).Scan(&wsB); err != nil {
		t.Fatalf("falha ao inserir workspace B: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO collections (workspace_id, name, created_by_user_id) VALUES ($1, 'Col B', $2) RETURNING id`,
		wsB, userID,
	).Scan(&colB); err != nil {
		t.Fatalf("falha ao inserir collection no workspace B: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_cross_tenant`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	_, crossErr := tx.ExecContext(ctx,
		`INSERT INTO notebooks (workspace_id, collection_id, name, created_by_user_id) VALUES ($1, $2, 'Notebook Cruzado', $3)`,
		wsA, colB, userID,
	)
	if crossErr == nil {
		t.Fatal("esperava falha de FK composta ao vincular notebook do workspace A à collection do workspace B")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_cross_tenant`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	// 5. Validar unicidade (document_id, version_number) e imutabilidade de document_versions
	var colA, nbA, docA, verID string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO collections (workspace_id, name, created_by_user_id) VALUES ($1, 'Col A', $2) RETURNING id`,
		wsA, userID,
	).Scan(&colA); err != nil {
		t.Fatalf("falha ao inserir collection A: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO notebooks (workspace_id, collection_id, name, created_by_user_id) VALUES ($1, $2, 'NB A', $3) RETURNING id`,
		wsA, colA, userID,
	).Scan(&nbA); err != nil {
		t.Fatalf("falha ao inserir notebook A: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO documents (workspace_id, notebook_id, title, author_user_id) VALUES ($1, $2, 'Doc 1', $3) RETURNING id`,
		wsA, nbA, userID,
	).Scan(&docA); err != nil {
		t.Fatalf("falha ao inserir documento: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO document_versions (workspace_id, document_id, version_number, title, content, author_user_id)
		 VALUES ($1, $2, 1, 'Doc 1', 'Conteudo v1', $3) RETURNING id`,
		wsA, docA, userID,
	).Scan(&verID); err != nil {
		t.Fatalf("falha ao inserir v1 em document_versions: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_dup_ver`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, dupErr := tx.ExecContext(ctx,
		`INSERT INTO document_versions (workspace_id, document_id, version_number, title, content, author_user_id)
		 VALUES ($1, $2, 1, 'Doc 1 dup', 'Conteudo dup', $3)`,
		wsA, docA, userID,
	); dupErr == nil {
		t.Fatal("esperava erro de unicidade para (document_id, version_number)")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_dup_ver`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_immutable_update`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, updErr := tx.ExecContext(ctx,
		`UPDATE document_versions SET content = 'alterado' WHERE id = $1`, verID,
	); updErr == nil {
		t.Fatal("esperava erro ao tentar UPDATE em document_versions (imutabilidade)")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_immutable_update`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_immutable_delete`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, delErr := tx.ExecContext(ctx,
		`DELETE FROM document_versions WHERE id = $1`, verID,
	); delErr == nil {
		t.Fatal("esperava erro ao tentar DELETE em document_versions (imutabilidade)")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_immutable_delete`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	// 6. Validar document_chunks (pgvector) e document_relations (bloqueio auto-relacionamento e cross-tenant)
	vecLiteral := "[" + strings.Repeat("0.1,", 383) + "0.1]"
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO document_chunks (workspace_id, document_id, version_id, version_number, model_id, dimensions, chunk_index, content, embedding)
		 VALUES ($1, $2, $3, 1, 'local-minilm-384', 384, 0, 'Trecho de teste', $4::vector)`,
		wsA, docA, verID, vecLiteral,
	); err != nil {
		t.Fatalf("falha ao inserir chunk vetorial em document_chunks: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_self_relation`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, selfErr := tx.ExecContext(ctx,
		`INSERT INTO document_relations (workspace_id, source_document_id, target_document_id, relation_type, created_by_user_id)
		 VALUES ($1, $2, $2, 'related', $3)`,
		wsA, docA, userID,
	); selfErr == nil {
		t.Fatal("esperava erro ao criar auto-relacionamento em document_relations")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_self_relation`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	var nbB, docB string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO notebooks (workspace_id, collection_id, name, created_by_user_id) VALUES ($1, $2, 'NB B', $3) RETURNING id`,
		wsB, colB, userID,
	).Scan(&nbB); err != nil {
		t.Fatalf("falha ao inserir notebook B: %v", err)
	}
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO documents (workspace_id, notebook_id, title, author_user_id) VALUES ($1, $2, 'Doc B', $3) RETURNING id`,
		wsB, nbB, userID,
	).Scan(&docB); err != nil {
		t.Fatalf("falha ao inserir documento B: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_cross_relation`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, crossRelErr := tx.ExecContext(ctx,
		`INSERT INTO document_relations (workspace_id, source_document_id, target_document_id, relation_type, created_by_user_id)
		 VALUES ($1, $2, $3, 'related', $4)`,
		wsA, docA, docB, userID,
	); crossRelErr == nil {
		t.Fatal("esperava erro de FK composta ao relacionar documentos de workspaces distintos")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_cross_relation`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	// 7. Validar api_keys e mcp_tokens (unicidade de secret_hash, FK de membro e read_only padrão)
	apiHash := strings.Repeat("a", 64)
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO api_keys (workspace_id, created_by_user_id, name, key_prefix, secret_hash, scopes)
		 VALUES ($1, $2, 'Key Integracao', 'osk_api_1234', $3, '["knowledge:read"]'::jsonb)`,
		wsA, userID, apiHash,
	); err != nil {
		t.Fatalf("falha ao inserir api_key: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_dup_apikey`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, dupKeyErr := tx.ExecContext(ctx,
		`INSERT INTO api_keys (workspace_id, created_by_user_id, name, key_prefix, secret_hash)
		 VALUES ($1, $2, 'Key Duplicada', 'osk_api_9999', $3)`,
		wsA, userID, apiHash,
	); dupKeyErr == nil {
		t.Fatal("esperava erro de unicidade para secret_hash em api_keys")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_dup_apikey`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	mcpHash := strings.Repeat("b", 64)
	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_mcp_non_member`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, nonMemberErr := tx.ExecContext(ctx,
		`INSERT INTO mcp_tokens (workspace_id, user_id, name, token_prefix, secret_hash)
		 VALUES ($1, $2, 'Token Sem Vinculo', 'osk_mcp_1234', $3)`,
		wsA, userID, mcpHash,
	); nonMemberErr == nil {
		t.Fatal("esperava erro de FK composta ao criar mcp_token para usuário não membro do workspace")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_mcp_non_member`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	if _, err := tx.ExecContext(ctx,
		`INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'Membro')`,
		wsA, userID,
	); err != nil {
		t.Fatalf("falha ao inserir membro no workspace A: %v", err)
	}
	var readOnlyDefault bool
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO mcp_tokens (workspace_id, user_id, name, token_prefix, secret_hash, scopes)
		 VALUES ($1, $2, 'Token MCP Leitura', 'osk_mcp_1234', $3, '{"notebook_ids": []}'::jsonb)
		 RETURNING read_only`,
		wsA, userID, mcpHash,
	).Scan(&readOnlyDefault); err != nil {
		t.Fatalf("falha ao inserir mcp_token válido: %v", err)
	}
	if !readOnlyDefault {
		t.Fatal("esperava read_only = true como padrão em mcp_tokens")
	}

	// 8. Validar audit_events (actor_type, outcome e append-only contra UPDATE)
	var auditID string
	if err := tx.QueryRowContext(ctx,
		`INSERT INTO audit_events (workspace_id, actor_type, actor_id, credential_prefix, resource_type, resource_id, action, outcome, correlation_id)
		 VALUES ($1, 'agente', $2, 'osk_mcp_1234', 'document', $3, 'document.read', 'negado', 'corr-test-1')
		 RETURNING id`,
		wsA, userID, docA,
	).Scan(&auditID); err != nil {
		t.Fatalf("falha ao inserir audit_event válido: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_audit_invalid_actor`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, actorErr := tx.ExecContext(ctx,
		`INSERT INTO audit_events (workspace_id, actor_type, actor_id, resource_type, action, outcome, correlation_id)
		 VALUES ($1, 'robo', $2, 'document', 'document.read', 'sucesso', 'corr-test-2')`,
		wsA, userID,
	); actorErr == nil {
		t.Fatal("esperava erro de CHECK constraint para actor_type inválido em audit_events")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_audit_invalid_actor`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_audit_invalid_outcome`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, outcomeErr := tx.ExecContext(ctx,
		`INSERT INTO audit_events (workspace_id, actor_type, actor_id, resource_type, action, outcome, correlation_id)
		 VALUES ($1, 'humano', $2, 'document', 'document.read', 'desconhecido', 'corr-test-3')`,
		wsA, userID,
	); outcomeErr == nil {
		t.Fatal("esperava erro de CHECK constraint para outcome inválido em audit_events")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_audit_invalid_outcome`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}

	if _, err := tx.ExecContext(ctx, `SAVEPOINT sp_audit_immutable`); err != nil {
		t.Fatalf("falha ao criar savepoint: %v", err)
	}
	if _, updErr := tx.ExecContext(ctx,
		`UPDATE audit_events SET outcome = 'sucesso' WHERE id = $1`, auditID,
	); updErr == nil {
		t.Fatal("esperava erro ao tentar UPDATE em audit_events (append-only)")
	}
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT sp_audit_immutable`); err != nil {
		t.Fatalf("falha ao restaurar savepoint: %v", err)
	}
}
