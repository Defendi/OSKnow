# Design

## Context

Ver `proposal.md` para motivação. A Etapa 3 implementa a `OSKnow Library` avançada e o `OSKnow Search` sobre `PostgreSQL + pgvector`, `RabbitMQ` e `EmbeddingProvider` plugável (`ADR-0002` e `ADR-0003`), mantendo o `Backoffice HTML5` conectado exclusivamente ao `gateway` em Go.

## Goals / Non-Goals

**Goals:**
- Garantir latência `p95 <= 1,0s` (máx. `2,0s`) na busca híbrida com `Zero Leakage` de permissões;
- Desacoplar a geração de embeddings via interface `EmbeddingProvider` registrando `model_id` e `dimensions`;
- Disponibilizar diff textual e restauração não destrutiva (`vN+1`) no `core` (Go) e `web-backoffice`.

**Non-Goals:**
- Exposição de API Keys REST e servidor `FastMCP` para consumidores externos — `etapa-4-agents-integracoes`;
- Chat conversacional com LLM embutido no OSKnow;
- Edição colaborativa em tempo real com múltiplos cursores.

## Decisions

1. **Busca Híbrida via PostgreSQL FTS (`tsvector`/`GIN`) + `pgvector` (HNSW) com RRF:**
   - *Racional:* Unifica busca lexical e semântica no mesmo banco transacional, garantindo consistência com `tenant_id` e `caderno_ids` autorizados na própria query SQL.
   - *Alternativa considerada:* Cluster Elasticsearch + Qdrant dedicados — rejeitada na `ADR-0002` pelo alto overhead operacional inicial.
2. **Autorização pré-resolvida no Core e aplicada no SQL do Search:**
   - *Racional:* O `gateway`/`core` (Go) resolve os `notebook_ids` autorizados do usuário e envia ao `search-service` (Python), que injeta `WHERE tenant_id = $1 AND notebook_id = ANY($2)` tanto no ramo FTS quanto no ramo vetorial antes da fusão RRF.
3. **`EmbeddingProvider` plugável e indexação assíncrona via RabbitMQ:**
   - *Racional:* Evita travar criação/importação se o modelo de embeddings estiver lento ou indisponível, mantendo o documento pesquisável por FTS imediatamente.

## Risks / Trade-offs

- **Filtro de permissão em bibliotecas com muitos Cadernos degradar índice vetorial HNSW** → Mitigar com índices compostos por `tenant_id` e testes de integração/plano de query (`EXPLAIN ANALYZE`) para validar `p95 <= 1,0s`.
- **Divergência de idioma em embeddings** → Mitigar combinando FTS (configurado para PT/EN) com busca vetorial via RRF.
