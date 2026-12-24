# Release Notes — OSKnow v1.0.4

**Data de lançamento:** 2026-12-23  
**Versão anterior:** `v1.0.3`  
**Demandas contempladas:** `OSK-53`, `OSK-54`, `OSK-55`, `OSK-56`

---

## Visão Geral da Versão

A versão **v1.0.4** entrega a Etapa 7 do OSKnow, combinando melhorias substanciais de escrita, produtividade diária, portabilidade de dados e integração com ecossistemas externos.

Entre os destaques estão o editor Markdown com **Toolbar e Split View**, **Diff visual de versões**, **Templates de Notas**, **Drag & Drop de anexos**, **Command Palette (`Ctrl+K`)**, **Favoritos**, **Recentes**, **Lixeira de 30 dias**, **Backlinks (`[[Título]]`)**, **Exportação multi-escopo (Markdown, ZIP, PDF e OneNote)**, **Share Links públicos (`/share/:token`)**, **Gestor de Webhooks com HMAC-SHA256 e anti-SSRF**, **Recaptura periódica de URLs** e configuração **White-Label (`GET /api/v1/config/public`)**.

---

## Melhorias e Novas Funcionalidades

### Editor Avançado, Diff Visual, Templates e Drag & Drop (`OSK-53`)
- **Toolbar + Split View Markdown:** barra de formatação integrada ao editor com visualização lado a lado em tempo real (`editor-toolbar.ts`, `markdown.ts`).
- **Diff Visual de Versões:** comparação visual dedicada entre versões imutáveis de documentos (`diff-view.ts`).
- **Templates de Notas:** criação, listagem e aplicação de templates personalizados isolados por Workspace (`note_templates`, `template_service.go`, `templates-modal.ts`).
- **Drag & Drop de Anexos:** envio direto de arquivos e imagens arrastando para o editor (`document_attachments`, `attachment_service.go`) com validação de *magic bytes* (`magic_bytes.go`).

### Produtividade: Command Palette, Favoritos, Recentes, Lixeira e Backlinks (`OSK-54`)
- **Command Palette (`Ctrl+K` / `Cmd+K`):** paleta unificada para busca rápida, navegação entre documentos e execução de ações do Workspace (`command-palette-modal.ts`).
- **Favoritos e Recentes:** marcação de documentos favoritos (`user_document_favorites`) e histórico de acessos recentes (`user_document_recents`) por usuário e Workspace.
- **Lixeira de 30 Dias:** exclusão lógica com retenção configurável (`TRASH_RETENTION_DAYS=30`), restauração com um clique e expurgo definitivo controlado (`trash-modal.ts`, `productivity_service.go`).
- **Backlinks Bidirecionais (`[[Título]]`):** extração automática de referências wiki no salvamento de documentos (`backlink_parser.go`, `document_links`, `backlinks-panel.ts`).

### Portabilidade: Exportação Multi-Escopo e Share Links Públicos (`OSK-55`)
- **Exportação Multi-Escopo:** exportação de documento, caderno ou Workspace inteiro em **Markdown (.md)**, **ZIP**, **PDF** (`pdf_renderer.go`) e **OneNote** (`export_onenote.go`, `export_service.go`, `export-modal.ts`).
- **Links Públicos de Compartilhamento (`/share/:token`):** geração de URLs públicas somente leitura com expiração opcional, revogação imediata e armazenamento seguro do token por hash SHA-256 (`document_share_links`, `share_service.go`, `share-modal.ts`, `public-share-view.ts`).

### Ecossistema: Webhooks, Recaptura de URLs e White-Label (`OSK-56`)
- **Gestor de Webhooks Genérico:** cadastro de webhooks por Workspace com seleção de eventos, cabeçalhos customizados, assinatura **HMAC-SHA256**, fila assíncrona (`osknow.webhooks.dispatch`) e log de entregas (`webhooks`, `webhook_deliveries`, `webhook_service.go`, `webhooks_worker.py`, `webhooks-panel.ts`).
- **Recaptura Periódica de URLs:** agendamento diário, semanal ou mensal de páginas web vinculadas a documentos (`document_url_schedules`, `schedule_service.go`, `url_recapture.py`), gerando nova versão apenas quando o conteúdo muda.
- **White-Label e Flags de Autenticação (`GET /api/v1/config/public`):** personalização de marca (`APP_NAME`, `APP_TAGLINE`, logos claro/escuro, favicon, URL de suporte, rótulo corporativo) e controle de fluxos de autenticação (`LOCAL_AUTH_ENABLED`, `LOCAL_REGISTRATION_ENABLED`, `GOOGLE_AUTH_ENABLED`) sem exposição de segredos (`public_config.go`, `public-config.ts`).

---

## Correções Aplicadas (Bug Fixes)

- **Hard-delete controlado de versões na Lixeira:** ajuste idempotente no trigger `prevent_document_version_mutation` para manter a imutabilidade estrita de `document_versions` durante o uso normal, permitindo exclusão definitiva somente no expurgo autorizado da Lixeira (`osknow.allow_hard_delete = 'true'`).
- **Versão exibida no login:** atualizada a versão do Backoffice para **`OSKnow v1.0.4`** em `web/package.json` e nos testes unitários.

---

## Segurança e Governança

- **Proteção Anti-SSRF (`ssrf.go` / `ssrf.py`):** bloqueio de destinos privados, loopback, link-local e metadados de nuvem nas chamadas de Webhooks e na Recaptura Periódica de URLs, com suporte explícito a allowlist configurável (`SSRF_ALLOWLIST`, `WEBHOOK_ALLOWED_INTERNAL_HOSTS`).
- **Criptografia e Assinatura de Webhooks:** segredos de webhooks criptografados em repouso (`WEBHOOK_SECRET_ENCRYPTION_KEY`) e entregas assinadas via **HMAC-SHA256**.
- **Validação de Anexos por Magic Bytes:** verificação binária do tipo real dos arquivos enviados via Drag & Drop antes de gravar no storage.
- **Tokens Públicos em Hash SHA-256:** os tokens de `/share/:token` nunca são armazenados em texto puro no banco de dados.
- **Endpoint Público White-Label Livre de Segredos:** `GET /api/v1/config/public` retorna apenas metadados visuais e flags booleanas de autenticação.

---

## Guia de Atualização

### 1. Atualizar variáveis de ambiente (`.env`)

Adicione as novas variáveis opcionais de White-Label, Webhooks e Recaptura de URLs ao seu `.env` (consulte `.env.example` e `.env.prod.example`):

```env
# White-Label & Flags de Autenticação
APP_NAME=OSKnow
APP_TAGLINE=Open Source Knowledge Platform
APP_LOGO_LIGHT_URL=
APP_LOGO_DARK_URL=
APP_FAVICON_URL=/favicon.svg
APP_SUPPORT_URL=
CORPORATE_AUTH_LABEL=Conta Corporativa
LOCAL_AUTH_ENABLED=true
LOCAL_REGISTRATION_ENABLED=true
GOOGLE_AUTH_ENABLED=true
DEFAULT_WORKSPACE_MAX_DOCUMENTS=100
DEFAULT_THEME=light
DEFAULT_LOCALE=pt-BR
TRASH_RETENTION_DAYS=30

# Webhooks, Anti-SSRF e Recaptura Periódica
WEBHOOK_SECRET_ENCRYPTION_KEY=<chave_aleatoria_32_caracteres>
WEBHOOK_QUEUE_NAME=osknow.webhooks.dispatch
SSRF_ALLOWLIST=
WEBHOOK_ALLOWED_INTERNAL_HOSTS=
URL_RECAPTURE_POLL_SECONDS=60
```

### 2. Aplicar a migração de banco de dados

Execute a migração idempotente `migrations/0009_editor_productivity_portability_ecosystem.sql` antes de subir os novos containers:

```bash
psql "$DATABASE_URL" -f migrations/0009_editor_productivity_portability_ecosystem.sql
```

Principais objetos criados pela migração:
- Tabelas `document_attachments`, `note_templates`, `user_document_favorites`, `user_document_recents`, `document_links`, `document_share_links`, `webhooks`, `webhook_deliveries` e `document_url_schedules`.
- Índices de suporte para Lixeira (30 dias), backlinks, entregas de webhooks e agendamentos de recaptura.
- Atualização controlada da função `prevent_document_version_mutation()`.

### 3. Reconstruir e reiniciar os serviços

Em ambiente local (`docker-compose.yml`):

```bash
git pull origin main
docker compose build --pull
docker compose up -d
```

Em produção (`docker-compose.prod.yml`):

```bash
git pull origin main
docker compose -f docker-compose.prod.yml up -d --build
```

### 4. Validar operação pós-atualização

1. Confirme `OSKnow v1.0.4` no rodapé da tela de login e verifique `GET /api/v1/config/public`.
2. Teste o editor com Toolbar/Split View, Command Palette (`Ctrl+K`), Lixeira, Backlinks `[[Título]]`, Exportação (Markdown/ZIP/PDF/OneNote), Share Links e painel de Webhooks.
