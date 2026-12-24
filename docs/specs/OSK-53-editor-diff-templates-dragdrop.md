---
type: openspec
version: 1.0.0
id: SPEC-OSK-53-001
jira: "OSK-53"
prd_ref: "docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md"
trd_ref: "docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - editor
  - diff
  - templates
  - drag-and-drop
  - markdown
  - xss
---

# OpenSPEC: [OSK-53] — Comparador Visual de Versões (Diff), Templates, Toolbar + Split View e Drag & Drop de Anexos

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `PRD-008` (US01–US04), `TRD-007` e `ADR-0005`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-53`
- **PRD de Origem:** [`docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md`](../prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md) (US01, US02, US03, US04)
- **TRD da Etapa:** [`docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md`](../trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md)
- **ADRs Vinculadas:** [`ADR-0001`](../decisions/0001-stack-microsservicos-e-backoffice.md), [`ADR-0002`](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [`ADR-0005`](../decisions/0005-editor-produtividade-portabilidade-e-ecossistema-open-source.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** O editor atual é uma caixa de texto Markdown pura sem toolbar visual, sem pré-visualização lado a lado, sem comparador visual entre versões no Backoffice, sem templates reutilizáveis e sem suporte a arrastar e soltar imagens/arquivos.
- **Solução Técnica:**
  1. **Migração única da Etapa 7 (`migrations/0009_editor_productivity_portability_ecosystem.sql`):** aplicada nesta entrega com `note_templates` e `document_attachments` (além das demais tabelas idempotentes da Etapa 7).
  2. **Diff de Versões (`services/core` + `web/`):** enriquecer `GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/diff` com metadados das versões e guarda de complexidade LCS; adicionar componente visual no Backoffice com alternância **Unificado (inline)** e **Lado a Lado (split)**, colapso de trechos inalterados e prefixos `+`/`-`.
  3. **Templates (`services/core` + `web/`):** 4 templates embutidos imutáveis (**Ata de Reunião**, **Runbook**, **Procedimento Operacional**, **Especificação Técnica**) + CRUD de templates personalizados em `note_templates` isolados por `workspace_id`.
  4. **Toolbar Visual + Split View Sanitizado (`web/`):** parser/sanitizador Markdown→HTML em TypeScript puro (`web/src/domain/markdown.ts`) com whitelist fechada contra XSS, toolbar de 1 clique e alternância **Editar | Dividido | Leitura**.
  5. **Drag & Drop de Anexos (`services/core` + `web/`):** upload autenticado reaproveitando `storage.StorageAdapter`, validando magic bytes (`PNG`, `JPEG`, `WebP`, `PDF`), tamanho máximo (`MAX_ATTACHMENT_BYTES`), status do workspace e cota, inserindo Markdown de imagem ou link na posição do cursor.
- **Fora de Escopo:** Edição colaborativa em tempo real (CRDT/multi-cursor); editor WYSIWYG pesado baseado em ProseMirror/TipTap.

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (US01):** Permitir selecionar quaisquer duas versões `from` e `to` no histórico de um documento e visualizar o Diff em modo **Unificado** ou **Lado a Lado**, exibindo metadados das versões (número, data/hora, origem), destaque verde/vermelho com prefixos `+` e `-`, e colapso de blocos inalterados (> 6 linhas).
- **RF-002 (US01):** Quando o documento possuir apenas 1 versão, desabilitar o comparador exibindo aviso; quando `from` e `to` forem textualmente idênticas, exibir estado "Nenhuma diferença textual encontrada entre as versões selecionadas".
- **RF-003 (US02):** Expor os 4 templates embutidos (**Ata de Reunião**, **Runbook**, **Procedimento Operacional**, **Especificação Técnica**) em todos os workspaces, sem permitir exclusão ou sobrescrita.
- **RF-004 (US02):** Permitir criar, listar e excluir templates personalizados por `workspace_id`, rejeitando nome vazio ou duplicado (case-insensitive) no mesmo workspace e bloqueando escrita quando o workspace estiver `suspended`.
- **RF-005 (US03):** Fornecer toolbar visual com 1 clique para `H1`, `H2`, `H3`, **Negrito**, *Itálico*, Lista, **Checklist** (`- [ ]`), **Código**, **Callout**, **Link**, **Tabela** e botão de upload de anexo, operando sobre texto selecionado ou na posição do cursor.
- **RF-006 (US03):** Fornecer seletor de modo do editor (**Editar**, **Dividido**, **Leitura**) com preview sanitizado em tempo real removendo `<script>`, `<iframe>`, `<svg>`, atributos `on*` e URIs `javascript:`/`data:text/html`.
- **RF-007 (US04):** Permitir arrastar e soltar (ou colar/selecionar) arquivos `PNG`, `JPEG`, `WebP` e `PDF` no editor, validando magic bytes no backend, limite de tamanho, status `active` e cota, inserindo `![nome](/api/v1/workspaces/{ws}/documents/{doc}/attachments/{id})` para imagens ou `[nome](/api/v1/workspaces/{ws}/documents/{doc}/attachments/{id})` para PDFs.

---

## 4. Arquivos a Criar e Editar

### Criar
- `migrations/0009_editor_productivity_portability_ecosystem.sql` — schema completo e idempotente da Etapa 7 (conforme `TRD-007`)
- `services/core/internal/domain/template.go` — structs `NoteTemplate`, `CreateTemplateParams`, `DocumentAttachment`, `AttachmentUploadInput`
- `services/core/internal/infrastructure/postgres_template_repo.go` — repositório `note_templates` e `document_attachments`
- `services/core/internal/infrastructure/magic_bytes.go` — validação de magic bytes (`PNG`, `JPEG`, `WebP`, `PDF`)
- `services/core/internal/application/template_service.go` — catálogo dos 4 templates embutidos + CRUD de templates personalizados
- `services/core/internal/application/attachment_service.go` — validação de workspace ativo/cota/magic bytes/tamanho + `StorageAdapter`
- `services/core/internal/presentation/template_handlers.go` — handlers HTTP de templates e anexos
- `services/core/internal/application/template_service_test.go`
- `services/core/internal/application/attachment_service_test.go`
- `web/src/domain/markdown.ts` — parser Markdown→HTML e sanitizador estrito contra XSS (TypeScript puro)
- `web/src/presentation/diff-view.ts` — componente comparador visual de versões (Unificado / Lado a Lado + colapso)
- `web/src/presentation/editor-toolbar.ts` — toolbar visual + seletor Editar/Dividido/Leitura + handler Drag & Drop / paste
- `web/src/presentation/templates-modal.ts` — modal para escolher template ao criar nota e salvar/gerenciar templates
- `web/tests/unit/editor-diff-templates.test.ts` — testes unitários Vitest (XSS, toolbar, diff unificado/split, templates, drag & drop)

### Editar
- `services/core/internal/domain/library.go` — estender `DocumentDiffResult` com `FromCreatedAt`, `ToCreatedAt`, `FromOrigin`, `ToOrigin`, `FromAuthorUserID`, `ToAuthorUserID`
- `services/core/internal/application/library_service.go` — popular metadados no `DiffDocumentVersions` e adicionar guarda de complexidade LCS para documentos grandes
- `services/core/internal/presentation/router.go` e `services/core/cmd/main.go` — registrar rotas de templates e anexos
- `web/src/domain/models.ts` — schemas Zod para `NoteTemplate`, `DocumentAttachment` e `DocumentDiffResult` atualizado
- `web/src/infrastructure/api-client.ts` — métodos `listTemplates`, `createTemplate`, `deleteTemplate`, `uploadDocumentAttachment`, `diffDocumentVersions`
- `web/src/presentation/backoffice-view.ts` — integrar toolbar, modos Editar/Dividido/Leitura, Drag & Drop, modal de templates e botão Comparar Versões
- `web/src/presentation/styles.css` — estilos claro/escuro para toolbar, split view, diff unificado/lado a lado, callouts e dropzone

---

## 5. Contratos Técnicos & Schemas

### 5.1 `GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/versions/diff?from={A}&to={B}`
- **Autenticação:** Sessão humana ou API Key (`read`).
- **Status Codes:** `200 OK`, `400 Bad Request` (`from`/`to` inválidos), `403 Forbidden`, `404 Not Found`.
- **Resposta `200 OK`:**
```json
{
  "document_id": "uuid",
  "from_version": 1,
  "to_version": 2,
  "from_title": "Runbook Deploy",
  "to_title": "Runbook Deploy v2",
  "title_changed": true,
  "from_created_at": "2026-12-24T10:00:00Z",
  "to_created_at": "2026-12-24T11:30:00Z",
  "from_origin": "manual",
  "to_origin": "clipper",
  "from_author_user_id": "uuid",
  "to_author_user_id": "uuid",
  "summary": { "added": 4, "removed": 2, "unchanged": 18 },
  "lines": [
    { "type": "context", "line_number_from": 1, "line_number_to": 1, "content": "# Título" },
    { "type": "removed", "line_number_from": 2, "content": "Passo antigo" },
    { "type": "added", "line_number_to": 2, "content": "Passo atualizado" }
  ]
}
```

### 5.2 Templates por Workspace

#### `GET /api/v1/workspaces/{workspaceID}/templates`
- **Resposta `200 OK`:**
```json
{
  "templates": [
    {
      "id": "builtin:ata-de-reuniao",
      "workspace_id": "",
      "name": "Ata de Reunião",
      "category": "reunioes",
      "description": "Estrutura padrão com pauta, decisões e próximos passos.",
      "content": "# Ata de Reunião — {{data}}\n\n## Participantes\n- \n\n## Pauta\n1. \n\n## Decisões\n- \n\n## Ações\n- [ ] Responsável — Prazo\n",
      "is_builtin": true,
      "created_at": "2026-01-01T00:00:00Z"
    }
  ]
}
```
*(Os 4 embutidos fixos: `builtin:ata-de-reuniao`, `builtin:runbook`, `builtin:procedimento-operacional`, `builtin:especificacao-tecnica`, seguidos dos registros personalizados de `note_templates` do workspace).*

#### `POST /api/v1/workspaces/{workspaceID}/templates`
- **Payload:**
```json
{
  "name": "Postmortem de Incidente",
  "category": "operacoes",
  "description": "Modelo padrão para análise de causa raiz.",
  "content": "# Postmortem\n\n## Resumo\n"
}
```
- **Validações:** `name` obrigatório (`1..120` chars), único (case-insensitive) no workspace; workspace deve estar `active`.
- **Status Codes:** `201 Created`, `400 Bad Request`, `403 Forbidden` (workspace suspenso), `409 Conflict` (nome duplicado).

#### `DELETE /api/v1/workspaces/{workspaceID}/templates/{templateID}`
- **Regras:** Rejeita tentativa de exclusão de ID `builtin:*` com `403 Forbidden`; bloqueia se workspace `suspended`.
- **Status Codes:** `204 No Content`, `403 Forbidden`, `404 Not Found`.

### 5.3 Anexos via Drag & Drop

#### `POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments`
- **Content-Type:** `multipart/form-data` (campo `file`).
- **Validações obrigatórias:**
  1. Permissão `Leitura e Edição` no caderno do documento e workspace `active`.
  2. Tamanho `1 <= size <= MAX_ATTACHMENT_BYTES` (padrão `10 MiB`); excedente retorna `413 Payload Too Large`.
  3. **Magic bytes** nos primeiros 512 bytes:
     - `image/png`: prefixo `89 50 4E 47 0D 0A 1A 0A`
     - `image/jpeg`: prefixo `FF D8 FF`
     - `image/webp`: `RIFF` (bytes 0..3) + `WEBP` (bytes 8..11)
     - `application/pdf`: prefixo `%PDF-`
     - Qualquer outro tipo (incluindo SVG, HTML, ELF/PE) → `415 Unsupported Media Type`.
  4. Grava via `storage.StorageAdapter.PutImmutable` e registra em `document_attachments`.
- **Resposta `201 Created`:**
```json
{
  "attachment": {
    "id": "uuid",
    "document_id": "uuid",
    "filename": "arquitetura.png",
    "content_type": "image/png",
    "size_bytes": 48120,
    "sha256": "hex64",
    "url": "/api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments/{id}",
    "is_image": true,
    "created_at": "2026-12-24T12:00:00Z"
  }
}
```

#### `GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/attachments/{attachmentID}`
- **Autenticação:** Sessão humana ou API Key (`read`) com acesso ao caderno do documento.
- **Cabeçalhos de resposta:** `Content-Type` validado no upload, `X-Content-Type-Options: nosniff`, `Content-Disposition: inline; filename="..."` (para imagens) ou `attachment; filename="..."` (para PDF), `Cache-Control: private, max-age=3600`.
- **Status Codes:** `200 OK`, `403 Forbidden`, `404 Not Found`.

---

## 6. Critérios de Aceite (Given-When-Then)

1. **Diff visual Unificado e Lado a Lado:**
   - **Given** um documento com versões `v1` e `v2` contendo linhas alteradas,
   - **When** o usuário abre o comparador selecionando `v1` vs `v2` e alterna entre Unificado e Lado a Lado,
   - **Then** o sistema exibe metadados de ambas as versões, destaca adições com `+` (verde) e remoções com `-` (vermelho) em ambos os modos nos temas claro e escuro.
2. **Isolamento de templates por workspace:**
   - **Given** dois workspaces distintos (`WS-A` e `WS-B`),
   - **When** um usuário cria o template `"Postmortem"` em `WS-A`,
   - **Then** `"Postmortem"` aparece junto aos 4 embutidos em `WS-A`, não aparece em `WS-B`, e tentativas de deletar um template embutido retornam `403`.
3. **Sanitização XSS no Split View e Leitura:**
   - **Given** uma nota contendo `<script>alert(1)</script><img src=x onerror=alert(2)>[x](javascript:alert(3))`,
   - **When** o usuário ativa o modo Dividido ou Leitura,
   - **Then** nenhum script, handler `onerror` ou link `javascript:` é inserido no DOM renderizado.
4. **Drag & Drop com validação de magic bytes:**
   - **Given** um arquivo com extensão `.png` cujo conteúdo binário começa com `MZ` ou `<svg onload=alert(1)>`,
   - **When** o usuário arrasta o arquivo para o editor,
   - **Then** o backend rejeita com HTTP `415 Unsupported Media Type`, não grava no storage e o texto não salvo no editor é preservado.
5. **Upload válido de imagem e PDF:**
   - **Given** uma imagem `PNG` válida dentro do limite de tamanho em workspace ativo,
   - **When** o usuário solta a imagem sobre o editor,
   - **Then** o backend retorna `201 Created`, o editor insere `![nome](url)` na posição do cursor e o preview exibe a imagem inline.

---

## 7. Quality Gates
- `go test ./...` em `services/` passando 100% (incluindo testes de magic bytes, templates e diff).
- `pnpm typecheck && pnpm lint && pnpm test && pnpm build` em `web/` passando 100%.
- Migração `0009_editor_productivity_portability_ecosystem.sql` aplicada duas vezes consecutivas sem erro (idempotência validada).
