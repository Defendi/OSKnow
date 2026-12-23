-- OSKnow: Quotas configuráveis de armazenamento e documentos por Workspace (Etapa 5 - Maturity)
-- Todas as instruções são idempotentes para suportar execução repetida com segurança.

CREATE TABLE IF NOT EXISTS workspace_quotas (
    workspace_id UUID PRIMARY KEY REFERENCES workspaces(id) ON DELETE CASCADE,
    storage_limit_bytes BIGINT NOT NULL DEFAULT 536870912 CHECK (storage_limit_bytes > 0),
    documents_limit INTEGER NOT NULL DEFAULT 10000 CHECK (documents_limit > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO workspace_quotas (workspace_id)
SELECT id FROM workspaces
ON CONFLICT (workspace_id) DO NOTHING;
