---
type: openspec
version: 1.0.0
id: SPEC-OSK-60-001
jira: "OSK-60"
prd_ref: "N/A (Melhoria de Experiência e Consistência UI/Core)"
trd_ref: "docs/trd.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - enhancement
  - core
  - documents
  - ui
  - frontend
---

# OpenSPEC: [OSK-60] — Exibir Botão de Download do Arquivo Original Apenas Quando o Documento Possuir Arquivo Anexado

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Natureza da Demanda:** Melhoria UI/Core (`services/core` + `web`).

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-60`
- **TRD Global (Diretrizes e Stack):** [`docs/trd.md`](../trd.md)
- **Módulos Impactados:**
  - `services/core/internal/domain/document.go`
  - `services/core/internal/infrastructure/postgres_document_repo.go`
  - `services/core/internal/infrastructure/postgres_library_repo.go`
  - `services/core/internal/infrastructure/postgres_productivity_repo.go`
  - `web/src/domain/models.ts`
  - `web/src/presentation/backoffice-view.ts`

---

## 2. Visão Geral & Escopo

- **Problema Identificado:**
  Na visualização de documentos do Backoffice (`web/src/presentation/backoffice-view.ts`), os botões **Baixar Original** (barra superior do leitor de documento) e **Baixar Arquivo Original** (seção de metadados do inspetor lateral direito) eram renderizados incondicionalmente para todos os documentos — inclusive documentos criados manualmente no editor ou capturados sem arquivo binário vinculado em `import_jobs`. Ao clicar no botão nesses documentos, o usuário recebia erro `404 Not Found` do endpoint de download do arquivo original.

- **Solução Técnica:**
  1. Expor no modelo de domínio `Document` (`services/core/internal/domain/document.go`) o campo booleano `HasOriginal bool` serializado como `json:"has_original"` (sem `omitempty`, garantindo presença explícita de `true`/`false`).
  2. Popular `HasOriginal` nas consultas SQL de `services/core` utilizando a mesma regra de vínculo empregada por `GetDocumentOriginalInfo`:
     ```sql
     EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id)
     ```
     cobrindo `ListDocumentsByNotebook`, `GetDocument` e `UpdateDocumentVersion` em `postgres_document_repo.go`, bem como `MoveDocuments`, `RestoreDocumentVersion` (`postgres_library_repo.go`), `GetTrashedDocument` (`postgres_productivity_repo.go:154-180`) e `RestoreTrashedDocument` (`postgres_productivity_repo.go`) para preservar o flag em todas as respostas que retornam `Document`.
  3. Adicionar `has_original: z.boolean().optional()` em `DocumentSchema` (`web/src/domain/models.ts`), preservando retrocompatibilidade com payloads sem o campo.
  4. Condicionar a renderização dos botões **Baixar Original** (`buildDocumentReader`) e **Baixar Arquivo Original** (`buildInspector`) em `web/src/presentation/backoffice-view.ts` exclusivamente a `doc.has_original === true`.

- **Limites de Escopo:**
  - **Dentro:** campo `HasOriginal` (`has_original`) na struct `Document`, subquery `EXISTS` nas consultas SQL de `services/core`, atualização de `DocumentSchema`, renderização condicional dos dois botões em `backoffice-view.ts` e testes unitários/contrato.
  - **Fora:** alteração do endpoint `GET /api/v1/workspaces/{workspaceID}/documents/{documentID}/original`, alterações de schema/migrações SQL (a tabela `import_jobs` já possui `workspace_id` e `document_id`), ou controle de anexos inline (`document_attachments`).

---

## 3. Requisitos Funcionais (RF)

- **RF-001 (Propriedade `has_original` no Domínio e API Core):** Todo `Document` retornado pela API do `core` deve incluir o campo booleano `"has_original": true|false`.
- **RF-002 (Cálculo via `import_jobs`):** O valor de `has_original` deve ser `true` se e somente se existir ao menos um registro em `import_jobs` com `ij.workspace_id = d.workspace_id AND ij.document_id = d.id`; caso contrário, `false`.
- **RF-003 (Consistência em Operações de Documento):** O campo `has_original` deve permanecer consistente após leitura (`GET`), listagem (`LIST`), edição (`PUT`), movimentação (`POST /move`), restauração de versão (`POST /restore`), inspeção na lixeira (`GetTrashedDocument`) e restauração da lixeira (`POST /trash/{id}/restore`). Em documentos recém-criados manualmente (`POST /documents`), `has_original` é `false`.
- **RF-004 (Schema Frontend Retrocompatível):** `DocumentSchema` em `web/src/domain/models.ts` deve aceitar `has_original: z.boolean().optional()`.
- **RF-005 (Renderização Condicional na UI):** Em `web/src/presentation/backoffice-view.ts`, o botão **Baixar Original** (leitor do documento) e o botão **Baixar Arquivo Original** (inspetor de metadados) devem ser renderizados **apenas** quando `doc.has_original === true`. Quando `doc.has_original` for `false` ou `undefined`, nenhum dos dois botões deve existir no DOM.

---

## 4. Arquivos a Criar e Editar

### Editar
- `services/core/internal/domain/document.go` — adicionar `HasOriginal bool` (`json:"has_original"`) em `Document`.
- `services/core/internal/infrastructure/postgres_document_repo.go` — adicionar expressão `EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id)` em `ListDocumentsByNotebook`, `GetDocument` e `UpdateDocumentVersion` (em `CreateDocument`, `HasOriginal` é `false` por definição).
- `services/core/internal/infrastructure/postgres_library_repo.go` — popular `d.HasOriginal` via `EXISTS (...)` em `MoveDocuments` e `RestoreDocumentVersion`.
- `services/core/internal/infrastructure/postgres_productivity_repo.go` — popular `d.HasOriginal` via `EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id) AS has_original` em `GetTrashedDocument` (linhas 154–180) e via `EXISTS (...)` em `RestoreTrashedDocument`.
- `services/core/internal/presentation/document_handlers_test.go` — adicionar verificação de serialização JSON de `has_original` (`true` e `false`).
- `web/src/domain/models.ts` — adicionar `has_original: z.boolean().optional()` em `DocumentSchema`.
- `web/src/presentation/backoffice-view.ts` — condicionar a renderização de **Baixar Original** (`download-original-btn`, linha 2212) e **Baixar Arquivo Original** (linha 2547) a `if (doc.has_original === true)` (adicionando `data-testid="inspector-download-original-btn"` ao botão do inspetor).

### Criar (ou estender suíte existente)
- `web/tests/unit/document-original-download.test.ts` (ou adicionar casos na suíte unitária de documentos/backoffice) — testar renderização condicional dos botões para `has_original: true`, `has_original: false` e `has_original: undefined`.

---

## 5. Contratos Técnicos & Schemas

### 5.1 Payload JSON — `Document` (`services/core`)

```json
{
  "id": "uuid",
  "workspace_id": "uuid",
  "notebook_id": "uuid",
  "title": "Relatório Trimestral",
  "origin": "import",
  "categories": [],
  "tags": ["financeiro"],
  "current_version": 1,
  "content": "# Relatório...",
  "content_format": "markdown",
  "author_user_id": "uuid",
  "effective_access": "Leitura e Edição",
  "has_original": true,
  "created_at": "2026-12-24T10:00:00Z",
  "updated_at": "2026-12-24T10:00:00Z"
}
```

### 5.2 Expressão SQL Padrão (`services/core`)

Em consultas `SELECT ... FROM documents d`:
```sql
EXISTS (
    SELECT 1
    FROM import_jobs ij
    WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id
) AS has_original
```

Em operações `UPDATE documents ... RETURNING ...` (onde `d` não é alias ou em consulta dentro da transação):
```sql
EXISTS (
    SELECT 1
    FROM import_jobs ij
    WHERE ij.workspace_id = documents.workspace_id AND ij.document_id = documents.id
)
```

### 5.3 Schema Zod (`web/src/domain/models.ts`)

```ts
export const DocumentSchema = z.object({
  // ... campos existentes ...
  has_original: z.boolean().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
```

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário | Comportamento Esperado |
|:---|:---|
| Documento criado manualmente (sem registro em `import_jobs`) | API retorna `"has_original": false`; UI não renderiza **Baixar Original** nem **Baixar Arquivo Original**. |
| Documento importado que posteriormente recebe edições manuais (v2, v3...) | Registro em `import_jobs` permanece vinculado ao `document_id`; `UpdateDocumentVersion` e `GetDocument` continuam retornando `"has_original": true`. |
| Documento importado movido de caderno, consultado na lixeira ou restaurado de versão/lixeira | `MoveDocuments`, `RestoreDocumentVersion`, `GetTrashedDocument` e `RestoreTrashedDocument` retornam `"has_original": true`. |
| Payload legado/parcial no frontend sem o campo `has_original` | `DocumentSchema` aceita o objeto (`has_original` fica `undefined`); `doc.has_original === true` avalia como `false` (fail-safe: botões permanecem ocultos). |
| Isolamento multi-tenant (`workspace_id`) | Subquery filtra estritamente por `ij.workspace_id = d.workspace_id AND ij.document_id = d.id`, evitando vazamento entre workspaces. |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Documento sem arquivo original
- **Dado que** um documento foi criado manualmente e não possui registro correspondente em `import_jobs`
- **Quando** o usuário abre o documento no Backoffice
- **Então** o payload da API contém `"has_original": false` e os botões **Baixar Original** (`download-original-btn`) e **Baixar Arquivo Original** (`inspector-download-original-btn`) não são renderizados no DOM.

### Cenário 2: Documento com arquivo original
- **Dado que** um documento possui registro vinculado em `import_jobs` para o mesmo `workspace_id`
- **Quando** o usuário abre o documento no Backoffice
- **Então** o payload da API contém `"has_original": true`, ambos os botões **Baixar Original** e **Baixar Arquivo Original** são exibidos e acionam o download do arquivo original ao serem clicados.

### Cenário 3: Documento sem campo `has_original` no payload (retrocompatibilidade)
- **Dado que** um payload JSON de documento não contém a chave `has_original`
- **Quando** validado por `DocumentSchema` e renderizado no Backoffice
- **Então** o parsing ocorre sem erro e os botões de download do original permanecem ocultos.

### Cenário 4: Edição de documento importado preserva `has_original`
- **Dado que** um documento importado (`has_original: true`) tem seu conteúdo editado gerando nova versão
- **Quando** a atualização é salva via `PUT /api/v1/workspaces/{workspaceID}/documents/{documentID}`
- **Então** a resposta continua retornando `"has_original": true` e os botões permanecem visíveis.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs mapeados ao card `OSK-60`.
- [x] **Conformidade Técnica:** Alinhado à modelagem existente de `import_jobs` e `GetDocumentOriginalInfo`, sem necessidade de migração DDL.
- [x] **Segurança & Isolamento:** Subquery restringida por `workspace_id` e `document_id`.
- [x] **Hermetismo:** Testes unitários em Go e Vitest sem dependência de infraestrutura externa.
- [x] **Aprovação:** Pronto para implementação conforme plano `docs/execution/OSK-60-plan.md`.
