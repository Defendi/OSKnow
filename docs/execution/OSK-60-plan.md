# Plano de Implementação: [OSK-60] — Exibir Botão de Download do Arquivo Original Apenas Quando o Documento Possuir Arquivo Anexado

## 1. Metadados e Rastreabilidade
- **Jira Issue:** `OSK-60`
- **OpenSPEC Relacionado:** [`docs/specs/OSK-60-document-has-original-flag.md`](../specs/OSK-60-document-has-original-flag.md)
- **TRD:** [`docs/trd.md`](../trd.md)
- **Autor / Planner:** Arquiteto de Software

---

## 2. Escopo da Implementação
- **Requisitos Funcionais Cobertos:** RF-001, RF-002, RF-003, RF-004, RF-005.
- **Arquivos e Módulos Afetados:**
  - `services/core/internal/domain/document.go`
  - `services/core/internal/infrastructure/postgres_document_repo.go`
  - `services/core/internal/infrastructure/postgres_library_repo.go`
  - `services/core/internal/infrastructure/postgres_productivity_repo.go`
  - `services/core/internal/presentation/document_handlers_test.go`
  - `web/src/domain/models.ts`
  - `web/src/presentation/backoffice-view.ts`
  - `web/tests/unit/document-original-download.test.ts` (novo)

---

## 3. Definição de Contratos e Assinaturas Prévias (Obrigatório para TDD)

### 3.1 Go — `services/core/internal/domain/document.go`

```go
type Document struct {
	ID              string     `json:"id"`
	WorkspaceID     string     `json:"workspace_id"`
	NotebookID      string     `json:"notebook_id"`
	Title           string     `json:"title"`
	Origin          string     `json:"origin"`
	Categories      []string   `json:"categories"`
	Tags            []string   `json:"tags"`
	CurrentVersion  int        `json:"current_version"`
	Content         string     `json:"content"`
	ContentFormat   string     `json:"content_format"`
	AuthorUserID    string     `json:"author_user_id"`
	EffectiveAccess string     `json:"effective_access,omitempty"`
	HasOriginal     bool       `json:"has_original"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	DeletedAt       *time.Time `json:"deleted_at,omitempty"`
}
```

### 3.2 Go — Queries SQL em `services/core/internal/infrastructure/`

1. `postgres_document_repo.go`:
   - `ListDocumentsByNotebook`: incluir `EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id) AS has_original` no `SELECT` e `&d.HasOriginal` no `rows.Scan`.
   - `GetDocument`: incluir a mesma expressão `EXISTS (...) AS has_original` no `SELECT` e `&d.HasOriginal` no `Scan`.
   - `UpdateDocumentVersion`: incluir `EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = documents.workspace_id AND ij.document_id = documents.id)` no `RETURNING` (ou query na transação) e `&d.HasOriginal` no `Scan`.
   - `CreateDocument`: `d.HasOriginal` permanece `false`.
2. `postgres_library_repo.go`:
   - `MoveDocuments` e `RestoreDocumentVersion`: incluir `EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = documents.workspace_id AND ij.document_id = documents.id)` no `RETURNING` e `&d.HasOriginal` no `Scan`.
3. `postgres_productivity_repo.go`:
   - `GetTrashedDocument` (linhas 154–180): incluir `EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = d.workspace_id AND ij.document_id = d.id) AS has_original` no `SELECT` e `&d.HasOriginal` no `Scan`.
   - `RestoreTrashedDocument`: incluir `EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = documents.workspace_id AND ij.document_id = documents.id)` no `RETURNING` (ou query na transação) e `&d.HasOriginal` no `Scan`.

### 3.3 TypeScript — `web/src/domain/models.ts` e `web/src/presentation/backoffice-view.ts`

Em `web/src/domain/models.ts`:
```ts
export const DocumentSchema = z.object({
  // ... campos existentes ...
  effective_access: z.string().optional(),
  has_original: z.boolean().optional(),
  created_at: z.string().optional(),
  updated_at: z.string().optional(),
});
```

Em `web/src/presentation/backoffice-view.ts`:
- Em `buildDocumentReader` (barra de ações do leitor — `download-original-btn`, linha 2212):
  ```ts
  if (doc.has_original === true) {
    const originalBtn = document.createElement('button');
    originalBtn.type = 'button';
    originalBtn.className = 'btn btn-secondary btn-sm';
    originalBtn.setAttribute('data-testid', 'download-original-btn');
    originalBtn.textContent = 'Baixar Original';
    originalBtn.addEventListener('click', () => {
      void triggerOriginalDownload(doc.id);
    });
    actionRow.appendChild(originalBtn);
  }
  ```
- Em `buildInspector` (seção de metadados — `Baixar Arquivo Original`, linha 2547):
  ```ts
  if (doc.has_original === true) {
    const origBtn = document.createElement('button');
    origBtn.type = 'button';
    origBtn.className = 'btn btn-secondary btn-sm';
    origBtn.style.marginTop = '0.6rem';
    origBtn.style.width = '100%';
    origBtn.setAttribute('data-testid', 'inspector-download-original-btn');
    origBtn.textContent = 'Baixar Arquivo Original';
    origBtn.addEventListener('click', () => {
      void triggerOriginalDownload(doc.id);
    });
    metaSection.appendChild(origBtn);
  }
  ```

---

## 4. Estratégia de Testes (TDD & Pirâmide de Testes)

### 4.1 Testes Unitários Go (`services/core`)
- **Cenários em `document_handlers_test.go`:**
  - [ ] `TestDocumentHandlers_SerializesHasOriginal`: valida que `GET /api/v1/workspaces/{ws}/documents/{doc}` serializa `"has_original": true` quando `HasOriginal: true` e `"has_original": false` quando `HasOriginal: false` (verificando presença explícita da chave no JSON).

### 4.2 Testes Unitários Frontend (`web/`)
- **Cenários em `web/tests/unit/document-original-download.test.ts`:**
  - [ ] `DocumentSchema` aceita `has_original: true`, `has_original: false` e ausência da propriedade (`undefined`).
  - [ ] Quando `doc.has_original === true`: ambos os botões (`[data-testid="download-original-btn"]` e `[data-testid="inspector-download-original-btn"]`) são renderizados no DOM com os textos `"Baixar Original"` e `"Baixar Arquivo Original"`.
  - [ ] Quando `doc.has_original === false`: nenhum dos dois botões existe no DOM.
  - [ ] Quando `doc.has_original === undefined`: nenhum dos dois botões existe no DOM.

---

## 5. Passos de Implementação (Step-by-Step TDD)

| Passo | Tipo | Arquivo Alvo | Descrição da Ação |
| :--- | :--- | :--- | :--- |
| **Passo 1** | Teste (RED) | `services/core/internal/presentation/document_handlers_test.go` | Adicionar teste verificando a serialização JSON explícita de `"has_original": true` e `"has_original": false`. |
| **Passo 2** | Teste (RED) | `web/tests/unit/document-original-download.test.ts` | Criar testes unitários para `DocumentSchema` e renderização condicional dos botões `"Baixar Original"` e `"Baixar Arquivo Original"`. |
| **Passo 3** | Validação RED | Terminal | Executar `go test ./...` em `services/core` e `npm test` em `web/` confirmando falhas esperadas. |
| **Passo 4** | Código (GREEN) | `services/core/internal/domain/document.go` | Adicionar `HasOriginal bool` com tag `json:"has_original"`. |
| **Passo 5** | Código (GREEN) | `services/core/internal/infrastructure/postgres_document_repo.go`, `postgres_library_repo.go`, `postgres_productivity_repo.go` | Popular `HasOriginal` com `EXISTS (SELECT 1 FROM import_jobs ij WHERE ij.workspace_id = ... AND ij.document_id = ...)` em todas as queries que retornam `domain.Document`. |
| **Passo 6** | Código (GREEN) | `web/src/domain/models.ts`, `web/src/presentation/backoffice-view.ts` | Adicionar `has_original: z.boolean().optional()` no `DocumentSchema` e envolver os dois botões de download em `if (doc.has_original === true)`. |
| **Passo 7** | Validação Final | Terminal | Executar `go test ./...` em `services/core` e `npm test` + `npm run typecheck` + `npm run build` em `web/`. |

---

## 6. Estratégia de Rollback e Migração
- **Migração:** Nenhuma alteração DDL necessária — utiliza a tabela `import_jobs` existente.
- **Rollback:** Reversão simples via `git revert`; o campo `has_original` é opcional no frontend, garantindo compatibilidade durante janelas de deploy.

---

## 7. Critérios de Validação (Quality Gate)
- [ ] `go test ./...` passando 100% em `services/core`.
- [ ] `npm test`, `npm run typecheck` e `npm run build` passando 100% em `web/`.
- [ ] Validação em runtime: abrir um documento manual e confirmar ausência dos botões de download original; abrir um documento importado e confirmar presença e funcionamento de ambos os botões.
