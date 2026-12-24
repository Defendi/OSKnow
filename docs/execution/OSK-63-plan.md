# Plano de Implementação: [OSK-63] — Modal Administrativo para Listar, Cancelar e Excluir Documentos Importados

## 1. Metadados e Rastreabilidade
- **Jira Issue:** `OSK-63`
- **OpenSPEC Relacionado:** [`docs/specs/OSK-63-admin-imports-modal.md`](../specs/OSK-63-admin-imports-modal.md)
- **Autor:** Arquiteto de Software
- **Serviços Alvo:** `migrations/`, `services/shared/storage`, `services/core`, `services/management-api`, `services/ingestion-workers`, `web/`

---

## 2. Escopo da Implementação
- **Requisitos Funcionais Cobertos:** RF-001 a RF-008.
- **Arquivos Criados / Afetados:**
  - `migrations/0010_admin_import_cancellation.sql` (novo)
  - `services/shared/storage/storage.go`, `filesystem.go`, `s3.go`, `storage_test.go`
  - `services/core/internal/domain/capture.go`, `services/core/internal/application/library_service.go`, `services/core/internal/presentation/internal_imports_handler.go` (novo), `services/core/internal/presentation/router.go`, `services/core/cmd/main.go`
  - `services/management-api/internal/domain/admin.go`, `internal/infrastructure/core_internal_client.go` (novo), `internal/infrastructure/postgres_admin_repo.go`, `internal/application/admin_service.go`, `internal/presentation/admin_handlers.go`, `internal/presentation/router.go`, `cmd/main.go`
  - `services/ingestion-workers/src/models.py`, `src/repository.py`, `tests/test_worker.py`
  - `web/src/domain/models.ts`, `web/src/infrastructure/api-client.ts`, `web/src/presentation/admin-imports-modal.ts` (novo), `web/src/presentation/admin-panel-modal.ts`, `web/src/presentation/backoffice-view.ts`, `web/src/presentation/styles.css`, `web/tests/unit/admin-imports-modal.test.ts` (novo)

---

## 3. Definição de Contratos e Assinaturas Prévias (TDD)

### 3.1 Storage (`services/shared/storage`)
```go
type DeletableStorageAdapter interface {
	StorageAdapter
	Delete(ctx context.Context, storageKey string) error
	DeletePrefix(ctx context.Context, prefix string) error
}
```

### 3.2 Core Interno (`services/core`)
```go
type ImportCleanupRequest struct {
	WorkspaceID    string `json:"workspace_id"`
	JobID          string `json:"job_id"`
	StorageKey     string `json:"storage_key"`
	DocumentID     string `json:"document_id,omitempty"`
	DeleteDocument bool   `json:"delete_document"`
}

type ImportCleanupResult struct {
	StorageDeleted  bool `json:"storage_deleted"`
	DocumentDeleted bool `json:"document_deleted"`
}
```
- **Wiring obrigatório no `core`:** adicionar `InternalImports *InternalImportsHandler` na struct `RouterHandlers` em `services/core/internal/presentation/router.go`, registrar `POST /internal/imports/cleanup` no `rootMux` (fora de `apiMux`) e injetar a instância em `services/core/cmd/main.go`.

### 3.3 Management API (`services/management-api/internal/domain/admin.go`)
```go
type AdminImportJob struct {
	ID            string    `json:"id"`
	BatchID       string    `json:"batch_id"`
	WorkspaceID   string    `json:"workspace_id"`
	WorkspaceName string    `json:"workspace_name"`
	NotebookID    string    `json:"notebook_id"`
	NotebookName  string    `json:"notebook_name"`
	OwnerID       string    `json:"owner_id"`
	OwnerName     string    `json:"owner_name"`
	OwnerEmail    string    `json:"owner_email"`
	DocumentID    *string   `json:"document_id,omitempty"`
	Filename      string    `json:"filename"`
	Extension     string    `json:"extension"`
	SizeBytes     int64     `json:"size_bytes"`
	StorageKey    string    `json:"-"`
	Status        string    `json:"status"`
	ErrorMessage  string    `json:"error_message,omitempty"`
	Attempts      int       `json:"attempts"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

type ListAdminImportsFilter struct {
	WorkspaceID string
	Status      string
	Query       string
	Limit       int
	Offset      int
}

type AdminImportList struct {
	Imports []AdminImportJob `json:"imports"`
	Total   int              `json:"total"`
}

type CancelAdminImportResult struct {
	Job         AdminImportJob `json:"job"`
	BatchStatus string         `json:"batch_status"`
}

type DeleteAdminImportResult struct {
	Deleted         bool   `json:"deleted"`
	JobID           string `json:"job_id"`
	StorageDeleted  bool   `json:"storage_deleted"`
	DocumentDeleted bool   `json:"document_deleted"`
}

type CoreImportCleanupClient interface {
	CleanupImportArtifacts(ctx context.Context, actorUserID, correlationID, workspaceID, jobID, storageKey, documentID string, deleteDocument bool) (storageDeleted bool, documentDeleted bool, err error)
}
```

### 3.4 Worker (`services/ingestion-workers`) e Tabela de Decisão de Lote
- `STATUS_CANCELLED = "cancelado"` em `src/models.py`.
- `acquire_job_for_processing(job_id)` retorna `(False, current_attempts)` quando `row is None` ou `current_status in (STATUS_COMPLETED, STATUS_CANCELLED)`.
- Guarda `AND status != 'cancelado'` obrigatória em `mark_job_completed`, `mark_job_failed` e `mark_job_retry_pending` (`services/ingestion-workers/src/repository.py:162-172`), evitando que falhas transitórias revertam jobs cancelados para `'pendente'`.
- **Tabela de decisão única para recálculo de `import_batches.status`** (idêntica em Python `_compute_batch_status` e Go `postgres_admin_repo.go`):
  - Qualquer job ativo (`'pendente'` ou `'processando'`) → `'processando'`;
  - Todos `'concluído'` → `'concluído'`;
  - Todos `'erro'` → `'erro'`;
  - Todos `'cancelado'` → `'cancelado'`;
  - Combinação mista de estados terminais → `'concluído_com_erros'`.

### 3.5 Frontend (`web/src/domain/models.ts` e `web/src/presentation/admin-imports-modal.ts`)
- Atualizar `ImportJobStatusSchema` (`web/src/domain/models.ts:132`) para incluir `'cancelado'`, além dos schemas Zod de importações administrativas.
```ts
export interface AdminImportsModalState {
  loading: boolean;
  busyJobId: string | null;
  error: string | null;
  feedback: string | null;
  imports: AdminImportJob[];
  total: number;
  search: string;
  statusFilter: string;
  workspaceFilter: string;
  deleteTarget: AdminImportJob | null;
  deleteAlsoDocument: boolean;
  documentsModified: boolean;
}

export interface AdminImportsModalProps {
  api: ApiClient;
  state: AdminImportsModalState;
  workspaces: AdminWorkspace[];
  onClose: () => void;
  onReload: () => Promise<void>;
  onRender: () => void;
}

export function createInitialAdminImportsState(): AdminImportsModalState;
export function buildAdminImportsModal(props: AdminImportsModalProps): HTMLElement;
```

---

## 4. Estratégia de Testes (TDD & Pirâmide de Testes)

### 4.1 `services/shared/storage` (`go test ./...`)
- [ ] `TestFilesystemStorageDeleteAndDeletePrefix`: valida remoção de arquivo e diretório derivado, idempotência quando já removido e bloqueio de path traversal (`../`).

### 4.2 `services/core` (`go test ./...`)
- [ ] `TestInternalImportsCleanupHandler`: valida limpeza de storage + exclusão condicional de documento (`delete_document=true` vs `false`), validação de UUIDs e rejeição de `storage_key` inválido.

### 4.3 `services/management-api` (`go test ./...`)
- [ ] `TestAdminServiceListCancelDeleteImports`:
  - Listagem com filtros válidos e rejeição de `status` ou `workspace_id` inválido.
  - Cancelamento de job `pendente`/`processando` → `200` + auditoria `admin.import.cancel`; tentativa em `concluído`/`erro`/`cancelado` → `ErrConflict` (`409`).
  - Exclusão de job `concluído` com `delete_document=true` e `false` → chama `CoreImportCleanupClient`, remove job e audita `admin.import.delete`.
  - Exclusão de job `processando` → `ErrConflict` (`409`).
  - Falha no `CoreImportCleanupClient` → não remove registro do banco e retorna erro (`502`).
- [ ] `TestAdminHandlersImports`: testa HTTP `GET /api/v1/admin/imports`, `POST /api/v1/admin/imports/{jobID}/cancel`, `DELETE /api/v1/admin/imports/{jobID}` e bloqueio `403` para não-admin.

### 4.4 `services/ingestion-workers` (`pytest`)
- [ ] `test_worker_acks_and_skips_cancelled_job`: confirma `basic_ack` sem executar `processor.process` quando `acquire_job_for_processing` retorna `(False, 0)` para job cancelado ou excluído.
- [ ] `test_compute_batch_status_with_cancelled_jobs`: valida a tabela de decisão completa (`pendente`/`processando` → `'processando'`, todos `'concluído'` → `'concluído'`, todos `'erro'` → `'erro'`, todos `'cancelado'` → `'cancelado'`, misto → `'concluído_com_erros'`) e confirma que `mark_job_retry_pending` não reverte job `'cancelado'` para `'pendente'`.

### 4.5 `web/` (`npm test`)
- [ ] `web/tests/unit/admin-imports-modal.test.ts`:
  - Renderização da coluna **Dono** (`owner_name` e `owner_email`), arquivo, workspace, caderno e status.
  - Aplicação de filtros (`q`, `status`, `workspace_id`) e botão Atualizar.
  - Ação **Cancelar** em job `pendente` (chama `POST /api/v1/admin/imports/{id}/cancel` e recarrega lista).
  - Ação **Excluir** abre confirmação explícita com checkbox `"Excluir também o documento gerado na biblioteca"` e chama `DELETE /api/v1/admin/imports/{id}?delete_document=true|false`.
  - Abertura do modal a partir do botão `"Importações"` no `admin-panel-modal.ts`.

---

## 5. Passos de Implementação (Step-by-Step TDD)

| Passo | Tipo | Arquivo(s) Alvo | Descrição da Ação |
| :--- | :--- | :--- | :--- |
| **Passo 1** | Migração | `migrations/0010_admin_import_cancellation.sql` | Criar migração SQL idempotente adicionando `'cancelado'` em `import_jobs` e `import_batches` + índice `idx_import_jobs_created_at_desc`. |
| **Passo 2** | Shared Storage | `services/shared/storage/` | Implementar `Delete` e `DeletePrefix` (com testes em `storage_test.go`). |
| **Passo 3** | Core | `services/core/` | Adicionar `ImportStatusCancelled`, serviço de limpeza, `InternalImportsHandler`, wiring em `RouterHandlers.InternalImports` no `rootMux` (fora de `apiMux`) em `router.go` e injeção em `cmd/main.go` + testes unitários. |
| **Passo 4** | Management API | `services/management-api/` | Implementar `CoreInternalClient`, métodos de repositório com JOIN em `users`/`workspaces`/`notebooks` e tabela única de recálculo de `import_batches.status`, `AdminService`, `AdminHandler` e rotas `/api/v1/admin/imports*` + testes unitários. |
| **Passo 5** | Worker | `services/ingestion-workers/` | Adicionar `STATUS_CANCELLED`, ignorar jobs cancelados/excluídos em `acquire_job_for_processing`, aplicar guarda `AND status != 'cancelado'` em `mark_job_completed`, `mark_job_failed` e `mark_job_retry_pending` (`src/repository.py:162-172`) e alinhar `_compute_batch_status` à tabela única + testes `pytest`. |
| **Passo 6** | Frontend | `web/` | Atualizar `ImportJobStatusSchema` (`web/src/domain/models.ts:132`) para aceitar `'cancelado'`, adicionar schemas Zod de admin imports, métodos no `ApiClient`, novo `admin-imports-modal.ts`, botão no `admin-panel-modal.ts`, integração no `backoffice-view.ts`, badge CSS e testes Vitest. |
| **Passo 7** | Qualidade & Runtime | Todos os serviços | Executar `go test ./...`, `pytest`/`ruff`/`mypy`, `npm test`/`lint`/`build`, aplicar migração `0010` no PostgreSQL e validar fluxo completo em runtime via Docker Compose. |

---

## 6. Estratégia de Rollback e Migração
- **Migração:** Aplicar `migrations/0010_admin_import_cancellation.sql` antes de subir as novas imagens de `core`, `management-api` e `ingestion-workers`. A migração é 100% compatível com registros existentes (somente amplia o conjunto permitido de valores `status`).
- **Rollback:** Reverter containers para a tag anterior; caso existam linhas com `status = 'cancelado'`, convertê-las para `'erro'` antes de restaurar a constraint anterior.

---

## 7. Critérios de Validação (Quality Gate)
- [ ] `go test ./...` passando em `services/shared`, `services/core` e `services/management-api`.
- [ ] `pytest`, `ruff check` e `mypy` passando em `services/ingestion-workers`.
- [ ] `npm test`, `npm run lint` e `npm run build` passando em `web/`.
- [ ] Migração `0010` aplicada no PostgreSQL de runtime e fluxo ponta a ponta validado (listar com coluna Dono, cancelar job e excluir com limpeza de storage/documento).
