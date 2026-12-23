-- OSKnow: Credenciais programáticas segregadas por canal (API Keys REST e Tokens MCP granulares) - Etapa 4
-- Todas as instruções são idempotentes para suportar execução repetida com segurança.

-- 1. api_keys (canal REST API vinculado ao Workspace)
CREATE TABLE IF NOT EXISTS api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    created_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    name TEXT NOT NULL CHECK (char_length(trim(name)) > 0),
    key_prefix TEXT NOT NULL CHECK (char_length(trim(key_prefix)) >= 8),
    secret_hash TEXT NOT NULL CHECK (char_length(secret_hash) = 64),
    scopes JSONB NOT NULL DEFAULT '[]'::jsonb CHECK (jsonb_typeof(scopes) = 'array'),
    read_only BOOLEAN NOT NULL DEFAULT false,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_api_keys_secret_hash UNIQUE (secret_hash)
);

CREATE INDEX IF NOT EXISTS idx_api_keys_workspace_id
    ON api_keys (workspace_id);
CREATE INDEX IF NOT EXISTS idx_api_keys_workspace_active
    ON api_keys (workspace_id)
    WHERE revoked_at IS NULL;

-- 2. mcp_tokens (canal MCP vinculado ao par Usuário + Workspace, somente leitura por padrão)
CREATE TABLE IF NOT EXISTS mcp_tokens (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (char_length(trim(name)) > 0),
    token_prefix TEXT NOT NULL CHECK (char_length(trim(token_prefix)) >= 8),
    secret_hash TEXT NOT NULL CHECK (char_length(secret_hash) = 64),
    scopes JSONB NOT NULL DEFAULT '{}'::jsonb CHECK (jsonb_typeof(scopes) = 'object'),
    read_only BOOLEAN NOT NULL DEFAULT true,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    last_used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_mcp_tokens_secret_hash UNIQUE (secret_hash),
    CONSTRAINT fk_mcp_tokens_member_same_workspace
        FOREIGN KEY (workspace_id, user_id)
        REFERENCES workspace_members(workspace_id, user_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_mcp_tokens_workspace_user
    ON mcp_tokens (workspace_id, user_id);
CREATE INDEX IF NOT EXISTS idx_mcp_tokens_workspace_active
    ON mcp_tokens (workspace_id)
    WHERE revoked_at IS NULL;
