-- OSKnow: Etapa 7 / v1.2 - Editor, Produtividade, Portabilidade, Webhooks e Recaptura Periódica
-- Todas as instruções são idempotentes para suportar execução repetida com segurança.

-- 0. Ajuste controlado do trigger de imutabilidade de document_versions para permitir hard-delete
--    exclusivamente quando a transação de expurgo definitivo da Lixeira sinalizar osknow.allow_hard_delete = 'true'.
CREATE OR REPLACE FUNCTION prevent_document_version_mutation()
RETURNS TRIGGER AS $$
BEGIN
    IF TG_OP = 'DELETE' AND current_setting('osknow.allow_hard_delete', true) = 'true' THEN
        RETURN OLD;
    END IF;
    RAISE EXCEPTION 'document_versions is immutable: % operation is not allowed', TG_OP;
END;
$$ LANGUAGE plpgsql;

-- Índice auxiliar para listagem e expurgo da Lixeira (30 dias)
CREATE INDEX IF NOT EXISTS idx_documents_workspace_deleted_at
    ON documents (workspace_id, deleted_at DESC)
    WHERE deleted_at IS NOT NULL;

-- 1. document_attachments (anexos enviados via Drag & Drop / toolbar do editor)
CREATE TABLE IF NOT EXISTS document_attachments (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    filename TEXT NOT NULL CHECK (char_length(trim(filename)) > 0),
    content_type TEXT NOT NULL CHECK (char_length(trim(content_type)) > 0),
    size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
    sha256 TEXT NOT NULL CHECK (char_length(sha256) = 64),
    storage_key TEXT NOT NULL CHECK (char_length(trim(storage_key)) > 0),
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_document_attachments_id_workspace UNIQUE (id, workspace_id),
    CONSTRAINT fk_document_attachments_document_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_document_attachments_workspace_document
    ON document_attachments (workspace_id, document_id, created_at DESC);

-- 2. note_templates (templates personalizados isolados por workspace)
CREATE TABLE IF NOT EXISTS note_templates (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (char_length(trim(name)) BETWEEN 1 AND 120),
    category TEXT NOT NULL DEFAULT 'geral' CHECK (char_length(trim(category)) BETWEEN 1 AND 60),
    description TEXT NOT NULL DEFAULT '' CHECK (char_length(description) <= 300),
    content TEXT NOT NULL DEFAULT '',
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_note_templates_workspace_name_lower
    ON note_templates (workspace_id, LOWER(trim(name)));
CREATE INDEX IF NOT EXISTS idx_note_templates_workspace_id
    ON note_templates (workspace_id, created_at DESC);

-- 3. user_document_favorites (favoritos por usuário e workspace)
CREATE TABLE IF NOT EXISTS user_document_favorites (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, workspace_id, document_id),
    CONSTRAINT fk_user_document_favorites_doc_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_user_document_favorites_user_workspace
    ON user_document_favorites (user_id, workspace_id, created_at DESC);

-- 4. user_document_recents (histórico de acessos recentes por usuário e workspace)
CREATE TABLE IF NOT EXISTS user_document_recents (
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    accessed_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, workspace_id, document_id),
    CONSTRAINT fk_user_document_recents_doc_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_user_document_recents_user_workspace_accessed
    ON user_document_recents (user_id, workspace_id, accessed_at DESC);

-- 5. document_links (backlinks extraídos de [[Título da Nota]] no salvamento)
CREATE TABLE IF NOT EXISTS document_links (
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    source_document_id UUID NOT NULL,
    target_document_id UUID,
    raw_target TEXT NOT NULL CHECK (char_length(trim(raw_target)) > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_document_links_no_self
        CHECK (target_document_id IS NULL OR source_document_id <> target_document_id),
    CONSTRAINT fk_document_links_source_same_workspace
        FOREIGN KEY (source_document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE,
    CONSTRAINT fk_document_links_target_same_workspace
        FOREIGN KEY (target_document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE SET NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_document_links_source_raw_target_lower
    ON document_links (workspace_id, source_document_id, LOWER(trim(raw_target)));
CREATE INDEX IF NOT EXISTS idx_document_links_workspace_target
    ON document_links (workspace_id, target_document_id)
    WHERE target_document_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_document_links_workspace_unresolved
    ON document_links (workspace_id, LOWER(trim(raw_target)))
    WHERE target_document_id IS NULL;

-- 6. document_share_links (links públicos somente-leitura com hash SHA-256)
CREATE TABLE IF NOT EXISTS document_share_links (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    label TEXT NOT NULL DEFAULT '' CHECK (char_length(label) <= 120),
    token_hash TEXT NOT NULL CHECK (char_length(token_hash) = 64),
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    expires_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_accessed_at TIMESTAMPTZ,
    CONSTRAINT uq_document_share_links_token_hash UNIQUE (token_hash),
    CONSTRAINT fk_document_share_links_doc_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_document_share_links_workspace_document
    ON document_share_links (workspace_id, document_id, created_at DESC);

-- 7. webhooks (configuração genérica de webhooks por workspace)
CREATE TABLE IF NOT EXISTS webhooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (char_length(trim(name)) BETWEEN 1 AND 120),
    target_url TEXT NOT NULL CHECK (char_length(trim(target_url)) > 0),
    secret_ciphertext_or_value TEXT NOT NULL CHECK (char_length(trim(secret_ciphertext_or_value)) > 0),
    secret_prefix TEXT NOT NULL CHECK (char_length(trim(secret_prefix)) > 0),
    events TEXT[] NOT NULL CHECK (cardinality(events) > 0),
    custom_headers JSONB NOT NULL DEFAULT '{}'::jsonb,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_webhooks_workspace_active
    ON webhooks (workspace_id, is_active, created_at DESC);

-- 8. webhook_deliveries (histórico de tentativas e entregas de webhooks)
CREATE TABLE IF NOT EXISTS webhook_deliveries (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_id UUID NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    event_type TEXT NOT NULL CHECK (char_length(trim(event_type)) > 0),
    status_code INTEGER NOT NULL DEFAULT 0,
    attempt INTEGER NOT NULL DEFAULT 1 CHECK (attempt >= 1),
    duration_ms INTEGER NOT NULL DEFAULT 0 CHECK (duration_ms >= 0),
    error_message TEXT NOT NULL DEFAULT '',
    delivered_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_webhook_delivered
    ON webhook_deliveries (webhook_id, delivered_at DESC);
CREATE INDEX IF NOT EXISTS idx_webhook_deliveries_workspace_delivered
    ON webhook_deliveries (workspace_id, delivered_at DESC);

-- 9. document_url_schedules (agendamento de recaptura periódica de URLs)
CREATE TABLE IF NOT EXISTS document_url_schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    source_url TEXT NOT NULL CHECK (char_length(trim(source_url)) > 0),
    interval_unit TEXT NOT NULL CHECK (interval_unit IN ('daily', 'weekly', 'monthly')),
    last_content_hash TEXT NOT NULL DEFAULT '',
    last_status TEXT NOT NULL DEFAULT 'pending' CHECK (last_status IN ('pending', 'unchanged', 'updated', 'error', 'skipped')),
    last_error TEXT NOT NULL DEFAULT '',
    last_run_at TIMESTAMPTZ,
    next_run_at TIMESTAMPTZ NOT NULL,
    is_active BOOLEAN NOT NULL DEFAULT true,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_document_url_schedules_document UNIQUE (document_id),
    CONSTRAINT fk_document_url_schedules_doc_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_document_url_schedules_due
    ON document_url_schedules (next_run_at ASC)
    WHERE is_active = true;
CREATE INDEX IF NOT EXISTS idx_document_url_schedules_workspace
    ON document_url_schedules (workspace_id, is_active);
