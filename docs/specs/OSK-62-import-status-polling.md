---
type: openspec
version: 1.0.0
id: SPEC-OSK-62-001
jira: "OSK-62"
prd_ref: "docs/prd.md"
trd_ref: "docs/trd.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - frontend
  - web
  - import
  - polling
  - bugfix
---

# OpenSPEC: [OSK-62] — Atualizar Status de Importação Automaticamente via Polling e Recarregar Lista de Documentos

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `docs/prd.md`, `docs/trd.md` e `web/src/presentation/backoffice-view.ts`.

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-62`
- **PRD Global:** [`docs/prd.md`](../prd.md)
- **TRD Global:** [`docs/trd.md`](../trd.md)
- **Código de Referência:** [`web/src/presentation/backoffice-view.ts`](../../web/src/presentation/backoffice-view.ts)
- **Plano de Execução:** [`docs/execution/OSK-62-plan.md`](../execution/OSK-62-plan.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:** Atualmente, no modal "Importação de Acervos em Lote", após enviar arquivos ou acionar "Reprocessar", a interface permanece estática exibindo status `pendente` ou `processando` até que o usuário clique manualmente em "Atualizar Status". Além disso, mesmo quando os jobs são concluídos pelo worker, a lista de documentos do caderno ativo e a barra de cota do workspace não são recarregadas automaticamente, obrigando o usuário a atualizar a página ou trocar de caderno para visualizar os documentos importados.
- **Solução Técnica:**
  1. Implementar um controlador de polling automático no `backoffice-view.ts` (com intervalo configurável, padrão `1500ms`–`2000ms`, adotando `1500ms`) enquanto o modal de importação estiver aberto e existir ao menos um job no lote ativo com status `'pendente'` ou `'processando'`.
  2. Garantir proteção contra sobreposição de requisições (`importPollingInFlight`), utilizando agendamento encadeado via `setTimeout` após a conclusão de cada consulta (em vez de `setInterval` cego) e controle de geração/token para descartar respostas obsoletas.
  3. Impor limite máximo de ciclos consecutivos (`MAX_IMPORT_POLL_ATTEMPTS = 120`, equivalente a ~3 minutos em intervalos de 1,5s) para evitar loops infinitos em caso de worker parado; ao atingir o limite, interromper o polling e exibir aviso discreto sugerindo usar "Atualizar Status".
  4. Executar cleanup imediato do timer em todas as saídas de contexto: fechar o modal (botão Fechar, clique no backdrop, tecla `Escape`), trocar de workspace (`loadWorkspaceData`), trocar de caderno (`selectNotebook`), ou logout.
  5. Detectar transições de jobs para `'concluído'` (comparando contagem/IDs concluídos antes e depois do refresh): ao detectar qualquer novo job concluído, recarregar automaticamente `api.listDocuments(state.activeWorkspaceId, state.activeNotebookId)` (quando houver caderno ativo) e `api.getWorkspaceQuota(state.activeWorkspaceId)` (best-effort), atualizando a lista de documentos e o indicador de cota sem fechar o modal.
- **Limites de Escopo:**
  - **Dentro:** `web/src/presentation/backoffice-view.ts`, `web/tests/unit/imports.test.ts` (e estilos mínimos em `web/src/presentation/styles.css` se necessário para indicador visual "Atualizando automaticamente...").
  - **Fora:** Migração para WebSockets ou Server-Sent Events (SSE); alterações de contrato nos endpoints REST de importação do `core`.

---

## 3. Requisitos Funcionais (RF)

- **RF-001:** Ao abrir o modal de importação (`openImportModal`), enviar um novo lote (`uploadImportBatch`) ou reprocessar um item (`retryImportJob`), o sistema deve verificar se há jobs com status `'pendente'` ou `'processando'` no lote ativo; havendo, deve iniciar o polling automático a cada `1500ms`.
- **RF-002:** O polling deve ser estritamente serializado (sem requisições concorrentes/sobrepostas): o próximo `setTimeout` só pode ser agendado após a conclusão da requisição anterior (`getImportBatch`), ignorando chamadas duplicadas enquanto `importPollingInFlight === true`.
- **RF-003:** O polling deve parar automaticamente assim que todos os jobs do lote ativo atingirem estados terminais (nenhum job em `'pendente'` ou `'processando'`, isto é, apenas `'concluído'`, `'erro'` ou `'cancelado'`).
- **RF-004:** O polling deve possuir limite máximo de `120` tentativas consecutivas por ciclo ativo. Ao atingir o limite com jobs ainda pendentes/processando, o polling deve ser encerrado e uma mensagem informativa não-bloqueante deve ser exibida no modal orientando o usuário a clicar em "Atualizar Status". Clicar em "Atualizar Status" reinicia o contador de tentativas caso ainda existam jobs em andamento.
- **RF-005:** O timer de polling deve ser cancelado imediatamente (`clearTimeout`) sempre que:
  - O modal de importação for fechado (botão Fechar, clique fora no backdrop ou tecla `Escape`);
  - O usuário trocar de workspace (`loadWorkspaceData`) ou de caderno (`selectNotebook`);
  - O usuário efetuar logout (`onLoggedOut`).
- **RF-006:** Ao detectar que um ou mais jobs transitaram para `'concluído'` (seja via polling automático ou via clique manual em "Atualizar Status"), o sistema deve recarregar automaticamente:
  - A lista de documentos do caderno ativo (`api.listDocuments(state.activeWorkspaceId, state.activeNotebookId)`), caso `state.activeNotebookId` esteja definido e corresponda ao workspace ativo;
  - A cota do workspace (`api.getWorkspaceQuota(state.activeWorkspaceId)`), de forma silenciosa (best-effort).
- **RF-007:** Em caso de erro transitório de rede/API durante um tick de polling automático, o polling não deve quebrar o modal nem gerar loop agressivo: deve incrementar contador de erros consecutivos e interromper após `3` falhas consecutivas exibindo o erro via `handleApiError`.
- **RF-008:** O modal deve exibir um indicador visual discreto (ex.: `"Atualizando status automaticamente..."`, `data-testid="import-polling-indicator"`) enquanto o polling estiver ativo.

---

## 4. Arquivos a Criar e Editar

### Editar
- `web/src/presentation/backoffice-view.ts` — adicionar constantes e helpers de controle de polling (`hasActiveImportJobs`, `startImportPolling`, `stopImportPolling`, `refreshActiveImportBatch` com detecção de novos concluídos e recarregamento de documentos + cota, e cleanup em todos os pontos de saída).
- `web/tests/unit/imports.test.ts` — adicionar testes unitários com fake timers (`vi.useFakeTimers`) cobrindo polling automático, parada em estado terminal, recarregamento de `listDocuments` + `getWorkspaceQuota`, proteção contra sobreposição, limite máximo de tentativas e cleanup ao fechar/trocar contexto.

---

## 5. Contratos Técnicos & Schemas

### 5.1 Constantes e Helpers Internos em `web/src/presentation/backoffice-view.ts`

```ts
export const IMPORT_POLL_INTERVAL_MS = 1500;
export const IMPORT_POLL_MAX_ATTEMPTS = 120;
export const IMPORT_POLL_MAX_CONSECUTIVE_ERRORS = 3;

const ACTIVE_IMPORT_JOB_STATUSES = new Set(['pendente', 'processando']);

function hasActiveImportJobs(jobs: ImportJob[]): boolean {
  return jobs.some((job) => ACTIVE_IMPORT_JOB_STATUSES.has(job.status));
}
```

### 5.2 Estado Adicional em `BackofficeState` (ou variáveis de ciclo de vida encapsuladas)

```ts
// Campos de estado visual no BackofficeState:
importPollingActive: boolean;
importPollingNotice: string | null;

// Controle interno de timer (fora do DOM state):
let importPollTimer: ReturnType<typeof setTimeout> | null = null;
let importPollInFlight = false;
let importPollAttempts = 0;
let importPollConsecutiveErrors = 0;
let importPollGeneration = 0;
```

### 5.3 Fluxo de Transição e Recarregamento

1. Antes de atualizar `state.activeImportJobs = detail.jobs`, captura-se o conjunto `prevCompletedIds = new Set(state.activeImportJobs.filter((j) => j.status === 'concluído').map((j) => j.id))`.
2. Após receber `detail.jobs`, verifica-se se existe algum `job` com `job.status === 'concluído' && !prevCompletedIds.has(job.id)`.
3. Se houver novo(s) concluído(s):
   - Chama `api.listDocuments(workspaceId, notebookId)` (somente se `state.activeWorkspaceId === workspaceId && state.activeNotebookId === notebookId`) e atualiza `state.documents`.
   - Chama `api.getWorkspaceQuota(workspaceId).catch(() => null)` e atualiza `state.quota` se o workspace ainda for o ativo.
4. Após o refresh:
   - Se `!state.importModalOpen` ou `!hasActiveImportJobs(state.activeImportJobs)` → chama `stopImportPolling()`.
   - Caso contrário, se `importPollAttempts >= IMPORT_POLL_MAX_ATTEMPTS` → chama `stopImportPolling()` e define `state.importPollingNotice = 'A atualização automática atingiu o tempo limite. Clique em "Atualizar Status" para verificar novamente.'`.
   - Caso contrário → agenda próximo `setTimeout` de `IMPORT_POLL_INTERVAL_MS`.

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário de Exceção | Comportamento Esperado |
|:---|:---|
| Usuário fecha o modal enquanto uma requisição `getImportBatch` está em voo | `importPollGeneration` é incrementado em `stopImportPolling()`; ao resolver, a resposta obsoleta é descartada e nenhum novo timer é agendado. |
| Usuário clica repetidamente em "Atualizar Status" durante um tick em voo | Se `importPollInFlight === true`, a chamada concorrente é ignorada evitando race condition. |
| Usuário envia novo lote enquanto havia polling do lote anterior | `stopImportPolling()` limpa o timer/contadores anteriores e `startImportPolling()` inicia novo ciclo para o novo `activeImportBatchId`. |
| Lote já abre 100% em estado terminal (`concluído`/`erro`/`cancelado`) | Nenhum timer de polling é agendado (`importPollingActive === false`). |
| Usuário troca de workspace ou caderno com modal aberto ou fechado | `stopImportPolling()` é chamado; nenhuma resposta do workspace anterior sobrescreve `state.documents` ou `state.quota`. |
| Erro HTTP 401 durante polling | `stopImportPolling()` é chamado imediatamente e `handleApiError` aciona fluxo de sessão expirada (`onLoggedOut`). |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Polling automático até conclusão e recarregamento de documentos/cota
- **Dado que** o modal de importação é aberto com um lote contendo um job em status `'processando'`
- **Quando** o intervalo de polling (`1500ms`) avançar e a API retornar o job com status `'concluído'`
- **Então** o status na tabela do modal deve atualizar automaticamente para `'concluído'`, `api.listDocuments` e `api.getWorkspaceQuota` devem ser chamados automaticamente, e o polling deve parar (nenhuma chamada adicional após novos `1500ms`).

### Cenário 2: Sem sobreposição de requisições concorrentes
- **Dado que** uma requisição `getImportBatch` demora `4000ms` para responder
- **Quando** o relógio avançar `3000ms` durante a requisição em voo
- **Então** nenhuma segunda chamada simultânea a `getImportBatch` deve ser disparada antes da primeira concluir.

### Cenário 3: Cleanup ao fechar modal ou pressionar Escape
- **Dado que** o polling automático está ativo com job `'pendente'`
- **Quando** o usuário fechar o modal (clique em Fechar, backdrop ou tecla `Escape`)
- **Então** o timer pendente deve ser cancelado e avançar o relógio em `10000ms` não deve disparar novas requisições a `getImportBatch`.

### Cenário 4: Interrupção no limite máximo de tentativas
- **Dado que** um job permanece em `'processando'` indefinidamente
- **Quando** o polling atingir `IMPORT_POLL_MAX_ATTEMPTS` tentativas
- **Então** o polling deve ser encerrado automaticamente e o modal deve exibir aviso sugerindo atualização manual.

### Cenário 5: Reprocessar item falho reinicia o polling
- **Dado que** um lote possui apenas um job em `'erro'` (polling inativo)
- **Quando** o usuário clicar em "Reprocessar" e o job voltar para `'pendente'`
- **Então** o polling automático deve ser iniciado novamente até a conclusão do reprocessamento.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs mapeados ao card `OSK-62`.
- [x] **Conformidade Técnica:** Alinhado à arquitetura SPA Vanilla TypeScript do `web/`.
- [x] **Segurança & Secrets:** Tratamento adequado de 401 (sessão expirada) interrompendo polling.
- [x] **Hermetismo:** Todos os cenários testáveis via Vitest com `vi.useFakeTimers()` e `fetchMock`.
