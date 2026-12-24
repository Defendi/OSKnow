# TRD-007: Etapa 7 — v1.2 (`Editor & Diff`, `Produtividade`, `Portabilidade & Share Links` e `Webhooks / Recaptura / White-Label`)

> **Documento de Origem:** [`docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md`](../prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md)  
> **Baseline Global:** [`docs/trd.md`](../trd.md)  
> **Depende de:** `TRD-001` a `TRD-006`  
> **ADRs Vinculadas:** [`ADR-0002`](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [`ADR-0003`](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md), [`ADR-0004`](../decisions/0004-sso-lldap-rbac-plataforma-e-governanca.md), [`ADR-0005`](../decisions/0005-editor-produtividade-portabilidade-e-ecossistema-open-source.md)  
> **Escopo:** Comparador visual de versões (Diff unificado/lado a lado), Templates embutidos e por workspace, Toolbar visual + Split View sanitizado, Drag & Drop seguro de anexos, Command Palette (`Ctrl+K`/`Cmd+K`), Favoritos, Recentes, Lixeira recuperável (30 dias), Backlinks (`[[Título]]`), Exportação multi-escopo (Markdown, PDF editorial, pacote compatível com Microsoft OneNote), Links públicos `/share/:token` (`SHA-256` + `noindex, nofollow`), Gestor de Webhooks (HMAC-SHA256, retries RabbitMQ, anti-SSRF), Recaptura periódica de URLs e Configuração White-Label via `GET /api/v1/config/public`.

---

## Stack

| Dimensão | Valor |
|---|---|
| Core (`services/core`) | Go 1.26 + `pgx/v5` + stdlib (`archive/zip`, `crypto/rand`, `crypto/sha256`, `crypto/aes`, `crypto/cipher`, `crypto/hmac`, `net`) + `StorageAdapter` (Filesystem/S3) |
| Gateway (`services/gateway`) | Go 1.26 stdlib HTTP — rotas públicas `/api/v1/config/public`, `/api/v1/public/share/*`, `/share/*`, proxy autenticado para `core`/`management-api`/`auth` |
| Auth (`services/auth`) | Go 1.26 — enforcement de flags independentes (`LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED`, `LLDAP_ENABLED`) |
| Management API (`services/management-api`) | Go 1.26 + `pgx/v5` — visão administrativa global de Webhooks (`/api/v1/admin/webhooks*`) protegida por `platform_role = 'admin'` |
| Workers Assíncronos (`services/ingestion-workers`) | Python 3.12 + `pika` (RabbitMQ) + `httpx` + `psycopg` + `beautifulsoup4` + `markdownify` — consumidor de Webhooks (`osknow.webhooks.dispatch`) e agendador de recaptura periódica de URLs |
| Backoffice HTML5 (`web/`) | TypeScript 5.8 + Vite 6 + `zod` (zero frameworks pesados adicionais) — Markdown/XSS sanitizer, Diff viewer, Toolbar/Split View, Drag & Drop, Command Palette, Lixeira, Backlinks, Exportação, Share view pública, Webhooks UI e consumo de White-Label |
| Banco de Dados | PostgreSQL (`pgvector` + `pgcrypto`) — migração única idempotente `migrations/0009_editor_productivity_portability_ecosystem.sql` |

---

## Arquitetura

### Padrão arquitetural

Evolução incremental sobre a arquitetura de microsserviços existente em 4 domínios coesos:

1. **Autoria e Anexos (`services/core` + `web/` — `OSK-53`):**
   - Evolução do endpoint `DiffDocumentVersions` (algoritmo LCS com guarda de complexidade e metadados das versões) + renderizador Unificado e Lado a Lado no frontend.
   - Catálogo imutável de 4 templates embutidos + CRUD multi-tenant de `note_templates`.
   - Upload de anexos via Drag & Drop (`document_attachments`) com validação estrita de **magic bytes**, limite de tamanho, status do workspace e armazenamento no `StorageAdapter`.
   - Parser/sanitizador Markdown→HTML sem dependências pesadas (`web/src/domain/markdown.ts`) com proteção estrita contra XSS.
2. **Produtividade e Grafo de Conhecimento (`services/core` + `web/` — `OSK-54`):**
   - Command Palette global (`Ctrl+K`/`Cmd+K`) integrando busca, troca de workspace, criação de nota, modais e tema 100% por teclado.
   - Persistência de Favoritos (`user_document_favorites`) e Recentes (`user_document_recents`) por usuário e workspace.
   - Gestão da Lixeira sobre `documents.deleted_at` (retenção configurável de 30 dias, restauração com validação de cota/status, exclusão permanente controlada via `SET LOCAL osknow.allow_hard_delete = 'true'` e worker interno de expurgo).
   - Extração automática de backlinks `[[Título da Nota]]` na gravação do documento (`document_links`).
3. **Portabilidade e Compartilhamento Público (`services/core` + `services/gateway` + `web/` — `OSK-55`):**
   - Motor de exportação no `services/core` suportando 4 escopos (`document`, `selection`, `notebook`, `workspace`) e 3 formatos (`markdown`, `pdf`, `onenote`), excluindo itens na Lixeira e sanitizando nomes de arquivo.
   - Links públicos somente-leitura (`document_share_links`) com token 256-bit `crypto/rand`, persistência exclusiva do hash `SHA-256`, validação de expiração/revogação/workspace ativo e entrega limpa com `X-Robots-Tag: noindex, nofollow`.
4. **Ecossistema Reativo e White-Label (`services/core` + `services/management-api` + `services/auth` + `services/gateway` + `services/ingestion-workers` + `web/` — `OSK-56`):**
   - CRUD de `webhooks` por workspace (`/api/v1/workspaces/{workspaceID}/webhooks*`) e visão global administrativa (`/api/v1/admin/webhooks*`), fila RabbitMQ `osknow.webhooks.dispatch` + DLQ `osknow.webhooks.dlq`, assinatura `X-OSKnow-Signature-256`, retries exponenciais, histórico em `webhook_deliveries` e proteção anti-SSRF com DNS pinning e `SSRF_ALLOWLIST`.
   - Agendamento de recaptura periódica (`document_url_schedules`) executado pelo `ingestion-workers`, criando `vN+1` e disparando `document.versioned` apenas quando o `SHA-256` do conteúdo normalizado mudar.
   - Endpoint público `GET /api/v1/config/public` (whitelist explícita sem segredos) no `gateway` alimentando branding, tema/locale padrão, retenção e flags de autenticação (enforçadas também no `services/auth`).

---

## Schema de Banco de Dados (`migrations/0009_editor_productivity_portability_ecosystem.sql`)

A migração única da Etapa 7 é 100% idempotente e mantém o isolamento multi-tenant no nível relacional por meio de FKs compostas `(document_id, workspace_id) REFERENCES documents(id, workspace_id)`.

```sql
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
```

---

## Filas RabbitMQ e Variáveis de Ambiente

### Filas adicionadas
| Fila / Exchange | Tipo | Uso |
|---|---|---|
| `osknow.webhooks.dlx` | Exchange `direct` (durável) | Dead-Letter Exchange para entregas de webhooks esgotadas |
| `osknow.webhooks.dlq` | Fila durável | Dead-Letter Queue de webhooks (monitorável em `/api/v1/ops/dlq`) |
| `osknow.webhooks.dispatch` | Fila durável com DLX | Despacho assíncrono de eventos de webhook com backoff exponencial |

### Novas variáveis de ambiente (White-Label, Segurança e Operação)
| Variável | Padrão | Serviço(s) | Exposta em `/config/public`? |
|---|---|---|---|
| `APP_NAME` | `OSKnow` | `gateway` | Sim (`app_name`) |
| `APP_TAGLINE` | `Open Source Knowledge Platform` | `gateway` | Sim (`app_tagline`) |
| `APP_LOGO_LIGHT_URL` | `""` | `gateway` | Sim (`logo_light_url`) |
| `APP_LOGO_DARK_URL` | `""` | `gateway` | Sim (`logo_dark_url`) |
| `APP_FAVICON_URL` | `/favicon.svg` | `gateway` | Sim (`favicon_url`) |
| `APP_SUPPORT_URL` | `""` | `gateway` | Sim (`support_url`) |
| `CORPORATE_AUTH_LABEL` | `Acesso Corporativo (LLDAP)` | `gateway`, `auth` | Sim (`corporate_auth_label`) |
| `LOCAL_AUTH_ENABLED` | `true` | `gateway`, `auth` | Sim (`auth.local_enabled`) |
| `LOCAL_REGISTRATION_ENABLED` | `true` | `gateway`, `auth` | Sim (`auth.local_registration_enabled`) |
| `GOOGLE_AUTH_ENABLED` | derivado de `GOOGLE_CLIENT_ID` | `gateway`, `auth` | Sim (`auth.google_enabled`) |
| `LLDAP_ENABLED` | `false` | `gateway`, `auth` | Sim (`auth.lldap_enabled`) |
| `DEFAULT_WORKSPACE_MAX_DOCUMENTS` | `100` | `gateway`, `core`, `auth` | Sim (`defaults.workspace_max_documents`) |
| `DEFAULT_THEME` | `light` | `gateway` | Sim (`defaults.theme`) |
| `DEFAULT_LOCALE` | `pt-BR` | `gateway` | Sim (`defaults.locale`) |
| `TRASH_RETENTION_DAYS` | `30` | `gateway`, `core` | Sim (`retention.trash_days`) |
| `AUDIT_RETENTION_DAYS` | `90` | `gateway`, `audit-service` | Sim (`retention.audit_days`) |
| `MAX_ATTACHMENT_BYTES` | `10485760` (10 MiB) | `core` | Não |
| `SSRF_ALLOWLIST` | `""` | `core`, `ingestion-workers` | Não |
| `WEBHOOK_SECRET_ENCRYPTION_KEY` | (obrigatória em prod; 32 bytes hex/base64) | `core`, `management-api`, `ingestion-workers` | Não |
| `WEBHOOK_QUEUE_NAME` | `osknow.webhooks.dispatch` | `core`, `ingestion-workers` | Não |
| `URL_RECAPTURE_POLL_SECONDS` | `60` | `ingestion-workers` | Não |

---

## Requisitos Não-Funcionais

| Dimensão | Requisito |
|---|---|
| Segurança XSS | 100% do HTML renderizado no Split View, Leitura e `/share/:token` passa por sanitizador whitelist removendo `<script>`, `<iframe>`, `<svg>`, `on*` e URIs `javascript:` / `data:text/html` |
| Segurança de Upload | Validação de magic bytes obrigatória no backend (`PNG`, `JPEG`, `WebP`, `PDF`), bloqueando extensões adulteradas com `415 Unsupported Media Type` |
| Segurança Share Links | Token 256-bit `crypto/rand`, persistência exclusiva de `SHA-256`, header `X-Robots-Tag: noindex, nofollow`, meta robots e resposta `404` neutra para inválido/revogado/expirado |
| Segurança Anti-SSRF | Validação de IP resolvido (DNS pinning) bloqueando RFC 1918, loopback, link-local e metadata (`169.254.169.254`) no cadastro, teste, disparo de webhook e recaptura periódica |
| Isolamento Multi-Tenant | FKs compostas `(document_id, workspace_id)` em todas as novas tabelas; queries sempre filtradas por `workspace_id` |
| Performance | Diff p95 < 150 ms; extração de backlinks < 30 ms no save; exportação `.zip` em streaming sem manter múltiplos arquivos duplicados em memória |
| Zero Vazamento em Config Pública | `GET /api/v1/config/public` serializa struct dedicada com whitelist estrita — testes automatizados validam ausência de chaves contendo `secret`, `password`, `token`, `key`, `database` |

---

## Padrões e Estratégia de Verificação

- **Go (`go test ./...`):**
  - `services/core`: testes de Diff (LCS + metadados + guarda de tamanho), CRUD de templates + catálogo embutido, upload de anexos com magic bytes (PNG/JPEG/WebP/PDF válidos vs executável disfarçado), Favoritos/Recentes, Lixeira (listar, restaurar com cota/status, hard-delete com `osknow.allow_hard_delete`), extração/resolução de backlinks `[[...]]`, exportação (Markdown, PDF `%PDF-1.4`, OneNote ZIP `.mht`/`.html`/`index.html`), Share Links (hash SHA-256, expiração, revogação), Webhooks CRUD + anti-SSRF + HMAC, agendamentos de recaptura.
  - `services/auth`: testes das flags `LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED`, `LLDAP_ENABLED` retornando `403` quando desabilitadas.
  - `services/gateway`: testes de `GET /api/v1/config/public` (zero segredos), rotas públicas `/share/:token` e `/api/v1/public/share/:token`.
  - `services/management-api`: testes dos endpoints globais `/api/v1/admin/webhooks*` com RBAC `platform_role=admin`.
- **Python (`pytest` em `services/ingestion-workers`):**
  - Testes do consumidor de webhooks (assinatura `X-OSKnow-Signature-256`, headers customizados, retries/backoff, registro em `webhook_deliveries`, bloqueio anti-SSRF).
  - Testes do agendador de recaptura (hash igual não gera versão; hash diferente cria `vN+1` e publica `document.versioned`; workspace suspenso ignorado; SSRF bloqueado).
- **TypeScript (`pnpm test` / Vitest em `web/`):**
  - Testes de `markdown.ts` (sanitização XSS), `diff-view.ts` (unificado e lado a lado), `editor-toolbar.ts`, `command-palette.ts` (`Ctrl+K`, navegação por teclado, RBAC), `trash-modal.ts`, `backlinks-panel.ts`, `export-modal.ts`, `share-view.ts` (`noindex, nofollow`), `webhooks-panel.ts` e `public-config.ts`.

---

## Especificações OpenSPEC Vinculadas

| Spec | Card Jira | Escopo |
|---|---|---|
| [`OSK-53-editor-diff-templates-dragdrop.md`](../specs/OSK-53-editor-diff-templates-dragdrop.md) | `OSK-53` | Diff visual de versões, Templates embutidos e por workspace, Toolbar + Split View sanitizado e Drag & Drop de anexos |
| [`OSK-54-productivity-palette-trash-backlinks.md`](../specs/OSK-54-productivity-palette-trash-backlinks.md) | `OSK-54` | Command Palette (`Ctrl+K`), Favoritos, Recentes, Lixeira (30 dias) e Backlinks `[[Título]]` |
| [`OSK-55-export-onenote-and-share-links.md`](../specs/OSK-55-export-onenote-and-share-links.md) | `OSK-55` | Exportação multi-escopo (Markdown, PDF editorial, pacote OneNote) e Share Links `/share/:token` |
| [`OSK-56-webhooks-url-recapture-whitelabel.md`](../specs/OSK-56-webhooks-url-recapture-whitelabel.md) | `OSK-56` | Webhooks (HMAC, RabbitMQ, anti-SSRF), Recaptura periódica de URLs e White-Label (`GET /api/v1/config/public`) |
