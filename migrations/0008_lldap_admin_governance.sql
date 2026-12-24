-- OSKnow: Etapa 6 / v1.1 - SSO LLDAP, RBAC Global, Perfil de Usuário, Cotas Dinâmicas e Usabilidade
-- Todas as instruções são idempotentes para suportar execução repetida com segurança.

-- 1. Evolução da tabela users
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS auth_provider TEXT NOT NULL DEFAULT 'local'
        CHECK (auth_provider IN ('local', 'google', 'lldap')),
    ADD COLUMN IF NOT EXISTS external_id TEXT,
    ADD COLUMN IF NOT EXISTS platform_role TEXT NOT NULL DEFAULT 'user'
        CHECK (platform_role IN ('admin', 'user')),
    ADD COLUMN IF NOT EXISTS avatar_url TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS contact_email TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS job_title TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS bio TEXT NOT NULL DEFAULT ''
        CHECK (char_length(bio) <= 300),
    ADD COLUMN IF NOT EXISTS last_login_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_provider_external_id
    ON users (auth_provider, external_id)
    WHERE external_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_users_platform_role
    ON users (platform_role);

-- Backfill idempotente de contas Google existentes
UPDATE users u
SET auth_provider = 'google',
    external_id = oi.provider_user_id
FROM oauth_identities oi
WHERE oi.user_id = u.id
  AND oi.provider = 'google'
  AND u.auth_provider = 'local'
  AND u.external_id IS NULL;

-- 2. Evolução da tabela workspaces
ALTER TABLE workspaces
    ADD COLUMN IF NOT EXISTS max_documents INTEGER NOT NULL DEFAULT 100
        CHECK (max_documents > 0),
    ADD COLUMN IF NOT EXISTS status TEXT NOT NULL DEFAULT 'active'
        CHECK (status IN ('active', 'suspended')),
    ADD COLUMN IF NOT EXISTS description TEXT NOT NULL DEFAULT '';

ALTER TABLE workspaces
    ALTER COLUMN max_documents SET DEFAULT 100;

ALTER TABLE workspace_quotas
    ALTER COLUMN documents_limit SET DEFAULT 100;

-- Migração idempotente do padrão anterior (10000 ou 1000) para o novo padrão de 100 documentos
UPDATE workspaces
SET max_documents = 100
WHERE max_documents IN (1000, 10000);

UPDATE workspace_quotas
SET documents_limit = 100
WHERE documents_limit IN (1000, 10000);

-- Sincronização inicial workspaces.max_documents <-> workspace_quotas.documents_limit
UPDATE workspaces w
SET max_documents = wq.documents_limit
FROM workspace_quotas wq
WHERE wq.workspace_id = w.id
  AND w.max_documents <> wq.documents_limit;

INSERT INTO workspace_quotas (workspace_id, documents_limit)
SELECT id, max_documents FROM workspaces
ON CONFLICT (workspace_id) DO NOTHING;

-- 3. Índices de suporte para o Dashboard de Usabilidade dos Clientes
CREATE INDEX IF NOT EXISTS idx_documents_workspace_created_active
    ON documents (workspace_id, created_at)
    WHERE deleted_at IS NULL;

CREATE INDEX IF NOT EXISTS idx_audit_events_occurred_resource_action
    ON audit_events (occurred_at DESC, resource_type, action);

-- 4. View auxiliar de agregação diária por workspace
CREATE OR REPLACE VIEW v_workspace_usage_daily AS
SELECT
    w.id AS workspace_id,
    w.name AS workspace_name,
    d_day.day::date AS metric_date,
    COALESCE(doc_stats.created_count, 0) AS documents_created,
    COALESCE(doc_stats.ingested_count, 0) AS documents_ingested,
    COALESCE(aud_stats.searches_count, 0) AS searches_count,
    COALESCE(aud_stats.rest_calls_count, 0) AS rest_calls_count,
    COALESCE(aud_stats.mcp_calls_count, 0) AS mcp_calls_count,
    COALESCE(aud_stats.active_users_count, 0) AS active_users_count
FROM workspaces w
CROSS JOIN LATERAL (
    SELECT DISTINCT date_trunc('day', created_at)::date AS day
    FROM documents WHERE workspace_id = w.id AND deleted_at IS NULL
    UNION
    SELECT DISTINCT date_trunc('day', occurred_at)::date AS day
    FROM audit_events WHERE workspace_id = w.id
) d_day
LEFT JOIN LATERAL (
    SELECT
        COUNT(*) FILTER (WHERE origin = 'manual') AS created_count,
        COUNT(*) FILTER (WHERE origin <> 'manual') AS ingested_count
    FROM documents
    WHERE workspace_id = w.id
      AND deleted_at IS NULL
      AND date_trunc('day', created_at)::date = d_day.day
) doc_stats ON true
LEFT JOIN LATERAL (
    SELECT
        COUNT(*) FILTER (WHERE resource_type = 'search' OR action ILIKE '%search%') AS searches_count,
        COUNT(*) FILTER (WHERE resource_type = 'rest_api') AS rest_calls_count,
        COUNT(*) FILTER (WHERE resource_type = 'mcp' OR actor_type = 'agente') AS mcp_calls_count,
        COUNT(DISTINCT actor_id) FILTER (WHERE actor_type = 'humano') AS active_users_count
    FROM audit_events
    WHERE workspace_id = w.id
      AND date_trunc('day', occurred_at)::date = d_day.day
) aud_stats ON true;
