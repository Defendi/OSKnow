-- OSKnow: Busca híbrida (FTS + pgvector HNSW) e relacionamentos cruzados entre documentos (Etapa 3 - Knowledge)
-- Todas as instruções são idempotentes para suportar execução repetida com segurança.

CREATE EXTENSION IF NOT EXISTS vector;

-- 1. Suporte a Full-Text Search (tsvector + índice GIN) em documents
ALTER TABLE documents
    ADD COLUMN IF NOT EXISTS search_vector TSVECTOR;

CREATE INDEX IF NOT EXISTS idx_documents_search_vector_gin
    ON documents USING GIN (search_vector);

-- Garante constraint composta (id, workspace_id) em document_versions para FK multi-tenant de chunks
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'uq_document_versions_id_workspace'
          AND conrelid = 'document_versions'::regclass
    ) THEN
        ALTER TABLE document_versions
            ADD CONSTRAINT uq_document_versions_id_workspace UNIQUE (id, workspace_id);
    END IF;
END $$;

-- 2. Chunks e embeddings vetoriais (pgvector HNSW) isolados por workspace_id
CREATE TABLE IF NOT EXISTS document_chunks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    version_id UUID NOT NULL,
    version_number INTEGER NOT NULL CHECK (version_number >= 1),
    model_id TEXT NOT NULL CHECK (char_length(trim(model_id)) > 0),
    dimensions INTEGER NOT NULL CHECK (dimensions > 0),
    chunk_index INTEGER NOT NULL CHECK (chunk_index >= 0),
    content TEXT NOT NULL CHECK (char_length(trim(content)) > 0),
    embedding vector(384) NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_document_chunks_embedding_dims CHECK (vector_dims(embedding) = dimensions),
    CONSTRAINT uq_document_chunks_version_model_index UNIQUE (version_id, model_id, chunk_index),
    CONSTRAINT fk_document_chunks_document_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE,
    CONSTRAINT fk_document_chunks_version_same_workspace
        FOREIGN KEY (version_id, workspace_id)
        REFERENCES document_versions(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_document_chunks_workspace_id
    ON document_chunks (workspace_id);
CREATE INDEX IF NOT EXISTS idx_document_chunks_workspace_document
    ON document_chunks (workspace_id, document_id);
CREATE INDEX IF NOT EXISTS idx_document_chunks_version_id
    ON document_chunks (version_id);
CREATE INDEX IF NOT EXISTS idx_document_chunks_embedding_hnsw
    ON document_chunks USING hnsw (embedding vector_cosine_ops);

-- 3. Relacionamentos cruzados entre documentos (isolados por workspace_id e sem auto-relacionamento)
CREATE TABLE IF NOT EXISTS document_relations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    source_document_id UUID NOT NULL,
    target_document_id UUID NOT NULL,
    relation_type TEXT NOT NULL DEFAULT 'related'
        CHECK (relation_type IN ('related', 'references', 'derived_from', 'supersedes')),
    created_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_document_relations_no_self CHECK (source_document_id <> target_document_id),
    CONSTRAINT uq_document_relations_unique
        UNIQUE (workspace_id, source_document_id, target_document_id, relation_type),
    CONSTRAINT fk_document_relations_source_same_workspace
        FOREIGN KEY (source_document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE,
    CONSTRAINT fk_document_relations_target_same_workspace
        FOREIGN KEY (target_document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_document_relations_workspace_id
    ON document_relations (workspace_id);
CREATE INDEX IF NOT EXISTS idx_document_relations_source_document_id
    ON document_relations (source_document_id);
CREATE INDEX IF NOT EXISTS idx_document_relations_target_document_id
    ON document_relations (target_document_id);
