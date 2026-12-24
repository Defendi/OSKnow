---
type: openspec
version: 1.0.0
id: SPEC-OSK-54-001
jira: "OSK-54"
prd_ref: "docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md"
trd_ref: "docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - command-palette
  - favorites
  - recents
  - trash
  - backlinks
  - productivity
---

# OpenSPEC: [OSK-54] — Command Palette (`Ctrl+K`), Favoritos, Recentes, Lixeira (30 dias) e Backlinks (`[[Título]]`)

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `PRD-008` (US05–US08), `TRD-007` e `ADR-0005`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-54`
- **PRD de Origem:** [`docs/prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md`](../prds/PRD-008-editor-produtividade-portabilidade-ecossistema.md) (US05, US06, US07, US08)
- **TRD da Etapa:** [`docs/trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md`](../trds/TRD-007-etapa-7-editor-produtividade-portabilidade-ecossistema.md)
- **ADRs Vinculadas:** [`ADR-0003`](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md), [`ADR-0004`](../decisions/0004-sso-lldap-rbac-plataforma-e-governanca.md), [`ADR-0005`](../decisions/0005-editor-produtividade-portabilidade-e-ecossistema-open-source.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** Falta navegação rápida por teclado, acesso direto a notas favoritas e recentes, recuperação de notas apagadas por engano e visualização automática de notas que referenciam a nota atual.
- **Solução Técnica:**
  1. **Command Palette (`web/`):** modal global acionado por `Ctrl+K` / `Cmd+K` (e botão discreto na interface), 100% operável por teclado (`↑`, `↓`, `Enter`, `Esc`), integrando busca global de notas, troca rápida de workspace, criação de nota, abertura de modais (respeitando `platform_role === 'admin'`) e alternância de tema.
  2. **Favoritos e Recentes (`services/core` + `web/`):** endpoints sobre `user_document_favorites` e `user_document_recents` (até 10 itens mais recentes), isolados por `(user_id, workspace_id)`, excluindo automaticamente notas na Lixeira.
  3. **Lixeira de 30 dias (`services/core` + `web/`):** listagem de documentos com `deleted_at IS NOT NULL`, restauração com validação de workspace `active` e cota (`QuotaChecker`), exclusão permanente segura usando `SET LOCAL osknow.allow_hard_delete = 'true'` dentro da transação e rotina periódica de expurgo para itens além de `TRASH_RETENTION_DAYS`.
  4. **Backlinks automáticos (`services/core` + `web/`):** extração determinística de `[[Título da Nota]]` (ignorando blocos de código) no salvamento de documentos, gravação em `document_links`, reconciliação automática ao criar novas notas e exibição no painel **Notas Relacionadas / Backlinks** na coluna direita.
- **Fora de Escopo:** Grafo visual 3D/WebGL; recuperação de notas após exclusão permanente ou expiração do prazo de retenção.

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (US05):** Abrir a Command Palette via `Ctrl+K` / `Cmd+K` em qualquer tela autenticada, filtrando em tempo real notas do workspace ativo, workspaces disponíveis, ações de criação, modais permitidos ao papel do usuário e alternância de tema.
- **RF-002 (US05):** Garantir navegação 100% por teclado (`↑`/`↓`/`Enter`/`Esc`), restaurando o foco anterior ao fechar e nunca exibindo **Observabilidade** ou **Painel Administrativo** para `platform_role !== 'admin'`.
- **RF-003 (US06):** Permitir fixar e desfixar qualquer documento ativo como favorito (`PUT`/`DELETE`) e registrar automaticamente o acesso ao abrir uma nota (`POST /recents` ou implícito no `GET /documents/{id}`), exibindo ambas as seções na sidebar isoladas por usuário e workspace.
- **RF-004 (US07):** Exibir na seção **Lixeira** da sidebar os documentos soft-deleted dentro da janela de retenção (`TRASH_RETENTION_DAYS`, padrão 30 dias), mostrando título, data da exclusão e dias restantes.
- **RF-005 (US07):** Ao restaurar item da Lixeira, validar `workspace.status == 'active'` e cota de documentos; se o caderno original foi removido, restaurar para o primeiro caderno disponível do workspace. Ao excluir permanentemente, exigir confirmação explícita e remover definitivamente documento, versões e anexos associados.
- **RF-006 (US08):** Extrair referências `[[Título da Nota]]` (case-insensitive, ignorando blocos ` ``` ` e `` `...` ``) ao criar/atualizar documento, persistir em `document_links` no mesmo workspace e expor `GET /documents/{id}/backlinks` para o painel da coluna direita; links internos clicáveis no preview navegam diretamente para a nota alvo ou exibem estilo visual pendente se não resolvida.

---

## 4. Arquivos a Criar e Editar

### Criar
- `services/core/internal/domain/productivity.go` — structs `FavoriteDocument`, `RecentDocument`, `TrashDocument`, `DocumentBacklink`, `OutgoingLink`
- `services/core/internal/infrastructure/postgres_productivity_repo.go` — queries para `user_document_favorites`, `user_document_recents`, Lixeira (`deleted_at`), hard-delete transacional com `SET LOCAL osknow.allow_hard_delete = 'true'` e `document_links`
- `services/core/internal/application/backlink_parser.go` — parser determinístico de `[[Título]]` / `[[Título|Alias]]` ignorando código cercado/inline
- `services/core/internal/application/productivity_service.go` — casos de uso de Favoritos, Recentes, Lixeira (listar, restaurar, hard-delete, expurgo periódico) e Backlinks
- `services/core/internal/presentation/productivity_handlers.go` — handlers HTTP
- `services/core/internal/application/productivity_service_test.go`
- `services/core/internal/application/backlink_parser_test.go`
- `web/src/presentation/command-palette.ts` — modal Command Palette (`Ctrl+K` / `Cmd+K`)
- `web/src/presentation/trash-modal.ts` — visualização/modal da Lixeira com Restaurar e Excluir Permanentemente
- `web/src/presentation/backlinks-panel.ts` — painel de Backlinks na coluna direita
- `web/tests/unit/productivity-palette-trash-backlinks.test.ts`

### Editar
- `services/core/internal/application/document_service.go` — acionar extração/reconciliação de `document_links` no `CreateDocument` e `UpdateDocument`, e registrar acesso em `user_document_recents` no `GetDocument`
- `services/core/internal/presentation/router.go` e `services/core/cmd/main.go` — registrar rotas de produtividade e iniciar ticker de expurgo da Lixeira (a cada 6h)
- `web/src/domain/markdown.ts` — renderizar `[[Título da Nota]]` como `<a class="wikilink" data-wikilink="...">` (resolvido ou pendente)
- `web/src/domain/models.ts` — schemas Zod para Favoritos, Recentes, Lixeira e Backlinks
- `web/src/infrastructure/api-client.ts` — métodos `listFavorites`, `addFavorite`, `removeFavorite`, `listRecents`, `listTrash`, `restoreTrashDocument`, `purgeTrashDocument`, `listBacklinks`
- `web/src/presentation/backoffice-view.ts` — atalho global `Ctrl+K`/`Cmd+K`, seções **Favoritos**, **Recentes** e **Lixeira** na sidebar, ícone de estrela no documento e painel de **Backlinks** na coluna direita
- `web/src/presentation/styles.css` — estilos para Command Palette, seções da sidebar, badges da Lixeira, wikilinks e painel de Backlinks

---

## 5. Contratos Técnicos & Schemas

### 5.1 Favoritos e Recentes

#### `GET /api/v1/workspaces/{workspaceID}/favorites`
- **Resposta `200 OK`:**
```json
{
  "favorites": [
    {
      "document_id": "uuid",
      "notebook_id": "uuid",
      "title": "Arquitetura OSKnow",
      "updated_at": "2026-12-24T12:00:00Z",
      "favorited_at": "2026-12-24T12:05:00Z"
    }
  ]
}
```
*(Filtra automaticamente `documents.deleted_at IS NULL` e `user_id = X-User-ID`).*

#### `PUT /api/v1/workspaces/{workspaceID}/documents/{documentID}/favorite`
- **Ação:** Idempotente (`ON CONFLICT DO NOTHING`).
- **Status Codes:** `204 No Content`, `403 Forbidden`, `404 Not Found`.

#### `DELETE /api/v1/workspaces/{workspaceID}/documents/{documentID}/favorite`
- **Status Codes:** `204 No Content`, `403 Forbidden`.

#### `GET /api/v1/workspaces/{workspaceID}/recents?limit=10`
- **Validação:** `limit` padrão `10`, máximo `20`.
- **Resposta `200 OK`:**
```json
{
  "recents": [
    {
      "document_id": "uuid",
      "notebook_id": "uuid",
      "title": "Guia Operacional",
      "accessed_at": "2026-12-24T12:10:00Z"
    }
  ]
}
```

### 5.2 Lixeira (Retenção 30 dias)

#### `GET /api/v1/workspaces/{workspaceID}/trash`
- **Resposta `200 OK`:**
```json
{
  "retention_days": 30,
  "items": [
    {
      "document_id": "uuid",
      "notebook_id": "uuid",
      "notebook_name": "Geral",
      "title": "Rascunho Antigo",
      "deleted_at": "2026-12-20T10:00:00Z",
      "expires_at": "2027-01-19T10:00:00Z",
      "days_remaining": 26
    }
  ]
}
```

#### `POST /api/v1/workspaces/{workspaceID}/trash/{documentID}/restore`
- **Regras:**
  - Valida permissão de escrita e `workspace.status == 'active'` (`403` se suspenso).
  - Valida cota de documentos (`409 Conflict` / `403 Forbidden` com mensagem clara se cota em 100%).
  - Zera `deleted_at = NULL`, reconcilia backlinks pendentes apontando para o título restaurado e republica indexação FTS/vetorial.
- **Status Codes:** `200 OK` (retorna `{"document": {...}}`), `403 Forbidden`, `404 Not Found`, `409 Conflict` (cota excedida).

#### `DELETE /api/v1/workspaces/{workspaceID}/trash/{documentID}`
- **Regras:** Exclusão permanente apenas de documentos já em `deleted_at IS NOT NULL` pertencentes ao `workspaceID`; executa `SET LOCAL osknow.allow_hard_delete = 'true'` na transação antes do `DELETE FROM documents`.
- **Status Codes:** `204 No Content`, `403 Forbidden`, `404 Not Found`.

### 5.3 Backlinks (`[[Título da Nota]]`)

#### `GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/backlinks`
- **Resposta `200 OK`:**
```json
{
  "document_id": "uuid",
  "backlinks": [
    {
      "source_document_id": "uuid",
      "source_notebook_id": "uuid",
      "source_title": "Índice do Projeto",
      "raw_target": "Arquitetura OSKnow",
      "snippet": "...conforme detalhado em [[Arquitetura OSKnow]] na seção 2...",
      "updated_at": "2026-12-24T12:00:00Z"
    }
  ],
  "outgoing": [
    {
      "target_document_id": "uuid-ou-null",
      "raw_target": "Runbook Deploy",
      "resolved": true
    }
  ]
}
```
- **Regras de resolução:** Somente documentos ativos (`deleted_at IS NULL`) do mesmo `workspace_id`.

---

## 6. Critérios de Aceite (Given-When-Then)

1. **Command Palette 100% por teclado e RBAC:**
   - **Given** um usuário comum (`platform_role = 'user'`) autenticado no Backoffice,
   - **When** ele pressiona `Ctrl+K`, digita `"admin"` e navega com `↑`/`↓`/`Esc`,
   - **Then** os itens **Observabilidade** e **Painel Administrativo** não aparecem, e `Esc` fecha a paleta devolvendo foco ao elemento anterior.
2. **Favoritos e Recentes isolados:**
   - **Given** a nota `N1` aberta e favoritada pelo Usuário A no `WS-1`,
   - **When** o Usuário A troca para `WS-2` ou move `N1` para a Lixeira,
   - **Then** `N1` não aparece em Favoritos nem em Recentes.
3. **Lixeira respeitando cota ao restaurar:**
   - **Given** um workspace com `max_documents = 2`, 2 documentos ativos e 1 documento na Lixeira,
   - **When** o usuário solicita `POST /trash/{id}/restore`,
   - **Then** o backend bloqueia a restauração informando cota excedida e mantém o item na Lixeira.
4. **Exclusão permanente da Lixeira preserva trigger de imutabilidade:**
   - **Given** um documento na Lixeira com 3 versões imutáveis,
   - **When** o usuário confirma `DELETE /trash/{id}`,
   - **Then** o documento e suas 3 versões são apagados definitivamente na transação autorizada, enquanto qualquer `UPDATE` ou `DELETE` direto em `document_versions` continua falhando.
5. **Backlinks automáticos:**
   - **Given** a nota `Nota A` salva com o texto `"Consulte [[Nota B]] e ignorar \`[[Nota C]]\`"`,
   - **When** o usuário abre `Nota B`,
   - **Then** o painel de Backlinks de `Nota B` lista `Nota A` com link clicável, e `Nota C` (dentro de inline code) não é registrada em `document_links`.

---

## 7. Quality Gates
- `go test ./...` em `services/` passando 100% (incluindo parser de backlinks, hard-delete da lixeira e cota na restauração).
- `pnpm typecheck && pnpm lint && pnpm test && pnpm build` em `web/` passando 100%.
