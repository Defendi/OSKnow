# TRD-003: Etapa 3 — Knowledge (`OSKnow Library`, `OSKnow Search` e Experiência Completa em Cadernos)

> **Documento de Origem:** [`docs/prds/PRD-004-etapa-3-knowledge.md`](../prds/PRD-004-etapa-3-knowledge.md)  
> **Baseline Global:** [`docs/trd.md`](../trd.md)  
> **Depende de:** `TRD-001` (Etapa 1) e `TRD-002` (Etapa 2)  
> **Escopo:** Gestão completa da `OSKnow Library` (original vs. processado, anexos, relacionamentos, diff e restauração não destrutiva `vN+1`), motor `OSKnow Search` híbrido (`PostgreSQL FTS + pgvector` + embeddings plugáveis) e evolução completa do Backoffice HTML5 em Cadernos.

---

## Stack

| Dimensão | Valor |
|---|---|
| Linguagem principal (Search & Indexação) | Python (`FastAPI`) |
| Linguagem principal (Library / Relacionamentos / Versões) | Go (Golang) |
| Linguagem principal (Backoffice HTML5) | HTML5 + TypeScript |
| Runtime / plataforma | Containers Docker (Go + Python + PostgreSQL) |
| Framework principal | Python: `FastAPI`; Go: stdlib HTTP / router leve; Frontend: HTML5 + TypeScript |
| Banco de dados & Motor de Busca | **PostgreSQL + `pgvector`** (FTS `tsvector`/`GIN` + vetores HNSW + ranking híbrido RRF); `StorageAdapter` (Filesystem / S3) para originais e anexos; RabbitMQ para indexação assíncrona |
| Ferramentas de build / pacotes | Python: `uv` / `pip`; Go: `go` toolchain; TS: `pnpm` + `Vite` |

---

## Arquitetura

### Padrão arquitetural

Arquitetura de **consulta híbrida desacoplada e autorizada por contexto**:
1. **Indexação Assíncrona:** Toda criação, edição, recaptura, importação ou restauração de versão publica evento no **RabbitMQ** para os workers Python atualizarem índices textuais (`tsvector`) e vetoriais (`pgvector`) através do adaptador **`EmbeddingProvider`** plugável.
2. **Motor `OSKnow Search` (Python/FastAPI):** Executa consultas textuais, por metadados, semânticas e híbridas (fusão via *Reciprocal Rank Fusion* — RRF), aplicando **obrigatoriamente** o filtro de `tenant_id` e a lista de `caderno_ids` autorizados pelo `Core` (Go) diretamente na query SQL/vetorial (**Zero Leakage**).
3. **Gestão da `Library` & Backoffice HTML5:** Separação explícita entre visualização do conteúdo processado, download de anexos/originais, navegação em relacionamentos cruzados, diff textual entre versões e restauração não destrutiva (`vN+1`).

### Estrutura de pastas dominante

```text
OSKnow/
├── src/
│   ├── core/                 # Movimentação de documentos, vínculos/relacionamentos, diff e restauração vN+1
│   ├── search-service/       # FastAPI: busca textual (FTS), metadados, vetorial (pgvector), híbrida (RRF) e EmbeddingProvider
│   ├── ingestion-workers/    # Workers Python: chunking e geração assíncrona de embeddings via RabbitMQ
│   └── web-backoffice/       # UI completa em Cadernos: leitor, anexos, relacionados, histórico/diff e busca avançada
└── tests/
    ├── unit/                 # Testes de RRF, sanitização de queries, EmbeddingProvider, diff e restauração vN+1
    └── integration/          # Testes de busca híbrida com PostgreSQL + pgvector e validação de Zero Leakage entre permissões
```

### Módulos / camadas principais

| Módulo | Responsabilidade |
|---|---|
| `core` — Library & Versões (Go) | Movimentação entre Cadernos do mesmo Workspace preservando histórico, vínculos direcionados/bidirecionais entre documentos, cálculo/serviço de histórico e restauração não destrutiva (`vN+1`) |
| `search-service` (Python/FastAPI) | Endpoints internos de busca textual, metadados, semântica e híbrida (RRF), geração de snippets com destaque e filtragem estrita por permissões de Coleção/Caderno |
| `EmbeddingProvider` (Python) | Interface abstrata plugável para geração de vetores (modelos locais/open-source ou provedores externos), registrando modelo e dimensão nos metadados do índice |
| `web-backoffice` (HTML5 + TS) | Barra de busca global e contextual, leitor limpo, download do original/anexos, painel de relacionados, comparador visual de versões e ações em lote |

---

## Requisitos Não-Funcionais

| Dimensão | Requisito |
|---|---|
| Performance | Latência de resposta da busca híbrida no Backoffice `p95 <= 1,0s` (máximo aceitável `<= 2,0s`); documentos recém-ingeridos encontráveis imediatamente via busca textual/metadados mesmo antes da conclusão do vetor semântico |
| Disponibilidade / SLA | Cobertura de indexação `>= 99%` (meta `100%`) dos documentos válidos; indexação assíncrona via RabbitMQ sem bloquear operações de leitura/escrita |
| Escalabilidade | Índices `GIN` (FTS) e `HNSW` (`pgvector`) no PostgreSQL; serviços `search-service` stateless escaláveis em containers Docker |
| Segurança | **Zero Leakage** em buscas e relacionamentos: consultas filtradas por `tenant_id` e permissões efetivas de leitura diretamente no banco; sanitização de operadores/caracteres especiais em queries de busca para evitar erros ou SQL injection; bloqueio de vínculos entre Workspaces distintos |
| Observabilidade | Métricas de latência de busca, fila de indexação/embeddings e taxa de erros expostas em `/metrics`; logs JSON com `correlation_id` |

---

## Dependências Externas

| Serviço / Sistema | Tipo | Constraint relevante | Dono |
|---|---|---|---|
| PostgreSQL (`FTS` + `pgvector`) | Banco e Motor de Busca | Suporte a `tsvector`/GIN (configuração de idioma PT/EN) e extensão `pgvector`; registro de `model_id` e `dimensions` por vetor | Infraestrutura |
| Provedor de Embeddings (`EmbeddingProvider`) | Adaptador Plugável | Desacoplado por interface; se provedor externo for configurado, respeitar rate limits e timeouts sem bloquear busca textual | Configurável (Local/Externo) |
| RabbitMQ | Mensageria Assíncrona | Fila dedicada de indexação e reindexação com `ack` explícito e DLQ | Infraestrutura |

---

## Padrões

### Testes

| Item | Valor |
|---|---|
| Framework | Python: `pytest`; Go: `go test`; TS: `Vitest` |
| Comando completo | Python: `pytest`; Go: `go test ./...`; TS: `pnpm test` |
| Cobertura mínima | Cobertura integral de filtros de permissão na busca (Zero Leakage), restauração `vN+1` e fusão híbrida |
| Estratégia | Testes unitários com `EmbeddingProvider` determinístico/mockado; testes de integração reais contra PostgreSQL + `pgvector` em container verificando FTS, busca vetorial, RRF e isolamento de permissões |

### Estilo de código

- **Linter:** Python: `Ruff`; Go: `golangci-lint` / `go vet`; TS: `Biome`
- **Formatter:** Python: `Ruff`; Go: `gofmt`; TS: `Biome`
- **Convenções de nomenclatura:** Padrões idiomáticos de cada linguagem; consultas SQL parametrizadas obrigatoriamente

### Error handling

Consultas com sintaxe de busca malformada ou caracteres especiais são sanitizadas e convertidas em busca literal segura sem gerar erro `500`. Falha temporária no `EmbeddingProvider` degrada graciosamente para busca textual (`FTS`) enquanto o vetor permanece na fila de retentativa.

### Logging

- **Formato:** JSON estruturado com `correlation_id`
- **Nível padrão:** `INFO` em produção, `DEBUG` em desenvolvimento
- **Restrição de segurança:** Não registrar conteúdo completo de documentos ou vetores brutos em logs de produção

### Autenticação / autorização

O Gateway/Core (Go) resolve o conjunto exato de `Coleções` e `Cadernos` autorizados para leitura pelo usuário autenticado e repassa o contexto validado ao `search-service` (Python). O mesmo filtro de autorização aplica-se à listagem de documentos relacionados.

---

## Decisões Globais (ADRs)

| # | Título | Data | Status | Link |
|---|---|---|---|---|
| 0001 | Definição da Stack em 3 Ambientes, Microsserviços em Docker e Backoffice HTML5 | 2026-12-17 | ACEITO | [0001-stack-microsservicos-e-backoffice.md](../decisions/0001-stack-microsservicos-e-backoffice.md) |
| 0002 | Persistência, Mensageria, Motor de Busca/Embeddings, Orquestração e Observabilidade | 2026-12-17 | ACEITO | [0002-persistencia-mensageria-busca-e-observabilidade.md](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md) |
| 0003 | Modelo de Dados, Multi-Tenant, Sessão, Perfis de Acesso, Versionamento e Licença | 2026-12-17 | ACEITO | [0003-modelo-dados-multitenant-sessao-e-licenca.md](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md) |
