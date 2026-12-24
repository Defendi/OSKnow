# Plano de Implementação: [OSK-62] — Atualizar Status de Importação Automaticamente via Polling e Recarregar Lista de Documentos

## 1. Metadados e Rastreabilidade
- **Jira Issue:** `OSK-62`
- **OpenSPEC Relacionado:** [`docs/specs/OSK-62-import-status-polling.md`](../specs/OSK-62-import-status-polling.md)
- **Autor:** Arquiteto de Software
- **Módulo Alvo:** `web/` (TypeScript + Vitest)

---

## 2. Escopo da Implementação
- **Requisitos Funcionais Cobertos:** RF-001 a RF-008.
- **Arquivos Afetados:**
  - `web/src/presentation/backoffice-view.ts`
  - `web/tests/unit/imports.test.ts`

---

## 3. Definição de Contratos e Assinaturas Prévias (TDD)

### 3.1 Constantes Exportadas em `web/src/presentation/backoffice-view.ts`
```ts
export const IMPORT_POLL_INTERVAL_MS = 1500;
export const IMPORT_POLL_MAX_ATTEMPTS = 120;
export const IMPORT_POLL_MAX_CONSECUTIVE_ERRORS = 3;
```

### 3.2 Helpers Internos em `renderBackofficeView`
```ts
const hasActiveImportJobs = (jobs: ImportJob[]): boolean => ...;
const stopImportPolling = (): void => ...;
const scheduleNextImportPoll = (generation: number): void => ...;
const startImportPolling = (): void => ...;
const reloadAfterImportCompletion = async (workspaceId: string, notebookId: string): Promise<void> => ...;
const refreshActiveImportBatch = async (options?: { fromPolling?: boolean }): Promise<void> => ...;
```

### 3.3 Pontos Obrigatórios de Invocação
- `startImportPolling()` após carregar jobs em `openImportModal`, após `uploadImportBatch` e após `retryImportJob` (se `hasActiveImportJobs(state.activeImportJobs)`).
- `stopImportPolling()` ao fechar o modal (`closeBtn`, clique no `backdrop`, tecla `Escape`), em `loadWorkspaceData`, em `selectNotebook` e antes de `onLoggedOut()`.

---

## 4. Estratégia de Testes (TDD & Pirâmide de Testes)

### 4.1 Testes Unitários (`web/tests/unit/imports.test.ts`)
- [ ] `atualiza status automaticamente via polling e recarrega documentos e cota ao concluir`: usa `vi.useFakeTimers()`, inicia com job `'processando'`, avança `IMPORT_POLL_INTERVAL_MS`, API devolve `'concluído'` → verifica atualização do DOM, chamada automática a `listDocuments` e `getWorkspaceQuota`, e ausência de novas chamadas após avançar mais `5000ms`.
- [ ] `interrompe polling ao transicionar para estado terminal 'cancelado'`: inicia com job `'pendente'`/`'processando'`, avança `IMPORT_POLL_INTERVAL_MS`, API devolve `'cancelado'` → verifica atualização do DOM, parada do polling (0 novas chamadas após avançar timers) e ausência de reload desnecessário de documentos.
- [ ] `não dispara requisições sobrepostas enquanto refresh anterior está em voo`: simula Promise pendente em `getImportBatch`, avança timers e confirma que apenas 1 requisição está ativa.
- [ ] `cancela polling imediatamente ao fechar o modal ou pressionar Escape`: abre modal com job `'pendente'`, fecha modal, avança timers e confirma 0 novas chamadas.
- [ ] `interrompe polling ao atingir limite máximo de tentativas e exibe aviso`: simula job eternamente `'processando'`, avança `IMPORT_POLL_MAX_ATTEMPTS` ciclos e verifica exibição do aviso e parada do timer.
- [ ] `reinicia polling ao acionar Reprocessar em job com erro`: verifica transição de polling inativo para ativo após `retryImportJob`.
- [ ] Regressão dos 2 testes existentes em `web/tests/unit/imports.test.ts` (garantindo que não fiquem timers pendentes vazando entre testes com `vi.useRealTimers()` no `afterEach`).

---

## 5. Passos de Implementação (Step-by-Step TDD)

| Passo | Tipo | Arquivo Alvo | Descrição da Ação |
| :--- | :--- | :--- | :--- |
| **Passo 1** | Teste (RED) | `web/tests/unit/imports.test.ts` | Escrever os 6 novos testes unitários com fake timers cobrindo polling, parada em estado terminal (`'concluído'` e `'cancelado'`), reload de documentos/cota, anti-sobreposição, timeout e cleanup. |
| **Passo 2** | Validação RED | Terminal (`web/`) | Executar `npm test -- tests/unit/imports.test.ts` e confirmar falha determinística. |
| **Passo 3** | Código (GREEN) | `web/src/presentation/backoffice-view.ts` | Implementar controlador de polling encadeado, indicador visual `data-testid="import-polling-indicator"`, detecção de novos concluídos com reload de `listDocuments` + `getWorkspaceQuota`, e cleanup em todos os pontos de saída. |
| **Passo 4** | Qualidade Estática | Terminal (`web/`) | Executar `npm test`, `npm run lint` (Biome) e `npm run build` (TypeScript + Vite). |
| **Passo 5** | Build & Runtime | `docker-compose.yml` | Rebuild e subida do container `web-backoffice` verificando o comportamento ponta a ponta. |

---

## 6. Estratégia de Rollback e Migração
- **Migração:** Nenhuma alteração de banco de dados ou API backend.
- **Rollback:** Reverter commit em `web/` e reconstruir o bundle `web-backoffice`.

---

## 7. Critérios de Validação (Quality Gate)
- [ ] 100% da suíte `npm test` passando sem vazamento de timers.
- [ ] Zero erros de `npm run lint` e `npm run build`.
- [ ] Modal operacional em runtime com atualização automática e recarregamento da lista de documentos.
