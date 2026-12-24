# Changelog

Todas as mudanças notáveis neste projeto serão documentadas neste arquivo.

O formato é baseado em [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/),
e este projeto adere ao [Versionamento Semântico](https://semver.org/lang/pt-BR/).

## [1.0.5] - 2026-12-24

### Added

#### Gestão Administrativa de Importações, Download do Original e Polling (`OSK-60`, `OSK-62`, `OSK-63`)
- **Indicador e Download do Arquivo Original (`OSK-60`):**
  - Exposição do campo `has_original` nos contratos de documentos (`services/core` e `web/src/domain/models.ts`) e exibição de ação dedicada para download do arquivo original diretamente no Backoffice (`web/src/presentation/backoffice-view.ts`).
- **Polling Automático de Status de Importações (`OSK-62`):**
  - Acompanhamento automático de progresso e atualização de estado das importações em andamento no Backoffice (`web/src/presentation/backoffice-view.ts`), refletindo conclusões e falhas sem recarregar a página.
- **Modal Administrativo de Importações e Cancelamento (`OSK-63`):**
  - Migração `migrations/0010_admin_import_cancellation.sql`, operações de remoção no `StorageAdapter` (`services/shared/storage/filesystem.go` e `s3.go`) e endpoints internos/administrativos (`services/core` e `services/management-api`) para inspeção, filtragem e cancelamento de jobs de importação.
  - Novo modal **Importações** no Painel Administrativo (`web/src/presentation/admin-imports-modal.ts` e `admin-panel-modal.ts`) para monitoramento global e cancelamento controlado de importações.

### Fixed

#### Observabilidade RabbitMQ/5xx e Extração de PDF (`OSK-58`, `OSK-59`, `OSK-61`)
- **Contrato de vhost e DLQ do RabbitMQ (`OSK-58`):**
  - Corrigido o tratamento de *vhost* e contrato de inspeção/reprocessamento de filas e DLQ na `management-api` (`rabbitmq_client.go`, `ops_service.go`) e no modal de Operações (`web/src/presentation/ops-modal.ts`).
- **Contabilização de Erros HTTP 5xx na Observabilidade (`OSK-59`):**
  - Corrigida a instrumentação de métricas HTTP 5xx em `services/shared/metrics/metrics.go` e a agregação de taxas de erro na `management-api`.
- **Extração de Título e Texto em Arquivos PDF (`OSK-61`):**
  - Aprimorado o parser de PDF em `services/ingestion-workers/src/parsers/pdf.py` para extração mais fiel de título e conteúdo textual durante a ingestão de documentos.

## [1.0.4] - 2026-12-23

### Added

#### Etapa 7 — Editor Avançado, Produtividade, Portabilidade e Ecossistema (`OSK-53`, `OSK-54`, `OSK-55`, `OSK-56`)
- **Editor Avançado, Diff Visual, Templates e Drag & Drop (`OSK-53`):**
  - Barra de ferramentas Markdown (`editor-toolbar.ts`) com atalhos de formatação e modo **Split View** (edição + pré-visualização lado a lado).
  - Comparador visual de versões (`diff-view.ts`) destacando inclusões, remoções e linhas preservadas entre revisões imutáveis.
  - **Templates de Notas** isolados por Workspace (`note_templates`, modal `templates-modal.ts` e serviço `template_service.go`) para criação rápida de documentos padronizados.
  - Upload de anexos via **Drag & Drop** e botão na toolbar (`document_attachments`, `attachment_service.go`) com validação de *magic bytes* e armazenamento seguro.
- **Produtividade: Command Palette, Favoritos, Recentes, Lixeira e Backlinks (`OSK-54`):**
  - **Command Palette (`Ctrl+K` / `Cmd+K`)** (`command-palette-modal.ts`) unificando busca instantânea, navegação rápida e ações do Workspace.
  - **Favoritos** (`user_document_favorites`) e **Documentos Recentes** (`user_document_recents`) por usuário e Workspace.
  - **Lixeira com retenção de 30 dias** (`trash-modal.ts`, `TRASH_RETENTION_DAYS=30`) com restauração e expurgo definitivo controlado (`osknow.allow_hard_delete`).
  - **Backlinks bidirecionais (`[[Título]]`)** (`backlink_parser.go`, `document_links`, `backlinks-panel.ts`) extraídos automaticamente ao salvar notas.
- **Portabilidade, Exportação Multi-Escopo e Share Links Públicos (`OSK-55`):**
  - **Exportação multi-escopo** (`export-modal.ts`, `export_service.go`) para documento, caderno ou Workspace nos formatos **Markdown (.md)**, **ZIP**, **PDF** (`pdf_renderer.go`) e **OneNote** (`export_onenote.go`).
  - **Links públicos de compartilhamento (`/share/:token`)** (`document_share_links`, `share_service.go`, `share-modal.ts`, `public-share-view.ts`) em modo somente leitura com token armazenado em hash SHA-256, validade configurável e revogação imediata.
- **Webhooks Genéricos, Recaptura Periódica de URLs e White-Label (`OSK-56`):**
  - **Gestor de Webhooks genérico** (`webhooks`, `webhook_deliveries`, `webhook_service.go`, `webhooks_worker.py`, `webhooks-panel.ts`) com assinatura criptográfica **HMAC-SHA256**, cabeçalhos customizados, criptografia de segredo em repouso (`WEBHOOK_SECRET_ENCRYPTION_KEY`), proteção **anti-SSRF** (`ssrf.go` / `ssrf.py`) e histórico de entregas.
  - **Recaptura periódica de URLs** (`document_url_schedules`, `schedule_service.go`, `url_recapture.py`) com agendamento diário, semanal ou mensal e criação de nova versão apenas quando há alteração de conteúdo.
  - **White-Label e Flags de Autenticação (`GET /api/v1/config/public`)** (`public_config.go`, `public-config.ts`) expondo nome da aplicação, logos claro/escuro, favicon, rótulo corporativo, tema padrão e flags de autenticação sem expor segredos.

## [1.0.3] - 2026-12-23

### Added

#### Exibição da Versão na Tela de Login (`OSK-57`)
- **Versão dinâmica no rodapé do login (`web`):** injeção da versão da aplicação em tempo de build via Vite (`web/vite.config.ts`, `web/vitest.config.ts`, `web/src/vite-env.d.ts` e `web/package.json`) e exibição discreta no rodapé da tela de autenticação (`web/src/presentation/login-view.ts` e `web/src/presentation/styles.css`), acompanhada de cobertura em testes unitários (`web/tests/unit/login-view.test.ts`).

## [1.0.2] - 2026-12-23

### Added

#### Gestão de Vínculos de Usuários por Workspace (`OSK-52`)
- **API Core (`services/core`):** novo endpoint `POST /api/v1/workspaces/{workspaceID}/members` para vinculação direta de usuários a um Workspace com definição de papel (`Administrador` ou `Membro`), somando-se às operações existentes de listagem, alteração de papel e remoção de membros.
- **API Administrativa (`services/management-api`):** novo endpoint `GET /api/v1/admin/workspaces/{workspaceID}/members` protegido por RBAC global de Administrador da plataforma para consulta consolidada dos membros vinculados a qualquer Workspace.
- **Modal Editar Workspaces (`web`):** nova seção de gestão de **Vínculos de Usuários** no modal **Editar Workspaces**, permitindo listar membros, vincular novos usuários, ajustar papéis e remover vínculos diretamente pelo menu de contexto do usuário.
- **Painel Administrativo → Workspaces (`web`):** gestão integrada de **Vínculos de Usuários** por Workspace diretamente na aba **Workspaces** do painel administrativo, facilitando o controle de acesso a partir da visão de Workspaces globais.

## [1.0.1] - 2026-12-23

### Added

#### Etapa 6 — SSO Corporativo, Governança Administrativa e Menu de Contexto (`OSK-50`, `OSK-51`, `OSK-49`)
- **SSO Conta Corporativa via LLDAP (`OSK-50`):**
  - Integração nativa de autenticação corporativa via LLDAP (`POST /auth/lldap/login`) no serviço `auth`, com busca de DN, validação de credenciais por bind LDAP e criação automática de Workspace pessoal no primeiro acesso.
  - Sincronização de governança de grupo (`LLDAP_ADMIN_GROUP`, padrão `osknow_admin`) para atribuição automática e revogação do perfil Administrador global (`platform_role`) no login corporativo.
  - Provisionamento local opcional via Docker Compose (`lldap`) e script de bootstrap `scripts/lldap-init.sh` para testes e desenvolvimento.
  - Nova aba/opção **Conta Corporativa** na tela de login do Backoffice.
- **Perfil Administrador e Governança de Plataforma (`OSK-51`):**
  - Separação estrita entre papel de Workspace e papel global de plataforma (`platform_role = admin | user`), restringindo o acesso ao painel de **Observabilidade** e às rotas administrativas (`/api/v1/admin/*`) exclusivamente a Administradores da plataforma.
  - Gestão global de **Usuários** com ativação/suspensão de contas, alteração de papel global e gestão de vínculos de Workspaces.
  - Gestão global de **Workspaces** e **Cotas Dinâmicas**, ajustando o limite padrão de documentos por Workspace para **100 documentos** (`workspaces.max_documents` sincronizado com `workspace_quotas.documents_limit`), com edição em tempo real pelo Administrador.
  - Painel de **Conexões API/MCP** para auditoria e revogação centralizada de chaves e integrações ativas.
  - **Gráficos de Usabilidade** consolidados por período e Workspace via view analítica `v_workspace_usage_daily` (documentos criados, ingeridos, buscas, chamadas REST/MCP e usuários ativos).
- **Menu de Contexto do Usuário, Perfil, Workspaces e Wiki Integrada (`OSK-49`):**
  - Novo menu de contexto no rodapé da barra lateral esquerda com ações rápidas de **Editar Usuário**, **Editar Workspaces** e **Ajuda / Wiki**, preservando o botão **Sair** sempre visível e acessível.
  - Limpeza e simplificação do cabeçalho principal do Backoffice para reduzir ruído visual.
  - Modal **Editar Usuário** conectado aos novos endpoints `GET/PATCH /auth/me` (nome, e-mail de contato, cargo, avatar e biografia até 300 caracteres).
  - Modal **Editar Workspaces** para criar, renomear, descrever e gerenciar Workspaces diretamente pelo menu do usuário.
  - Modal **Ajuda / Wiki** embutido no Backoffice com guias práticos navegáveis de uso da plataforma.

### Fixed
- **Proxy local e limite de upload no Backoffice (`web/nginx.conf`):** configurado encaminhamento reverso de `/auth/`, `/api/` e `/health` para `gateway:8080` com resolução DNS dinâmica (`127.0.0.11`) e limite `client_max_body_size 25m` para importações de arquivos maiores sem erro `413 Request Entity Too Large`.
- **Usabilidade na aba Usuários do painel Admin:** reposicionado o painel de **Vínculos de Workspaces** para o topo da aba Usuários, eliminando rolagem excessiva ao gerenciar permissões de membros.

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
