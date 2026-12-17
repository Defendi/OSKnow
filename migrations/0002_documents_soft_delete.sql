-- OSKnow: Suporte a arquivamento lógico (soft-delete) em documents preservando imutabilidade de document_versions.
ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS deleted_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_documents_active_notebook
    ON documents (workspace_id, notebook_id)
    WHERE deleted_at IS NULL;
