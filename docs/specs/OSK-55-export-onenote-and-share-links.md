---
type: openspec
version: 1.0.0
id: SPEC-OSK-55-001
jira: "OSK-55"
prd_ref: "docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md"
trd_ref: "docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - export
  - markdown
  - pdf
  - onenote
  - share-links
  - security
---

# OpenSPEC: [OSK-55] — Exportação Multi-Escopo (Markdown, PDF, OneNote) e Links Públicos Somente-Leitura (`/share/:token`)

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `PRD-008` (US09–US10), `TRD-007` e `ADR-0005`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-55`
- **PRD de Origem:** [`docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md`](../prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md) (US09, US10)
- **TRD da Etapa:** [`docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md`](../trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md)
- **ADRs Vinculadas:** [`ADR-0002`](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [`ADR-0003`](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md), [`ADR-0005`](../decisions/0005-editor-produtividade-portabilidade-e-ecossistema-open-source.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** Usuários precisam exportar notas individuais, seleções múltiplas, cadernos inteiros ou workspaces completos em formatos abertos (Markdown, PDF editorial) ou compatíveis com Microsoft OneNote, e compartilhar notas específicas via link somente-leitura com públicos externos sem expor o workspace.
- **Solução Técnica:**
  1. **Motor de Exportação (`services/core` + `web/`):** endpoint unificado `POST /api/v1/workspaces/{workspaceID}/exports` suportando escopos `document`, `selection`, `notebook`, `workspace` e formatos `markdown`, `pdf` e `onenote` (ZIP hierárquico `Caderno/Seção/Página.mht` + `.html` + `assets/` + `index.html`), excluindo itens da Lixeira e sanitizando nomes de arquivo.
  2. **Share Links (`services/core` + `services/gateway` + `web/`):** criação de links somente-leitura com token 256-bit (`crypto/rand`), persistência exclusiva do hash `SHA-256` em `document_share_links`, listagem e revogação imediata; rota pública `/share/:token` (sem autenticação) com `X-Robots-Tag: noindex, nofollow` e `<meta name="robots" content="noindex, nofollow">`, servindo apenas a nota sanitizada e seus anexos diretos.
- **Fora de Escopo:** Sincronização bidirecional via Microsoft Graph API; comentários públicos ou proteção por senha em `/share/:token`.

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (US09):** Suportar exportação nos 4 escopos: `document` (nota atual), `selection` (lista explícita `document_ids`), `notebook` (caderno inteiro) e `workspace` (todas as coleções/cadernos ativos do workspace).
- **RF-002 (US09):** Formato `markdown`: retornar `.md` direto para nota única sem anexos, ou `.zip` contendo `<Coleção>/<Caderno>/<Nota>.md` com frontmatter YAML e pasta `assets/` com anexos e links relativos funcionais.
- **RF-003 (US09):** Formato `pdf`: retornar documento PDF válido (`application/pdf`, `%PDF-1.4`) com tipografia editorial limpa (título, metadados, headings, parágrafos, listas, checklists, tabelas, blocos de código e numeração de página), sem elementos de UI; no Backoffice oferecer também impressão editorial (`@media print`).
- **RF-004 (US09):** Formato `onenote`: retornar `.zip` hierárquico compatível com Microsoft OneNote contendo `<Caderno>/<Seção>/<Página>.mht` (RFC 2557 com `meta name="ProgId" content="OneNote.File"` e imagens/anexos embutidos em base64), espelho `.html`, pasta `assets/` e `index.html` navegável na raiz.
- **RF-005 (US09):** Excluir itens na Lixeira (`deleted_at IS NOT NULL`), rejeitar exportação vazia com `400 Bad Request` e sanitizar caracteres inválidos de caminho (`/`, `\`, `:`, `*`, `?`, `"`, `<`, `>`, `|`, `..`).
- **RF-006 (US10):** Gerar token aleatório 256-bit (`base64.RawURLEncoding`), armazenar somente `SHA-256` em `document_share_links.token_hash`, exibir o URL público uma única vez na criação, listar links existentes e permitir revogação imediata.
- **RF-007 (US10):** Servir `/share/:token` e `/api/v1/public/share/:token` publicamente (sem sessão), retornando `404 Not Found` neutro se o token for inválido, revogado, expirado, se a nota estiver na Lixeira ou se o workspace estiver `suspended`. Incluir obrigatoriamente `X-Robots-Tag: noindex, nofollow`.

---

## 4. Arquivos a Criar e Editar

### Criar
- `services/core/internal/domain/portability.go` — structs `ExportRequest`, `ExportDocumentBundle`, `ShareLink`, `CreateShareLinkInput`, `PublicSharedDocument`
- `services/core/internal/infrastructure/export_markdown.go` — empacotador Markdown (`.md` / `.zip` com frontmatter YAML e `assets/`)
- `services/core/internal/infrastructure/export_onenote.go` — empacotador OneNote (`.zip` com `.mht` RFC 2557, `.html`, `assets/` e `index.html`)
- `services/core/internal/infrastructure/pdf_renderer.go` — gerador PDF 1.4 editorial leve em Go puro
- `services/core/internal/infrastructure/postgres_share_repo.go` — repositório `document_share_links` e consultas de exportação
- `services/core/internal/application/export_service.go` — orquestração dos 4 escopos × 3 formatos
- `services/core/internal/application/share_service.go` — geração de token 256-bit, hash SHA-256, validação pública e revogação
- `services/core/internal/presentation/portability_handlers.go` — handlers HTTP de exportação e share links (autenticados e públicos)
- `services/core/internal/application/export_service_test.go`
- `services/core/internal/application/share_service_test.go`
- `web/src/presentation/export-modal.ts` — diálogo de exportação (escopo + formato + progresso + múltipla seleção)
- `web/src/presentation/share-modal.ts` — diálogo de criação, cópia, listagem e revogação de links públicos
- `web/src/presentation/share-view.ts` — página pública limpa `/share/:token` com `noindex, nofollow` e alternância de tema
- `web/tests/unit/export-and-share.test.ts`

### Editar
- `services/core/internal/presentation/router.go` e `services/core/cmd/main.go` — registrar `/api/v1/workspaces/{workspaceID}/exports`, `/api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links*` e rotas públicas `/api/v1/public/share/{token}*` (fora de `RequireUserContext`)
- `services/gateway/internal/presentation/router.go` — liberar `/share/*` em `isPublicBackofficePath` (adicionando header `X-Robots-Tag: noindex, nofollow`) e rotear `/api/v1/public/share/*` para `core` sem exigir sessão
- `web/src/main.ts` — detectar rota `/share/:token` antes do fluxo de sessão e renderizar `share-view.ts`
- `web/src/domain/models.ts` — schemas Zod para `ShareLink`, `PublicSharedDocument`
- `web/src/infrastructure/api-client.ts` — métodos `exportDocuments`, `listShareLinks`, `createShareLink`, `revokeShareLink`, `getPublicSharedDocument`
- `web/src/presentation/backoffice-view.ts` — checkboxes de múltipla seleção na lista de notas, botão **Exportar** e botão **Compartilhar**
- `web/src/presentation/styles.css` — estilos de `export-modal`, `share-modal`, `share-view` e `@media print`

---

## 5. Contratos Técnicos & Schemas

### 5.1 Exportação Multi-Escopo

#### `POST /api/v1/workspaces/{workspaceID}/exports`
- **Autenticação:** Sessão humana ou API Key (`read`).
- **Payload de Requisição:**
```json
{
  "scope": "document",
  "format": "onenote",
  "document_id": "uuid",
  "document_ids": [],
  "notebook_id": ""
}
```
- **Valores aceitos:**
  - `scope`: `"document"` (requer `document_id`), `"selection"` (requer `document_ids` com `1..500` UUIDs), `"notebook"` (requer `notebook_id`), `"workspace"`.
  - `format`: `"markdown"`, `"pdf"`, `"onenote"`.
- **Respostas:**
  - `200 OK`: stream binário com:
    - `Content-Type`: `text/markdown; charset=utf-8` (nota única Markdown sem anexos), `application/pdf` (PDF) ou `application/zip` (Markdown multi/com anexos e OneNote).
    - `Content-Disposition: attachment; filename="<nome-sanitizado>.<ext>"`.
    - `X-Content-Type-Options: nosniff`.
  - `400 Bad Request`: escopo inválido, seleção vazia ou nenhum documento ativo encontrado.
  - `403 Forbidden`: sem permissão de leitura ou documento de outro workspace.

### 5.2 Share Links (Autenticado)

#### `GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links`
- **Resposta `200 OK`:**
```json
{
  "share_links": [
    {
      "id": "uuid",
      "document_id": "uuid",
      "label": "Revisão cliente",
      "expires_at": "2027-01-01T00:00:00Z",
      "revoked_at": null,
      "is_active": true,
      "created_at": "2026-12-24T12:00:00Z",
      "last_accessed_at": "2026-12-24T12:30:00Z"
    }
  ]
}
```
*(Nunca retorna `token` ou `token_hash`).*

#### `POST /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links`
- **Payload:**
```json
{
  "label": "Revisão cliente",
  "expires_in_hours": 168
}
```
*(Aceita alternativamente `expires_at` ISO-8601 no futuro, ou ambos omitidos para sem expiração).*
- **Validações:** Workspace deve estar `active`; documento não pode estar na Lixeira.
- **Resposta `201 Created`:**
```json
{
  "share_link": {
    "id": "uuid",
    "document_id": "uuid",
    "label": "Revisão cliente",
    "expires_at": "2026-12-31T12:00:00Z",
    "is_active": true,
    "created_at": "2026-12-24T12:00:00Z"
  },
  "token": "43-chars-base64url-256bit",
  "share_url": "/share/43-chars-base64url-256bit"
}
```

#### `DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/share-links/{linkID}`
- **Ação:** Define `revoked_at = now()` imediatamente.
- **Status Codes:** `204 No Content`, `403 Forbidden`, `404 Not Found`.

### 5.3 Visualização Pública Somente-Leitura (Sem Autenticação)

#### `GET /api/v1/public/share/{token}`
- **Cabeçalhos obrigatórios:** `X-Robots-Tag: noindex, nofollow`, `Cache-Control: no-store`.
- **Resposta `200 OK`:**
```json
{
  "document": {
    "title": "Especificação Pública",
    "content": "# Introdução\n...",
    "updated_at": "2026-12-24T12:00:00Z",
    "attachments": [
      {
        "id": "uuid",
        "filename": "diagrama.png",
        "content_type": "image/png",
        "url": "/api/v1/public/share/{token}/attachments/{id}"
      }
    ]
  }
}
```
*(Não expõe `workspace_id`, `notebook_id`, `author_user_id` nem outras notas).*
- **Status Codes:** `200 OK`, `404 Not Found` (token inválido, expirado, revogado, nota deletada ou workspace suspenso).

#### `GET /api/v1/public/share/{token}/attachments/{attachmentID}`
- **Regras:** Valida o token ativo e exige que `attachmentID` pertença exatamente ao `document_id` daquele share link.
- **Cabeçalhos:** `X-Robots-Tag: noindex, nofollow`, `X-Content-Type-Options: nosniff`.
- **Status Codes:** `200 OK`, `404 Not Found`.

---

## 6. Critérios de Aceite (Given-When-Then)

1. **Exportação OneNote hierárquica:**
   - **Given** um workspace com Coleção `"Engenharia"`, Caderno `"Runbooks"` e 2 notas ativas (uma com anexo PNG) + 1 nota na Lixeira,
   - **When** o usuário solicita exportação com `scope: "workspace"` e `format: "onenote"`,
   - **Then** o `.zip` retornado contém `index.html`, `Engenharia/Runbooks/<Nota>.mht` (com `ProgId=OneNote.File` e imagem base64), `.html`, `assets/` e não inclui a nota da Lixeira.
2. **Exportação PDF editorial válido:**
   - **Given** uma nota contendo títulos, tabela e bloco de código,
   - **When** o usuário exporta com `format: "pdf"`,
   - **Then** o backend retorna `200 OK` com `Content-Type: application/pdf` e payload iniciando em `%PDF-1.4`.
3. **Exportação Markdown preservando frontmatter:**
   - **Given** uma nota ativa com tags e título contendo `/` e `:`,
   - **When** o usuário exporta em Markdown,
   - **Then** o nome de arquivo é sanitizado sem separadores de caminho e o frontmatter YAML preserva o título original e tags.
4. **Share Link com hash SHA-256 e `noindex, nofollow`:**
   - **Given** um link público criado para uma nota ativa,
   - **When** o registro é inspecionado no banco e o URL `/share/:token` é aberto sem cookie de sessão,
   - **Then** o banco contém apenas o `SHA-256` do token (nunca o token claro), a resposta inclui `X-Robots-Tag: noindex, nofollow`, e a página renderiza apenas a nota sanitizada sem sidebar.
5. **Revogação imediata e proteção de workspace suspenso:**
   - **Given** um link público anteriormente válido,
   - **When** o link é revogado (ou a nota é enviada à Lixeira, ou o workspace é suspenso),
   - **Then** o acesso subsequente a `GET /api/v1/public/share/{token}` retorna `404 Not Found` neutro.

---

## 7. Quality Gates
- `go test ./...` em `services/` passando 100% (validando ZIP Markdown, ZIP OneNote, header `%PDF-1.4`, sanitização de paths, SHA-256, expiração e revogação).
- `pnpm typecheck && pnpm lint && pnpm test && pnpm build` em `web/` passando 100%.
