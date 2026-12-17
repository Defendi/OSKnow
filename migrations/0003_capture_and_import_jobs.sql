-- OSKnow: Suporte a recaptura por source_url e filas de importação (Etapa 2 - Capture)

ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS source_url TEXT;

CREATE INDEX IF NOT EXISTS idx_documents_notebook_source_url
    ON documents (workspace_id, notebook_id, source_url)
    WHERE source_url IS NOT NULL AND deleted_at IS NULL;

CREATE TABLE IF NOT EXISTS import_batches (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    notebook_id UUID NOT NULL,
    created_by UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    status TEXT NOT NULL DEFAULT 'pendente' CHECK (status IN ('pendente', 'processando', 'concluído', 'concluído_com_erros', 'erro')),
    total_items INTEGER NOT NULL DEFAULT 0 CHECK (total_items >= 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_import_batches_id_workspace UNIQUE (id, workspace_id),
    CONSTRAINT fk_import_batches_notebook_same_workspace
        FOREIGN KEY (notebook_id, workspace_id)
        REFERENCES notebooks(id, workspace_id)
        ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_import_batches_workspace_id
    ON import_batches (workspace_id);
CREATE INDEX IF NOT EXISTS idx_import_batches_notebook_id
    ON import_batches (notebook_id);

CREATE TABLE IF NOT EXISTS import_jobs (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    batch_id UUID NOT NULL,
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    notebook_id UUID NOT NULL,
    document_id UUID,
    filename TEXT NOT NULL CHECK (char_length(trim(filename)) > 0),
    content_type TEXT NOT NULL DEFAULT 'application/octet-stream',
    extension TEXT NOT NULL CHECK (extension IN ('.enex', '.pdf', '.docx', '.doc', '.md', '.txt', '.html')),
    size_bytes BIGINT NOT NULL CHECK (size_bytes >= 0),
    sha256 TEXT NOT NULL CHECK (char_length(sha256) = 64),
    storage_key TEXT NOT NULL CHECK (char_length(trim(storage_key)) > 0),
    status TEXT NOT NULL DEFAULT 'pendente' CHECK (status IN ('pendente', 'processando', 'concluído', 'erro')),
    error_message TEXT NOT NULL DEFAULT '',
    attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    correlation_id TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT fk_import_jobs_batch_same_workspace
        FOREIGN KEY (batch_id, workspace_id)
        REFERENCES import_batches(id, workspace_id)
        ON DELETE CASCADE,
    CONSTRAINT fk_import_jobs_notebook_same_workspace
        FOREIGN KEY (notebook_id, workspace_id)
        REFERENCES notebooks(id, workspace_id)
        ON DELETE RESTRICT,
    CONSTRAINT fk_import_jobs_document_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE SET NULL
);

CREATE INDEX IF NOT EXISTS idx_import_jobs_batch_id
    ON import_jobs (batch_id);
CREATE INDEX IF NOT EXISTS idx_import_jobs_workspace_id
    ON import_jobs (workspace_id);
CREATE INDEX IF NOT EXISTS idx_import_jobs_status
    ON import_jobs (status);
