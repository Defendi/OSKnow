# Proposal

## Why

Com captura e importação funcionando na Etapa 2, a base passa a acumular milhares de documentos heterogêneos. Sem separação clara entre original e processado, comparação/restauração de versões, relacionamentos cruzados e um motor de busca híbrida autorizado por permissão, o repositório permanece passivo e difícil de consultar.

## What Changes

- Consolidar a **`OSKnow Library`** com acesso separado a conteúdo processado, arquivo original e anexos, movimentação de documentos entre Cadernos preservando histórico e criação de relacionamentos cruzados dentro do mesmo Workspace.
- Introduzir consulta completa de histórico, comparação textual (diff) entre versões e **restauração não destrutiva** (gerando `vN+1`).
- Introduzir o **`OSKnow Search`** em Python (`FastAPI`) com busca textual (`PostgreSQL FTS`), por metadados, semântica (`pgvector` + `EmbeddingProvider` plugável) e **híbrida (RRF)**, indexação assíncrona via RabbitMQ e filtragem **Zero Leakage** por permissões.
- Evoluir o **Backoffice HTML5 + TypeScript** para a experiência completa de leitura, organização em lote, diff de versões e busca avançada em Cadernos.

## Capabilities

### New Capabilities

- `library-management`: Acesso separado a processado/original/anexos, movimentação entre Cadernos do Workspace e relacionamentos cruzados autorizados.
- `version-history-restore`: Consulta de histórico (`v1`..`vN`), diff textual entre versões e restauração não destrutiva gerando `vN+1`.
- `hybrid-search`: Indexação assíncrona FTS/vetorial e busca textual, metadados, semântica e híbrida (`PostgreSQL FTS + pgvector`) com filtros combináveis e Zero Leakage.
- `backoffice-notebooks`: Interface completa no Backoffice HTML5 para leitura limpa, anexos, relacionados, comparador de versões, ações em lote e busca contextual.

### Modified Capabilities

<!-- Nenhuma capability arquivada em openspec/specs/ até o momento. -->

## Impact

- **Documentação de Origem:** `docs/prds/PRD-004-etapa-3-knowledge.md`, `docs/trds/TRD-003-etapa-3-knowledge.md`, `docs/decisions/0002` e `0003`.
- **Serviços e Componentes Alvo:** Novos containers `search-service` (Python/FastAPI), extensão dos `ingestion-workers` (chunking + `EmbeddingProvider`), endpoints de relacionamentos/diff/restauração no `core` (Go), extensão `pgvector` no PostgreSQL e evolução do `web-backoffice`.
