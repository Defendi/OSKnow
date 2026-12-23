# Changelog

Todas as mudanças notáveis neste projeto serão documentadas neste arquivo.

O formato é baseado em [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/),
e este projeto adere ao [Versionamento Semântico](https://semver.org/lang/pt-BR/).

## [1.0.0] - 2026-12-23

### Added

#### Etapa 1 — Foundation (`Core Multi-Tenant`, `Auth/SSO`, `Backoffice Inicial` e `Management API`)
- Infraestrutura base em Docker Compose com PostgreSQL (`pgvector/pgvector:pg16`), rede isolada e microsserviços Go (`gateway`, `auth`, `core`, `management-api`).
- Migrações SQL iniciais para `users`, `oauth_identities`, `sessions`, `workspaces`, `workspace_members`, `invitations`, `collections`, `notebooks`, `permissions`, `documents`, `document_versions` e `tags`.
- Autenticação local com hash seguro de senha, mensagens genéricas de erro e throttling progressivo após 5 falhas em 15 minutos.
- Fluxo SSO Google (OAuth 2.0 / OIDC) com verificação obrigatória de `email_verified = true`, criação automática de Workspace pessoal no primeiro acesso e cookies `HttpOnly + Secure + SameSite=Lax`.
- Gestão multi-tenant de Workspaces, papéis (`Administrador`, `Membro`), convites com expiração de 7 dias, permissões granulares em Coleções/Cadernos (`Leitura`, `Leitura e Edição`) e versionamento imutável (`v1`, `v2`, ...) com controle otimista (`base_version`).
- Backoffice inicial em HTML5 + TypeScript e endpoint `/health` fail-closed consolidado na `management-api`.

#### Etapa 2 — Capture (`OSKnow Clipper`, `Library`, `Importação Assíncrona`)
- Extensão **OSKnow Clipper** (Manifest V3) para Chrome e Firefox com extração limpa via Readability + Turndown, sanitização XSS e fila offline resiliente em IndexedDB.
- Armazenamento imutável de arquivos originais (`OSKnow Library`) com abstração `StorageAdapter` (Filesystem e S3-compatible).
- Mensageria assíncrona via RabbitMQ (`osknow.ingestion.jobs`) com DLX/DLQ (`osknow.ingestion.dlq`), retries configuráveis e workers Python (`ingestion-workers`) para importação de `.enex`, `.pdf`, `.docx` e `.md`.

#### Etapa 3 — Knowledge (`OSKnow Search`, `Histórico de Versões` e `Tags`)
- Serviço `search-service` (Python/FastAPI) com busca híbrida unificando PostgreSQL Full-Text Search (`tsvector`/GIN) e busca vetorial `pgvector` (HNSW) com *Reciprocal Rank Fusion* (RRF).
- Adaptador plugável `EmbeddingProvider` (provedor determinístico local ou API externa configurável).
- Gestão de tags, comparação visual de versões e restauração não destrutiva de documentos no Backoffice.

#### Etapa 4 — Agents & Integrações (`API Keys`, `MCP Server` e `OpenAPI`)
- Geração, escopo granular (`read`, `write`, `search`), expiração e revogação imediata de **API Keys** com armazenamento em hash seguro.
- Endpoints REST v1 documentados via OpenAPI/Swagger e protegidos por `gateway`.
- Servidor **MCP (`mcp-server` / FastMCP)** expondo ferramentas de busca e gestão de conhecimento para agentes externos com isolamento estrito por `tenant_id`.

#### Etapa 5 — Maturity (`Auditoria`, `Quotas`, `Rate Limit`, `Observabilidade` e `Governança MIT`)
- Serviço `audit-service` (Go + RabbitMQ + PostgreSQL) para registro assíncrono imutável de eventos e negações de `humano`, `sistema` e `agente`, com consulta filtrada e retenção configurável.
- Controle de quotas multi-tenant por Workspace (alerta em 80%, bloqueio de escrita em 100%) e rate limiting isolado na borda (`gateway`) com resposta `429 Retry-After`.
- Observabilidade consolidada na `management-api`: `/health` agregado, `/metrics` (Prometheus/OpenMetrics), tracing OpenTelemetry e inspeção/reprocessamento de filas e DLQ RabbitMQ.
- Governança Open Source sob **Licença MIT** (`LICENSE`, `README.md`, `CONTRIBUTING.md`, `SECURITY.md`, `CHANGELOG.md`) e atualização da toolchain Go para `1.26` com zero vulnerabilidades conhecidas no `govulncheck`.
