-- OSKnow: Schema inicial multi-tenant (Etapa 1 - Foundation)
-- Todas as instruções são idempotentes para suportar execução repetida com segurança.

CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS vector;

-- 1. users
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email TEXT NOT NULL CHECK (char_length(trim(email)) > 0),
    name TEXT NOT NULL DEFAULT '',
    password_hash TEXT,
    email_verified BOOLEAN NOT NULL DEFAULT false,
    is_active BOOLEAN NOT NULL DEFAULT true,
    failed_login_attempts INTEGER NOT NULL DEFAULT 0 CHECK (failed_login_attempts >= 0),
    last_failed_login_at TIMESTAMPTZ,
    locked_until TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email_lower
    ON users (LOWER(email));

-- 2. oauth_identities
CREATE TABLE IF NOT EXISTS oauth_identities (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider TEXT NOT NULL CHECK (char_length(trim(provider)) > 0),
    provider_user_id TEXT NOT NULL CHECK (char_length(trim(provider_user_id)) > 0),
    email TEXT NOT NULL CHECK (char_length(trim(email)) > 0),
    email_verified BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_oauth_provider_subject UNIQUE (provider, provider_user_id)
);

CREATE INDEX IF NOT EXISTS idx_oauth_identities_user_id
    ON oauth_identities (user_id);

-- 3. workspaces (tenant_id)
CREATE TABLE IF NOT EXISTS workspaces (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name TEXT NOT NULL CHECK (char_length(trim(name)) > 0),
    slug TEXT NOT NULL CHECK (char_length(trim(slug)) > 0),
    is_personal BOOLEAN NOT NULL DEFAULT false,
    owner_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_workspaces_slug UNIQUE (slug)
);

CREATE INDEX IF NOT EXISTS idx_workspaces_owner_user_id
    ON workspaces (owner_user_id);

-- 4. sessions (armazena apenas hash SHA-256 do token, nunca o token em texto claro)
CREATE TABLE IF NOT EXISTS sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    active_workspace_id UUID REFERENCES workspaces(id) ON DELETE SET NULL,
    token_hash TEXT NOT NULL CHECK (char_length(token_hash) >= 64),
    user_agent TEXT NOT NULL DEFAULT '',
    ip_address TEXT NOT NULL DEFAULT '',
    expires_at TIMESTAMPTZ NOT NULL,
    revoked_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_sessions_token_hash UNIQUE (token_hash)
);

CREATE INDEX IF NOT EXISTS idx_sessions_user_id
    ON sessions (user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_active_workspace_id
    ON sessions (active_workspace_id);
CREATE INDEX IF NOT EXISTS idx_sessions_expires_at
    ON sessions (expires_at);

-- 5. workspace_members (roles: Administrador, Membro)
CREATE TABLE IF NOT EXISTS workspace_members (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role TEXT NOT NULL CHECK (role IN ('Administrador', 'Membro')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_workspace_members_workspace_user UNIQUE (workspace_id, user_id)
);

CREATE INDEX IF NOT EXISTS idx_workspace_members_workspace_id
    ON workspace_members (workspace_id);
CREATE INDEX IF NOT EXISTS idx_workspace_members_user_id
    ON workspace_members (user_id);

-- 6. invitations (token em hash seguro, expiração padrão de 7 dias)
CREATE TABLE IF NOT EXISTS invitations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    email TEXT NOT NULL CHECK (char_length(trim(email)) > 0),
    role TEXT NOT NULL CHECK (role IN ('Administrador', 'Membro')),
    token_hash TEXT NOT NULL CHECK (char_length(token_hash) >= 64),
    invited_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'revoked', 'expired')),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT (now() + interval '7 days'),
    accepted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_invitations_token_hash UNIQUE (token_hash)
);

CREATE INDEX IF NOT EXISTS idx_invitations_workspace_id
    ON invitations (workspace_id);
CREATE INDEX IF NOT EXISTS idx_invitations_email_lower
    ON invitations (LOWER(email));
CREATE INDEX IF NOT EXISTS idx_invitations_status
    ON invitations (status);

-- 7. collections
CREATE TABLE IF NOT EXISTS collections (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (char_length(trim(name)) > 0),
    description TEXT NOT NULL DEFAULT '',
    created_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_collections_id_workspace UNIQUE (id, workspace_id),
    CONSTRAINT uq_collections_workspace_name UNIQUE (workspace_id, name)
);

CREATE INDEX IF NOT EXISTS idx_collections_workspace_id
    ON collections (workspace_id);

-- 8. notebooks (FK composta (collection_id, workspace_id) bloqueia vínculo cross-tenant no nível de banco)
CREATE TABLE IF NOT EXISTS notebooks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    collection_id UUID NOT NULL,
    name TEXT NOT NULL CHECK (char_length(trim(name)) > 0),
    description TEXT NOT NULL DEFAULT '',
    created_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_notebooks_id_workspace UNIQUE (id, workspace_id),
    CONSTRAINT uq_notebooks_collection_name UNIQUE (collection_id, name),
    CONSTRAINT fk_notebooks_collection_same_workspace
        FOREIGN KEY (collection_id, workspace_id)
        REFERENCES collections(id, workspace_id)
        ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_notebooks_workspace_id
    ON notebooks (workspace_id);
CREATE INDEX IF NOT EXISTS idx_notebooks_collection_id
    ON notebooks (collection_id);

-- 9. permissions (granularidade: Leitura, Leitura e Edição)
CREATE TABLE IF NOT EXISTS permissions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    resource_type TEXT NOT NULL CHECK (resource_type IN ('collection', 'notebook')),
    collection_id UUID,
    notebook_id UUID,
    access_level TEXT NOT NULL CHECK (access_level IN ('Leitura', 'Leitura e Edição')),
    granted_by_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT chk_permissions_target CHECK (
        (resource_type = 'collection' AND collection_id IS NOT NULL AND notebook_id IS NULL)
        OR
        (resource_type = 'notebook' AND notebook_id IS NOT NULL AND collection_id IS NULL)
    ),
    CONSTRAINT fk_permissions_collection_same_workspace
        FOREIGN KEY (collection_id, workspace_id)
        REFERENCES collections(id, workspace_id)
        ON DELETE CASCADE,
    CONSTRAINT fk_permissions_notebook_same_workspace
        FOREIGN KEY (notebook_id, workspace_id)
        REFERENCES notebooks(id, workspace_id)
        ON DELETE CASCADE
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_permissions_unique_collection
    ON permissions (workspace_id, user_id, collection_id)
    WHERE collection_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_permissions_unique_notebook
    ON permissions (workspace_id, user_id, notebook_id)
    WHERE notebook_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_permissions_workspace_id
    ON permissions (workspace_id);
CREATE INDEX IF NOT EXISTS idx_permissions_user_id
    ON permissions (user_id);

-- 10. documents
CREATE TABLE IF NOT EXISTS documents (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    notebook_id UUID NOT NULL,
    title TEXT NOT NULL CHECK (char_length(trim(title)) > 0),
    origin TEXT NOT NULL DEFAULT 'manual' CHECK (char_length(trim(origin)) > 0),
    categories TEXT[] NOT NULL DEFAULT '{}',
    current_version INTEGER NOT NULL DEFAULT 1 CHECK (current_version >= 1),
    author_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_documents_id_workspace UNIQUE (id, workspace_id),
    CONSTRAINT fk_documents_notebook_same_workspace
        FOREIGN KEY (notebook_id, workspace_id)
        REFERENCES notebooks(id, workspace_id)
        ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_documents_workspace_id
    ON documents (workspace_id);
CREATE INDEX IF NOT EXISTS idx_documents_notebook_id
    ON documents (notebook_id);
CREATE INDEX IF NOT EXISTS idx_documents_author_user_id
    ON documents (author_user_id);

-- 11. document_versions (histórico imutável v1, v2, ...)
CREATE TABLE IF NOT EXISTS document_versions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    version_number INTEGER NOT NULL CHECK (version_number >= 1),
    title TEXT NOT NULL CHECK (char_length(trim(title)) > 0),
    content TEXT NOT NULL DEFAULT '',
    content_format TEXT NOT NULL DEFAULT 'markdown',
    origin TEXT NOT NULL DEFAULT 'manual' CHECK (char_length(trim(origin)) > 0),
    author_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_document_versions_doc_version UNIQUE (document_id, version_number),
    CONSTRAINT fk_document_versions_document_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_document_versions_workspace_id
    ON document_versions (workspace_id);
CREATE INDEX IF NOT EXISTS idx_document_versions_document_id
    ON document_versions (document_id);

CREATE OR REPLACE FUNCTION prevent_document_version_mutation()
RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'document_versions is immutable: % operation is not allowed', TG_OP;
END;
$$ LANGUAGE plpgsql;

DROP TRIGGER IF EXISTS trg_document_versions_immutable ON document_versions;
CREATE TRIGGER trg_document_versions_immutable
    BEFORE UPDATE OR DELETE ON document_versions
    FOR EACH ROW
    EXECUTE FUNCTION prevent_document_version_mutation();

-- 12. tags e document_tags (N:N isolado por workspace_id)
CREATE TABLE IF NOT EXISTS tags (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name TEXT NOT NULL CHECK (char_length(trim(name)) > 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_tags_id_workspace UNIQUE (id, workspace_id),
    CONSTRAINT uq_tags_workspace_name UNIQUE (workspace_id, name)
);

CREATE INDEX IF NOT EXISTS idx_tags_workspace_id
    ON tags (workspace_id);

CREATE TABLE IF NOT EXISTS document_tags (
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    document_id UUID NOT NULL,
    tag_id UUID NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (document_id, tag_id),
    CONSTRAINT fk_document_tags_document_same_workspace
        FOREIGN KEY (document_id, workspace_id)
        REFERENCES documents(id, workspace_id)
        ON DELETE CASCADE,
    CONSTRAINT fk_document_tags_tag_same_workspace
        FOREIGN KEY (tag_id, workspace_id)
        REFERENCES tags(id, workspace_id)
        ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_document_tags_workspace_id
    ON document_tags (workspace_id);
CREATE INDEX IF NOT EXISTS idx_document_tags_tag_id
    ON document_tags (tag_id);
