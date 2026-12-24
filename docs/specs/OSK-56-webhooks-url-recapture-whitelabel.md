---
type: openspec
version: 1.0.0
id: SPEC-OSK-56-001
jira: "OSK-56"
prd_ref: "docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md"
trd_ref: "docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - webhooks
  - hmac
  - ssrf
  - rabbitmq
  - url-recapture
  - white-label
---

# OpenSPEC: [OSK-56] — Gestor de Webhooks (HMAC/RabbitMQ/Anti-SSRF), Recaptura Periódica de URLs e White-Label (`/api/v1/config/public`)

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `PRD-008` (US11–US13), `TRD-007` e `ADR-0005`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-56`
- **PRD de Origem:** [`docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md`](../prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md) (US11, US12, US13)
- **TRD da Etapa:** [`docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md`](../trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md)
- **ADRs Vinculadas:** [`ADR-0002`](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [`ADR-0004`](../decisions/0004-sso-lldap-rbac-plataforma-e-governanca.md), [`ADR-0005`](../decisions/0005-editor-produtividade-portabilidade-e-ecossistema-open-source.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** Sistemas externos não recebem eventos assinados em tempo real do OSKnow; documentos capturados de URLs ficam desatualizados sem recaptura periódica; e instâncias self-hosted não conseguem configurar marca, logos, provedores de login e defaults operacionais apenas por variáveis de ambiente.
- **Solução Técnica:**
  1. **Gestor de Webhooks (`services/core` + `services/management-api` + `services/ingestion-workers` + `web/`):** CRUD por workspace em **Integrações / Chaves** e visão global no **Painel Administrativo**; despacho assíncrono via RabbitMQ (`osknow.webhooks.dispatch` + `osknow.webhooks.dlq`); assinatura `X-OSKnow-Signature-256`; retries com backoff exponencial; botão **Enviar Teste**; histórico em `webhook_deliveries`; e proteção **anti-SSRF com validação de IP resolvido (DNS pinning)** + `SSRF_ALLOWLIST`.
  2. **Recaptura Periódica de URLs (`services/core` + `services/ingestion-workers` + `web/`):** configuração de frequência (`daily`, `weekly`, `monthly`) por documento com `source_url`; agendador no `ingestion-workers` com anti-SSRF que cria `vN+1` e dispara `document.versioned` exclusivamente quando o `SHA-256` do conteúdo mudar.
  3. **White-Label & Flags de Autenticação (`services/gateway` + `services/auth` + `web/`):** endpoint público `GET /api/v1/config/public` (zero segredos) expondo branding, defaults e flags (`LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED`, `LLDAP_ENABLED`) enforçadas no backend (`services/auth`) e aplicadas no bootstrap do Backoffice.
- **Fora de Escopo:** CSS/HTML arbitrário editável via painel web; execução de scripts customizados por evento no servidor.

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (US11):** Prover CRUD de webhooks por workspace (`/api/v1/workspaces/{workspaceID}/webhooks*`) e gestão global administrativa (`/api/v1/admin/webhooks*` restrita a `platform_role = 'admin'`).
- **RF-002 (US11):** Suportar assinatura dos eventos: `document.created`, `document.updated`, `document.versioned`, `document.deleted`, `ingestion.completed`, `ingestion.failed`, `workspace.quota_warning`, cabeçalhos HTTP customizados e segredo cifrado em repouso (`AES-256-GCM`) exibido apenas na criação/rotação.
- **RF-003 (US11):** Assinar 100% das entregas com `X-OSKnow-Signature-256: sha256=<hmac-sha256-hex>`, incluir `X-OSKnow-Event` e `X-OSKnow-Delivery-ID`, executar até 4 tentativas com backoff exponencial (`5s`, `30s`, `120s`, `600s`) em timeout/`429`/`5xx`, gravar cada tentativa em `webhook_deliveries` e prover `POST .../test`.
- **RF-004 (US11 & US12):** Aplicar proteção **anti-SSRF com DNS pinning** em todo cadastro/edição/teste de webhook e em toda requisição de saída (disparo de webhook e recaptura de URL), bloqueando IPs privados RFC 1918, loopback (`127.0.0.0/8`, `::1`), link-local e metadata de nuvem (`169.254.169.254`), salvo match explícito em `SSRF_ALLOWLIST`.
- **RF-005 (US12):** Permitir configurar recaptura periódica (`daily`, `weekly`, `monthly` ou desativado) apenas para documentos com `source_url` preenchido; na execução periódica, criar nova versão imutável (`vN+1`) e disparar `document.versioned` somente se o `SHA-256` do conteúdo normalizado diferir de `last_content_hash`; pular workspaces `suspended` ou sem cota.
- **RF-006 (US13):** Expor `GET /api/v1/config/public` sem exigir autenticação retornando exclusivamente campos da whitelist pública (marca, logos claro/escuro, favicon, suporte, `corporate_auth_label`, flags de auth, `defaults` e `retention`) — zero segredos.
- **RF-007 (US13):** Enforçar `LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED` e `LLDAP_ENABLED` no `services/auth` (retornando `403 Forbidden` quando desabilitados) e refletir dinamicamente no `web/src/main.ts`, `login-view.ts` e `backoffice-view.ts`.

---

## 4. Arquivos a Criar e Editar

### Criar
- `services/core/internal/infrastructure/ssrf.go` — validador anti-SSRF com resolução DNS, bloqueio de CIDRs privados/metadata, `SSRF_ALLOWLIST` e `SafeDialContext` (DNS pinning)
- `services/core/internal/infrastructure/ssrf_test.go`
- `services/core/internal/infrastructure/secret_cipher.go` — cifragem/decifragem `AES-256-GCM` para segredos de webhook
- `services/core/internal/domain/ecosystem.go` — structs `Webhook`, `WebhookDelivery`, `WebhookEventMessage`, `DocumentURLSchedule`
- `services/core/internal/infrastructure/postgres_ecosystem_repo.go` — repositórios `webhooks`, `webhook_deliveries`, `document_url_schedules`
- `services/core/internal/application/webhook_service.go` — CRUD webhooks, teste síncrono/assíncrono com anti-SSRF e histórico de entregas
- `services/core/internal/application/schedule_service.go` — CRUD de agendamento de recaptura de URLs
- `services/core/internal/presentation/ecosystem_handlers.go` — handlers HTTP de webhooks e agendamentos
- `services/core/internal/application/webhook_service_test.go`
- `services/core/internal/application/schedule_service_test.go`
- `services/gateway/internal/presentation/public_config.go` — struct whitelist + handler `GET /api/v1/config/public`
- `services/gateway/internal/presentation/public_config_test.go`
- `services/ingestion-workers/src/ssrf.py` — validador anti-SSRF Python com DNS pinning e `SSRF_ALLOWLIST`
- `services/ingestion-workers/src/webhooks_worker.py` — consumidor RabbitMQ `osknow.webhooks.dispatch` com HMAC-SHA256, retries e `webhook_deliveries`
- `services/ingestion-workers/src/url_recapture.py` — agendador periódico `document_url_schedules` com extração HTML→Markdown, comparação SHA-256 e disparo de `document.versioned`
- `services/ingestion-workers/tests/test_webhooks_and_recapture.py`
- `web/src/infrastructure/public-config.ts` — carregamento, validação Zod e aplicação de White-Label (título, favicon, logos, tema padrão, flags)
- `web/src/presentation/webhooks-panel.ts` — UI de gestão de webhooks + Enviar Teste + Histórico de Entregas (usado em Integrações e Painel Admin)
- `web/tests/unit/webhooks-recapture-whitelabel.test.ts`

### Editar
- `services/core/internal/infrastructure/rabbitmq_publisher.go` — declarar `osknow.webhooks.dlx`, `osknow.webhooks.dlq`, `osknow.webhooks.dispatch` e método `PublishWebhookEvent`
- `services/core/internal/application/document_service.go` e `capture_service.go` — publicar eventos `document.created`, `document.updated`, `document.versioned`, `document.deleted`
- `services/core/internal/presentation/router.go` e `services/core/cmd/main.go` — registrar rotas de webhooks e agendamentos
- `services/management-api/internal/domain/admin.go`, `infrastructure/postgres_admin_repo.go`, `application/admin_service.go`, `presentation/admin_handlers.go`, `presentation/router.go` — adicionar módulo global de Webhooks (`/api/v1/admin/webhooks*`)
- `services/auth/internal/application/auth_service.go`, `presentation/handlers.go`, `cmd/main.go` — enforçar `LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED`, `LLDAP_ENABLED` (HTTP `403` quando desabilitado) e `DEFAULT_WORKSPACE_MAX_DOCUMENTS`
- `services/gateway/internal/presentation/router.go` e `cmd/main.go` — expor `GET /api/v1/config/public` sem autenticação
- `services/ingestion-workers/src/config.py` e `src/main.py` — configurar e iniciar `webhooks_worker` e `url_recapture` junto aos workers existentes
- `docker-compose.yml` e `docker-compose.prod.yml` — adicionar variáveis White-Label, `SSRF_ALLOWLIST`, `WEBHOOK_SECRET_ENCRYPTION_KEY`, `TRASH_RETENTION_DAYS`
- `web/src/main.ts`, `login-view.ts`, `backoffice-view.ts`, `credentials-modal.ts`, `admin-panel-modal.ts`, `api-client.ts`, `models.ts`, `styles.css` — integrar White-Label, aba Webhooks em Integrações e Painel Admin, e controle de Recaptura Periódica no cabeçalho de documentos com `source_url`

---

## 5. Contratos Técnicos & Schemas

### 5.1 Webhooks por Workspace (`services/core`)

#### `GET /api/v1/workspaces/{workspaceID}/webhooks`
- **Resposta `200 OK`:**
```json
{
  "webhooks": [
    {
      "id": "uuid",
      "workspace_id": "uuid",
      "name": "Automação n8n",
      "target_url": "https://hooks.exemplo.com/osknow",
      "secret_prefix": "whsec_a1b2c3",
      "events": ["document.created", "document.versioned"],
      "custom_headers": { "X-Env": "prod" },
      "is_active": true,
      "created_at": "2026-12-24T12:00:00Z"
    }
  ]
}
```

#### `POST /api/v1/workspaces/{workspaceID}/webhooks`
- **Payload:**
```json
{
  "name": "Automação n8n",
  "target_url": "https://hooks.exemplo.com/osknow",
  "events": ["document.created", "document.versioned"],
  "custom_headers": { "X-Env": "prod" },
  "secret": ""
}
```
*(Se `secret` vazio, o backend gera `whsec_` + 32 bytes `crypto/rand` hex).*
- **Validações:** `target_url` passa por anti-SSRF; `events` subconjunto não vazio da lista permitida; workspace `active`.
- **Status Codes:** `201 Created` (retorna `webhook` + `secret` em texto claro uma única vez), `400 Bad Request`, `403 Forbidden` (workspace suspenso ou URL bloqueada por anti-SSRF).

#### `PATCH /api/v1/workspaces/{workspaceID}/webhooks/{webhookID}`
- **Payload:** Campos opcionais `name`, `target_url` (revalidado por anti-SSRF), `events`, `custom_headers`, `is_active`, `rotate_secret` (`bool`).
- **Status Codes:** `200 OK`, `400 Bad Request`, `403 Forbidden`, `404 Not Found`.

#### `DELETE /api/v1/workspaces/{workspaceID}/webhooks/{webhookID}`
- **Status Codes:** `204 No Content`, `403 Forbidden`, `404 Not Found`.

#### `POST /api/v1/workspaces/{workspaceID}/webhooks/{webhookID}/test`
- **Ação:** Revalida anti-SSRF com DNS pinning, envia evento sintético `webhook.test` assinado com `X-OSKnow-Signature-256`, grava em `webhook_deliveries` e retorna o resultado imediato.
- **Resposta `200 OK`:**
```json
{
  "delivery": {
    "id": "uuid",
    "event_type": "webhook.test",
    "status_code": 200,
    "attempt": 1,
    "duration_ms": 84,
    "error_message": "",
    "delivered_at": "2026-12-24T12:15:00Z"
  }
}
```

#### `GET /api/v1/workspaces/{workspaceID}/webhooks/{webhookID}/deliveries?limit=50`
- **Resposta `200 OK`:** `{"deliveries": [...]}` ordenado por `delivered_at DESC`.

### 5.2 Visão Global Administrativa de Webhooks (`services/management-api`)
Protegidos por `RequirePlatformAdmin` (`platform_role = 'admin'`):
- `GET /api/v1/admin/webhooks?workspace_id=&active=` → lista webhooks de todos os workspaces com `workspace_name`.
- `PATCH /api/v1/admin/webhooks/{webhookID}` → ativa/desativa ou edita.
- `DELETE /api/v1/admin/webhooks/{webhookID}` → remove webhook globalmente.
- `GET /api/v1/admin/webhooks/{webhookID}/deliveries?limit=50` → consulta histórico de entregas.

### 5.3 Recaptura Periódica de URLs (`services/core`)

#### `GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/recapture-schedule`
- **Resposta `200 OK`:** `{"schedule": null}` ou objeto com `id`, `source_url`, `interval_unit`, `last_content_hash`, `last_status`, `last_error`, `last_run_at`, `next_run_at`, `is_active`.

#### `PUT /api/v1/workspaces/{workspaceID}/documents/{documentID}/recapture-schedule`
- **Payload:**
```json
{
  "interval_unit": "daily",
  "is_active": true
}
```
- **Validações:** Documento deve possuir `source_url` não vazio (senão `400 Bad Request`); `source_url` validada por anti-SSRF (`403` se bloqueada); `interval_unit IN ('daily', 'weekly', 'monthly')`; workspace `active`.
- **Status Codes:** `200 OK`, `400 Bad Request`, `403 Forbidden`, `404 Not Found`.

#### `DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/recapture-schedule`
- **Status Codes:** `204 No Content`, `404 Not Found`.

### 5.4 Configuração Pública White-Label (`services/gateway`)

#### `GET /api/v1/config/public`
- **Autenticação:** Pública (sem cookie de sessão).
- **Cabeçalhos:** `Cache-Control: public, max-age=30`.
- **Resposta `200 OK` (whitelist estrita — zero segredos):**
```json
{
  "app_name": "OSKnow",
  "app_tagline": "Open Source Knowledge Platform",
  "logo_light_url": "",
  "logo_dark_url": "",
  "favicon_url": "/favicon.svg",
  "support_url": "",
  "corporate_auth_label": "Acesso Corporativo (LLDAP)",
  "auth": {
    "local_enabled": true,
    "local_registration_enabled": true,
    "google_enabled": false,
    "lldap_enabled": true
  },
  "defaults": {
    "workspace_max_documents": 100,
    "theme": "light",
    "locale": "pt-BR"
  },
  "retention": {
    "trash_days": 30,
    "audit_days": 90
  }
}
```

---

## 6. Critérios de Aceite (Given-When-Then)

1. **Proteção anti-SSRF no cadastro e no disparo:**
   - **Given** `SSRF_ALLOWLIST` vazia,
   - **When** um usuário tenta cadastrar webhook ou testar URL apontando para `http://169.254.169.254/latest/meta-data` ou `http://127.0.0.1:8080`,
   - **Then** o backend rejeita imediatamente com `403 Forbidden` (erro anti-SSRF) e nenhuma requisição TCP é aberta ao destino.
2. **Assinatura HMAC-SHA256 e Retries RabbitMQ:**
   - **Given** um webhook ativo inscrito em `document.created`,
   - **When** um documento é criado e o receptor responde `500` na primeira tentativa e `200` na segunda,
   - **Then** ambas as entregas incluem `X-OSKnow-Signature-256` válida sobre o corpo bruto, o worker reprocessa automaticamente com backoff e `webhook_deliveries` registra as tentativas `1` (`500`) e `2` (`200`).
3. **Recaptura periódica sem versões duplicadas:**
   - **Given** um documento com `source_url` e agendamento `daily` ativo,
   - **When** o worker executa com conteúdo inalterado (mesmo `SHA-256`) e depois com conteúdo alterado (novo `SHA-256`),
   - **Then** na primeira execução não cria nova versão (`last_status = 'unchanged'`), e na segunda cria `vN+1` e publica `document.versioned` em `osknow.webhooks.dispatch`.
4. **White-Label sem vazamento de segredos e flags de auth no backend:**
   - **Given** `APP_NAME="MinhaBase"`, `LOCAL_REGISTRATION_ENABLED=false` e `LLDAP_ENABLED=true`,
   - **When** o cliente chama `GET /api/v1/config/public` e tenta `POST /auth/register`,
   - **Then** `/config/public` retorna `app_name: "MinhaBase"` e `auth.local_registration_enabled: false` sem nenhum segredo no JSON, a tela de login oculta o cadastro local e `POST /auth/register` retorna `403 Forbidden`.

---

## 7. Quality Gates
- `go test ./...` em `services/` passando 100% (anti-SSRF com CIDRs privados/IPv6/metadata, HMAC-SHA256, `/config/public` zero segredos, flags de auth no `services/auth` e RBAC em `/api/v1/admin/webhooks`).
- `pytest` em `services/ingestion-workers` passando 100% (webhooks worker, retries, anti-SSRF Python, recaptura periódica com hash).
- `pnpm typecheck && pnpm lint && pnpm test && pnpm build` em `web/` passando 100%.
