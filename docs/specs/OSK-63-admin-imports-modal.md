---
type: openspec
version: 1.0.0
id: SPEC-OSK-63-001
jira: "OSK-63"
prd_ref: "docs/prds/PRD-007-lldap-admin-e-menu-contexto.md"
trd_ref: "docs/trds/TRD-006-etapa-6-lldap-admin-e-menu-contexto.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - admin
  - imports
  - governance
  - management-api
  - core
  - ingestion-workers
  - frontend
  - feature
---

# OpenSPEC: [OSK-63] — Modal Administrativo para Listar, Cancelar e Excluir Documentos Importados

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `PRD-007`, `TRD-006`, `ADR-0004` e `docs/specs/OSK-51-admin-profile-and-governance.md`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-63`
- **Spec Base de Governança Admin:** [`docs/specs/OSK-51-admin-profile-and-governance.md`](./OSK-51-admin-profile-and-governance.md)
- **Migração Original de Importações:** [`migrations/0003_capture_and_import_jobs.sql`](../../migrations/0003_capture_and_import_jobs.sql)
- **Plano de Execução:** [`docs/execution/OSK-63-plan.md`](../execution/OSK-63-plan.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** Administradores globais da plataforma não possuem visibilidade centralizada sobre os arquivos importados pelos usuários em todos os workspaces, nem conseguem cancelar jobs travados/indesejados ou excluir registros de importação (junto com arquivos armazenados na Library e, opcionalmente, o documento gerado).
- **Solução Técnica:**
  1. **Migração SQL Idempotente (`migrations/0010_admin_import_cancellation.sql`):** Estender as constraints `CHECK` de `import_jobs.status` e `import_batches.status` para incluir `'cancelado'` e criar índice de ordenação `idx_import_jobs_created_at_desc`.
  2. **Isolamento de Volume Mantido no `core`:** O volume `osknow_library_data` permanece montado exclusivamente em `core` e `ingestion-workers`. O `core` expõe um endpoint interno `POST /internal/imports/cleanup` (fora de `/api/`, inacessível pelo `gateway`, consumido apenas na rede `osknow-net` pelo `management-api`) utilizando `StorageAdapter` estendido com `Delete` e `DeletePrefix` (anti path-traversal) para limpar o arquivo original (`storage_key`), os derivados (`{workspace_id}/processed/{job_id}`) e, opcionalmente, o documento gerado em `documents`.
  3. **Endpoints Administrativos no `management-api`:** Protegidos por `requirePlatformAdmin` (e pelo middleware do `gateway` em `/api/v1/admin/*`):
     - `GET /api/v1/admin/imports` — lista global de jobs de importação com `JOIN` em `import_batches`, `users` (expondo `owner_name` e `owner_email`), `workspaces` e `notebooks`, com filtros (`q`, `status`, `workspace_id`) e paginação.
     - `POST /api/v1/admin/imports/{jobID}/cancel` — cancela jobs em status `'pendente'` ou `'processando'`, atualiza o status consolidado do lote e publica evento de auditoria.
     - `DELETE /api/v1/admin/imports/{jobID}?delete_document=true|false` — delega a limpeza física de storage e eventual remoção do documento ao `core` (`/internal/imports/cleanup`), remove o registro do job (recalculando o lote), e publica evento de auditoria.
  4. **Resiliência no `ingestion-workers`:** Reconhecer `STATUS_CANCELLED = "cancelado"`; em `acquire_job_for_processing`, retornar `(False, attempts)` para jobs `cancelado` ou inexistentes (resultando em `basic_ack` sem processamento); proteger `mark_job_completed`, `mark_job_failed` e `mark_job_retry_pending` (`services/ingestion-workers/src/repository.py:162-172`) com guarda `AND status != 'cancelado'` contra sobrescrita de jobs cancelados durante a execução ou em falhas transitórias.
  5. **Frontend (`web/`):** Novo componente `web/src/presentation/admin-imports-modal.ts` acessível por botão dedicado `"Importações"` no cabeçalho do Painel Administrativo (`admin-panel-modal.ts`), exibindo coluna **Dono** (`owner_name` / `owner_email`), arquivo, workspace, caderno, status, filtros, botão Atualizar, **Cancelar** e **Excluir** com confirmação explícita e opção `"Excluir também o documento gerado"`.
- **Limites de Escopo:**
  - **Dentro:** Migração `0010`, extensão de `services/shared/storage`, endpoint interno no `core`, endpoints `/api/v1/admin/imports*` no `management-api`, proteção no `ingestion-workers`, modal `admin-imports-modal.ts` e integração em `admin-panel-modal.ts` + `backoffice-view.ts`.
  - **Fora:** Cancelamento ou exclusão de importações por usuários não-administradores da plataforma; interrupção forçada de processo OS em andamento dentro do worker Python (o worker ignora jobs cancelados antes de iniciar e não sobrescreve status cancelado ao finalizar).

---

## 3. Requisitos Funcionais (RF)

- **RF-001:** Somente sessões humanas com `platform_role = 'admin'` ativo podem acessar os endpoints `/api/v1/admin/imports*`; requisições não autenticadas recebem `401` e usuários comuns ou API Keys recebem `403 Forbidden`.
- **RF-002:** `GET /api/v1/admin/imports` deve retornar a lista paginada de jobs de importação de todos os workspaces, contendo obrigatoriamente **nome do dono** (`owner_name`), e-mail do dono (`owner_email`), `owner_id`, `workspace_id`, `workspace_name`, `notebook_id`, `notebook_name`, `filename`, `extension`, `size_bytes`, `status`, `error_message`, `attempts`, `document_id`, `created_at` e `updated_at`, ordenada por `created_at DESC`.
- **RF-003:** `GET /api/v1/admin/imports` deve suportar filtros combináveis por `workspace_id` (UUID), `status` (`pendente`, `processando`, `concluído`, `erro`, `cancelado`), busca textual `q` (correspondência case-insensitive em `filename`, `users.name`, `users.email`), além de `limit` (padrão `50`, máximo `200`) e `offset` (padrão `0`).
- **RF-004:** `POST /api/v1/admin/imports/{jobID}/cancel` deve transicionar o job de `'pendente'` ou `'processando'` para `'cancelado'`, registrar `error_message = 'Cancelado pelo administrador'`, recalcular `import_batches.status` na mesma transação e emitir evento de auditoria `admin.import.cancel`. Jobs já em estado terminal (`concluído`, `erro`, `cancelado`) devem retornar `409 Conflict`.
- **RF-005:** `DELETE /api/v1/admin/imports/{jobID}?delete_document=true|false` deve:
  - Retornar `409 Conflict` caso o job esteja atualmente em `'processando'` (exigindo cancelamento prévio para evitar condição de corrida com o worker);
  - Delegar ao `core` (`POST /internal/imports/cleanup`) a remoção do arquivo original (`storage_key`), do diretório `{workspace_id}/processed/{job_id}` e, quando `delete_document=true` e `document_id` não nulo, a exclusão do documento gerado;
  - Excluir o registro de `import_jobs`, atualizar `import_batches.total_items` / `status` (ou remover o lote se não restarem jobs) e emitir evento de auditoria `admin.import.delete`.
- **RF-006:** No `ingestion-workers`, `acquire_job_for_processing` deve retornar `(False, attempts)` quando o job não existir no banco ou possuir status `'cancelado'` ou `'concluído'`, levando o worker a confirmar (`basic_ack`) a mensagem sem executar parsing nem criar documentos.
- **RF-007:** No frontend, o Painel Administrativo (`admin-panel-modal.ts`) deve exibir botão `"Importações"` (`data-testid="admin-open-imports-btn"`) que abre o modal `admin-imports-modal.ts` (`data-testid="admin-imports-modal"`).
- **RF-008:** O modal de Importações Administrativas deve listar os registros com a coluna **Dono** (`owner_name` e `owner_email`), permitir filtrar por busca/status/workspace, atualizar manualmente, cancelar jobs ativos (`pendente`/`processando`) e excluir jobs (não-`processando`) mediante confirmação explícita com checkbox opcional `"Excluir também o documento gerado na biblioteca"` (habilitado quando `document_id` estiver presente).

---

## 4. Arquivos a Criar e Editar

### Criar
- `migrations/0010_admin_import_cancellation.sql`
- `services/management-api/internal/infrastructure/core_internal_client.go`
- `services/core/internal/presentation/internal_imports_handler.go`
- `web/src/presentation/admin-imports-modal.ts`
- `web/tests/unit/admin-imports-modal.test.ts`

### Editar
- `services/shared/storage/storage.go`, `filesystem.go`, `s3.go`, `storage_test.go` — adicionar `Delete(ctx, storageKey)` e `DeletePrefix(ctx, prefix)` com validação anti-path-traversal e idempotência para objetos inexistentes.
- `services/core/internal/domain/capture.go` — adicionar `ImportStatusCancelled = "cancelado"`.
- `services/core/internal/application/library_service.go` (ou novo método `CleanupImportArtifacts` em `CaptureService`/`LibraryService`) — executar remoção de `storage_key`, prefixo `{workspaceID}/processed/{jobID}` e, se `delete_document=true`, exclusão do documento no repositório.
- `services/core/internal/presentation/router.go` e `services/core/cmd/main.go` — adicionar campo `InternalImports *InternalImportsHandler` em `RouterHandlers`, registrar `POST /internal/imports/cleanup` no `rootMux` (fora de `apiMux` / `/api/`) e injetar o handler no `main.go`.
- `services/management-api/internal/domain/admin.go` — adicionar `AdminImportJob`, `ListAdminImportsFilter`, `AdminImportList`, `CancelAdminImportResult`, `DeleteAdminImportResult`, `CoreImportCleanupClient` e métodos em `AdminRepository`.
- `services/management-api/internal/infrastructure/postgres_admin_repo.go` — implementar `ListAdminImports`, `GetAdminImportJob`, `CancelAdminImportJob`, `DeleteAdminImportJob` com recálculo de `import_batches.status` idêntico à tabela de decisão da Seção 5.5.
- `services/management-api/internal/application/admin_service.go` e `admin_service_test.go` — implementar `ListImports`, `CancelImport`, `DeleteImport` com auditoria e testes unitários.
- `services/management-api/internal/presentation/admin_handlers.go`, `router.go`, `admin_handlers_test.go` e `cmd/main.go` — registrar rotas `/api/v1/admin/imports`, `/api/v1/admin/imports/{jobID}/cancel` e `/api/v1/admin/imports/{jobID}` + injetar `CoreInternalClient`.
- `services/ingestion-workers/src/models.py`, `src/repository.py`, `tests/test_worker.py` — suportar `STATUS_CANCELLED = "cancelado"` em `acquire_job_for_processing`, `_compute_batch_status`, `mark_job_completed`, `mark_job_failed` e `mark_job_retry_pending` (`src/repository.py:162-172`, com guarda `AND status != 'cancelado'`).
- `web/src/domain/models.ts` — atualizar `ImportJobStatusSchema` (`web/src/domain/models.ts:132`) para incluir `'cancelado'` e adicionar schemas Zod de importações administrativas.
- `web/src/infrastructure/api-client.ts` — adicionar `listAdminImports`, `cancelAdminImport`, `deleteAdminImport`.
- `web/src/presentation/admin-panel-modal.ts` — adicionar prop `onOpenImports` e botão `"Importações"` no header.
- `web/src/presentation/backoffice-view.ts` — integrar estado/renderização de `adminImportsModalOpen`, fechamento por `Escape` e recarregamento de documentos/cota caso um documento seja excluído.
- `web/src/presentation/styles.css` — adicionar estilo de badge `.badge-status-cancelado`.

---

## 5. Contratos Técnicos & Schemas

### 5.1 Migração SQL Idempotente (`migrations/0010_admin_import_cancellation.sql`)

```sql
-- OSKnow: OSK-63 - Suporte ao status 'cancelado' em import_jobs e import_batches

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'import_jobs_status_check'
          AND conrelid = 'import_jobs'::regclass
    ) THEN
        ALTER TABLE import_jobs DROP CONSTRAINT import_jobs_status_check;
    END IF;
END $$;

ALTER TABLE import_jobs
    ADD CONSTRAINT import_jobs_status_check
    CHECK (status IN ('pendente', 'processando', 'concluído', 'erro', 'cancelado'));

DO $$
BEGIN
    IF EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'import_batches_status_check'
          AND conrelid = 'import_batches'::regclass
    ) THEN
        ALTER TABLE import_batches DROP CONSTRAINT import_batches_status_check;
    END IF;
END $$;

ALTER TABLE import_batches
    ADD CONSTRAINT import_batches_status_check
    CHECK (status IN ('pendente', 'processando', 'concluído', 'concluído_com_erros', 'erro', 'cancelado'));

CREATE INDEX IF NOT EXISTS idx_import_jobs_created_at_desc
    ON import_jobs (created_at DESC);
```

### 5.2 Endpoints Administrativos (`services/management-api`)

#### `GET /api/v1/admin/imports`
- **Query params:** `workspace_id` (UUID opcional), `status` (opcional), `q` (opcional), `limit` (int, default `50`, max `200`), `offset` (int, default `0`).
- **Resposta `200 OK`:**
```json
{
  "imports": [
    {
      "id": "uuid-job",
      "batch_id": "uuid-batch",
      "workspace_id": "uuid-ws",
      "workspace_name": "Workspace Engenharia",
      "notebook_id": "uuid-nb",
      "notebook_name": "Documentação Técnica",
      "owner_id": "uuid-user",
      "owner_name": "Maria Silva",
      "owner_email": "maria@empresa.com",
      "document_id": "uuid-doc",
      "filename": "Arquitetura_2026.pdf",
      "extension": ".pdf",
      "size_bytes": 184320,
      "status": "concluído",
      "error_message": "",
      "attempts": 1,
      "created_at": "2026-12-24T01:00:00Z",
      "updated_at": "2026-12-24T01:00:05Z"
    }
  ],
  "total": 1
}
```

#### `POST /api/v1/admin/imports/{jobID}/cancel`
- **Resposta `200 OK`:**
```json
{
  "job": {
    "id": "uuid-job",
    "batch_id": "uuid-batch",
    "status": "cancelado",
    "error_message": "Cancelado pelo administrador"
  },
  "batch_status": "cancelado"
}
```
- **Erros:** `400` (UUID inválido), `404` (job não encontrado), `409` (job já em estado terminal `concluído`, `erro` ou `cancelado`).

#### `DELETE /api/v1/admin/imports/{jobID}?delete_document=true|false`
- **Query param:** `delete_document` (`true` ou `false`, padrão `false`).
- **Resposta `200 OK`:**
```json
{
  "deleted": true,
  "job_id": "uuid-job",
  "storage_deleted": true,
  "document_deleted": true
}
```
- **Erros:** `400` (UUID ou booleano inválido), `404` (job não encontrado), `409` (job em status `'processando'` — cancele antes de excluir), `502` (falha ao acionar limpeza no `core`).

### 5.3 Endpoint Interno de Limpeza no `core`

- **Rota:** `POST /internal/imports/cleanup` (registrada em `services/core/internal/presentation/router.go` via `RouterHandlers.InternalImports` diretamente no `rootMux`, fora de `apiMux`, não exposta no `gateway`; injetada em `services/core/cmd/main.go`).
- **Headers internos:** `X-Internal-Caller: management-api`, `X-User-ID: <admin-user-id>`, `X-Correlation-ID: <corr-id>`.
- **Payload de Requisição:**
```json
{
  "workspace_id": "uuid-ws",
  "job_id": "uuid-job",
  "storage_key": "uuid-ws/raw/...",
  "document_id": "uuid-doc",
  "delete_document": true
}
```
- **Payload de Resposta (`200 OK`):**
```json
{
  "storage_deleted": true,
  "document_deleted": true
}
```

### 5.4 Diagrama de Sequência — Exclusão Administrativa

```mermaid
sequenceDiagram
    participant UI as Web Backoffice (Admin)
    participant GW as Gateway (RBAC)
    participant MGMT as Management API
    participant CORE as Core Service (Storage Owner)
    participant DB as PostgreSQL

    UI->>GW: DELETE /api/v1/admin/imports/{jobID}?delete_document=true
    GW->>MGMT: Proxy (X-User-ID, platform_role=admin)
    MGMT->>DB: SELECT job (verifica existência e status != 'processando')
    MGMT->>CORE: POST /internal/imports/cleanup (workspace_id, job_id, storage_key, document_id, delete_document)
    CORE->>CORE: StorageAdapter.Delete(storage_key) + DeletePrefix(ws/processed/job)
    opt delete_document == true && document_id != ""
        CORE->>DB: DELETE FROM documents WHERE id = $1 AND workspace_id = $2
    end
    CORE-->>MGMT: 200 { storage_deleted, document_deleted }
    MGMT->>DB: DELETE FROM import_jobs + recalcula import_batches
    MGMT->>MGMT: Publica auditoria (admin.import.delete)
    MGMT-->>GW: 200 { deleted: true, storage_deleted, document_deleted }
    GW-->>UI: 200 OK
```

### 5.5 Tabela de Decisão Única — Recálculo de `import_batches.status`

A mesma regra determinística deve ser implementada de forma idêntica em Python (`_compute_batch_status` em `services/ingestion-workers/src/repository.py`) e em Go (`postgres_admin_repo.go` em `services/management-api`):

| Conjunto de status dos jobs do lote | Status resultante em `import_batches.status` |
|:---|:---|
| Existe ao menos um job ativo (`'pendente'` ou `'processando'`) | `'processando'` |
| Todos os jobs estão `'concluído'` | `'concluído'` |
| Todos os jobs estão `'erro'` | `'erro'` |
| Todos os jobs estão `'cancelado'` | `'cancelado'` |
| Qualquer outra combinação mista de estados terminais (ex.: `'concluído'` + `'cancelado'`, `'concluído'` + `'erro'`, `'erro'` + `'cancelado'`) | `'concluído_com_erros'` |

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário de Exceção | Código / Status | Comportamento Esperado |
|:---|:---|:---|
| Usuário comum tenta acessar `/api/v1/admin/imports` | HTTP 403 | Bloqueado no `gateway` e no `management-api` com auditoria `outcome='negado'`. |
| Cancelar job já `concluído`, `erro` ou `cancelado` | HTTP 409 | Rejeitado com mensagem clara sem alterar estado. |
| Excluir job em status `'processando'` | HTTP 409 | Rejeitado orientando o administrador a cancelar o job antes de excluir. |
| Arquivo original já não existe no volume `osknow_library_data` durante exclusão | HTTP 200 | `Delete` / `DeletePrefix` são idempotentes (`ErrObjectNotFound` tratado sem erro fatal); registro do job é removido normalmente. |
| `storage_key` malformado com `../` enviado ao endpoint interno | HTTP 400 | Rejeitado por validação anti-path-traversal em `FilesystemStorage` (`ErrInvalidStorageKey`). |
| Worker consome mensagem de job que foi cancelado ou excluído na fila | RabbitMQ `basic_ack` | `acquire_job_for_processing` retorna `(False, attempts)`; worker ignora sem retry e sem DLQ. |
| Worker finaliza processamento ou agenda retry após admin cancelar o job em voo | Banco protegido | `UPDATE import_jobs ... WHERE id = %s AND status != 'cancelado'` em `mark_job_completed`, `mark_job_failed` e `mark_job_retry_pending` (`src/repository.py:162-172`) impede sobrescrever status cancelado ou reverter para `'pendente'`. |
| `core` indisponível durante `DELETE /api/v1/admin/imports/{jobID}` | HTTP 502 | Registro no banco não é removido para evitar arquivos órfãos silenciosos; retorna erro claro ao admin. |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Listagem global com coluna Dono e filtros
- **Dado que** o administrador global abre o Painel Administrativo e clica em `"Importações"`
- **Quando** o modal carregar `GET /api/v1/admin/imports`
- **Então** a tabela deve exibir os jobs de todos os workspaces com a coluna **Dono** (`owner_name` e `owner_email`), nome do arquivo, workspace, caderno e status, permitindo filtrar por texto, status e workspace.

### Cenário 2: Cancelamento de job pendente ou em processamento
- **Dado que** existe um job em status `'pendente'`
- **Quando** o administrador clicar em `"Cancelar"` (`POST /api/v1/admin/imports/{jobID}/cancel`)
- **Então** o job deve mudar para `'cancelado'`, o lote deve ter seu status recalculado, um evento `admin.import.cancel` deve ser auditado e o worker deve descartar (`basic_ack`) a mensagem sem processá-la.

### Cenário 3: Exclusão de importação com remoção de arquivo e documento gerado
- **Dado que** existe um job em status `'concluído'` vinculado a um `document_id`
- **Quando** o administrador clicar em `"Excluir"`, marcar `"Excluir também o documento gerado na biblioteca"` e confirmar
- **Então** o `management-api` deve acionar `POST /internal/imports/cleanup` no `core` (removendo o arquivo original, os artefatos processados e o documento), remover o registro de `import_jobs`, auditar `admin.import.delete` e atualizar a tabela do modal.

### Cenário 4: Exclusão preservando o documento gerado
- **Dado que** existe um job em status `'concluído'` vinculado a um `document_id`
- **Quando** o administrador confirmar a exclusão com `delete_document=false`
- **Então** o registro de `import_jobs` e os arquivos temporários/originais da importação devem ser removidos, mas o documento em `documents` deve permanecer intacto.

### Cenário 5: Bloqueio de acesso por usuário não-administrador
- **Dado que** um usuário autenticado com `platform_role = 'user'` tenta chamar `GET /api/v1/admin/imports`
- **Quando** a requisição chegar ao `gateway` ou `management-api`
- **Então** deve retornar HTTP `403 Forbidden`.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs vinculados ao card `OSK-63` e coerentes com `OSK-51`.
- [x] **Conformidade Técnica:** Volume `osknow_library_data` preservado isolado no `core` via delegação interna HTTP.
- [x] **Segurança & Secrets:** RBAC `requirePlatformAdmin` em duas camadas, anti-path-traversal no `StorageAdapter`, endpoint `/internal/*` fora do `gateway` e auditoria em todas as ações destrutivas.
- [x] **Hermetismo:** Testes unitários previstos em Go (`shared/storage`, `core`, `management-api`), Python (`ingestion-workers`) e TypeScript (`web`).
