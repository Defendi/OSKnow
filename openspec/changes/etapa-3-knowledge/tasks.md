# Tasks

## 1. Banco de Dados (`pgvector`), Relacionamentos e Restauração no `core` (Go)

- [x] 1.1 Criar migração SQL habilitando extensão `pgvector`, coluna/tabela `tsvector` com índice `GIN`, tabela de chunks/embeddings (`model_id`, `dimensions`, índice HNSW) e tabela `document_relations`, verificando aplicação limpa no PostgreSQL.
- [ ] 1.2 Implementar no `core` (Go) movimentação de documentos entre Cadernos preservando histórico, CRUD de relacionamentos cruzados (bloqueando cross-tenant e filtrando por permissão de leitura), diff textual e restauração não destrutiva (`vN+1`), verificando com testes unitários e de integração.

## 2. Workers de Indexação e `search-service` (`Python / FastAPI`)

- [ ] 2.1 Implementar `EmbeddingProvider` abstrato em Python (com provedor local/determinístico de referência e suporte configurável a provedores externos) e consumidor RabbitMQ para chunking e atualização assíncrona de `tsvector` e vetores `pgvector`, verificando com `pytest`.
- [ ] 2.2 Implementar `search-service` (FastAPI em container Docker) com busca textual, por metadados, semântica e híbrida (RRF), sanitização de queries, snippets e filtro estrito por `tenant_id` e `notebook_ids` autorizados, verificando `Zero Leakage` e latência em testes de integração contra PostgreSQL + `pgvector`.

## 3. Evolução do Backoffice HTML5 (`web-backoffice`) e Validação Ponta a Ponta

- [ ] 3.1 Evoluir `web-backoffice` (HTML5 + TypeScript) com leitor responsivo de conteúdo processado, painel de metadados/anexos/download do original, lista de relacionados, comparador visual de versões com botão restaurar, ações em lote e barra de busca global/contextual com filtros, verificando com `pnpm tsc --noEmit`, `pnpm biome check` e `pnpm test`.
- [ ] 3.2 Executar validação ponta a ponta em runtime Docker verificando separação original/processado, diff e restauração `v1 -> v3 -> v4`, busca híbrida `< 1,5s` e `0` vazamentos em Caderno privado.
