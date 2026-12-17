# ADR-0002 — Persistência, Mensageria, Motor de Busca/Embeddings, Orquestração e Observabilidade

## Metadados
- **Status:** ACEITO
- **Data:** 2026-12-17
- **Autores / Decisores:** Arquiteto, Tech Lead
- **Issue do Jira:** [OSK](https://mygotryx.atlassian.net/jira/software/projects/OSK/boards/74)
- **Substitui:** —

---

## 1. Contexto
Com a definição da stack em 3 ambientes (`ADR-0001`: HTML5 + TypeScript no Frontend, Go no Backend Core/Gateway/Gerenciamento e Python `FastAPI` + `FastMCP` na Ingestão/Search/MCP em containers Docker), permaneciam em aberto as decisões estruturantes de infraestrutura e plataforma listadas em `ARCH-001`:
- Banco de dados relacional e estratégia de armazenamento de arquivos/anexos originais (`OSKnow Library`);
- Fila de processamento assíncrono entre os microsserviços Go e Python;
- Motor de busca textual, busca vetorial e estratégia de embeddings (`OSKnow Search`);
- Padrão de orquestração de containers e observabilidade distribuída.

O ambiente de servidor já disponibiliza **RabbitMQ** em operação, e o projeto prioriza simplicidade operacional sem abrir mão de desacoplamento e extensibilidade open source.

---

## 2. Declaração do Problema
Quais tecnologias de persistência, armazenamento de arquivos, mensageria assíncrona, motor de busca híbrida/embeddings, orquestração Docker e observabilidade devem ser adotadas para sustentar a plataforma OSKnow de forma coesa, segura e evolutiva?

---

## 3. Decisão

### 3.1 Banco de Dados Relacional e Vetorial — PostgreSQL + `pgvector`
- **Banco de Dados Relacional:** Adotaremos **PostgreSQL** como banco relacional único e canônico para entidades do `OSKnow Core` e metadados estruturados da `OSKnow Library` (usuários, permissões, documentos, Cadernos, coleções, tags, versionamento e estado de jobs).
- **Armazenamento Vetorial:** Quando houver necessidade de vetores para busca semântica, utilizaremos a extensão **`pgvector`** no próprio PostgreSQL (com suporte a índices vetoriais como HNSW), mantendo os embeddings em tabelas/colunas dedicadas separadas do conteúdo original.

### 3.2 Armazenamento de Arquivos Originais (`OSKnow Library`) — Filesystem Plugável com Suporte a S3
- **Padrão Inicial:** Arquivos brutos capturados, anexos, imagens e documentos importados (`.enex`, PDF, `.docx`/`.doc`, `.md`, etc.) serão armazenados em **Filesystem (volume Docker persistente)** com endereçamento imutável por hash/ID e metadados referenciados no PostgreSQL.
- **Abstração Plugável (`StorageAdapter`):** Todo acesso a arquivos originais e anexos ocorrerá por meio de uma interface abstrata de armazenamento de objetos, permitindo alternar por configuração para **Amazon S3 ou buckets compatíveis (S3-compatible)** sem alterar a lógica de domínio do `Core` ou dos workers Python.

### 3.3 Fila Assíncrona — RabbitMQ
- Adotaremos o **RabbitMQ** (já existente no ambiente do servidor) como broker de mensageria assíncrona entre os microsserviços **Go (`Core`)** e **Python (`Ingestion & Search`)**.
- O fluxo de ingestão, parsing de importações em lote, geração de embeddings e reindexação utilizará filas dedicadas com confirmação explícita (`ack`/`nack`), políticas de retry e **Dead Letter Queues (DLQ)** para isolamento de falhas.

### 3.4 Motor de Busca e Estratégia de Embeddings (`OSKnow Search`)
- **Busca Híbrida Unificada (PostgreSQL FTS + `pgvector`):** O serviço `OSKnow Search` (Python/FastAPI) utilizará **PostgreSQL Full-Text Search (FTS)** (com `tsvector`, índices `GIN` e suporte multi-idioma) combinado com **busca vetorial via `pgvector`**, consolidando resultados por ranking híbrido (ex.: *Reciprocal Rank Fusion* — RRF) e filtros estruturados (Caderno, tags, origem, permissões).
- **Interface Abstrata de Busca:** O repositório de busca será isolado atrás de uma interface de serviço, permitindo evoluir para um motor dedicado externo no futuro caso o volume exija, sem quebrar os contratos REST ou `FastMCP`.
- **Estratégia de Embeddings Desacoplada (`EmbeddingProvider`):** A geração de embeddings será encapsulada por um adaptador plugável no serviço Python, suportando modelos locais/open-source (ex.: modelos executados localmente sem dependência de API externa) ou provedores externos configuráveis via variáveis de ambiente. Cada vetor armazenado registrará identificador do modelo e dimensão para permitir reindexação controlada.

### 3.5 Orquestração e Observabilidade
- **Orquestração de Containers:** Adotaremos **Docker Compose** como definição padrão de composição e rede isolada entre os containers (Frontend/Backoffice, microsserviços Go, API de Gerenciamento, microsserviços Python, PostgreSQL/`pgvector` e RabbitMQ), com `healthcheck` declarativo em todos os serviços e integração operacional com a **API de Gerenciamento de Microsserviços (Go)**.
- **Observabilidade Padronizada:**
  - **Health & Métricas:** Todos os microsserviços Go e Python devem expor endpoints padronizados `/health` (liveness/readiness verificando dependências críticas como PostgreSQL e RabbitMQ) e `/metrics` (formato Prometheus/OpenMetrics), agregados pela API de Gerenciamento de Microsserviços.
  - **Logs Estruturados:** Saída em **JSON estruturado** para `stdout`/`stderr` com propagação obrigatória de `correlation_id` / `request_id` através de chamadas HTTP e mensagens RabbitMQ, aplicando sanitização estrita de tokens, credenciais e segredos.
  - **Tracing Distribuído:** Instrumentação compatível com **OpenTelemetry (OTel)** habilitável por configuração para rastreamento ponta a ponta entre Gateway (Go), RabbitMQ e Workers/Search (Python).

---

## 4. Alternativas Consideradas

### Alternativa A: Motor de busca e banco vetorial dedicados desde o início (ex.: Elasticsearch/OpenSearch + Qdrant)
- **Prós:** Recursos avançados de busca distribuída e sharding horizontal nativo para escalas muito elevadas.
- **Contras:** Aumenta significativamente a pegada de memória/CPU, a complexidade de sincronização transacional entre banco relacional e índices externos, e o custo operacional no servidor.
- **Razão da rejeição:** O conjunto **PostgreSQL FTS + `pgvector`** atende com alta confiabilidade, consistência transacional e baixo overhead operacional à escala inicial e intermediária do OSKnow, mantendo abstração para troca futura se necessário.

### Alternativa B: Armazenamento de arquivos diretamente em S3 obrigatório ou em BLOBs no PostgreSQL
- **Prós:** S3 nativo simplifica multi-instância; BLOBs centralizam backup no banco.
- **Contras:** Exigir S3 obrigatório adiciona dependência externa desnecessária para instalações locais/self-hosted; armazenar arquivos grandes como BLOBs degrada performance e backups do PostgreSQL.
- **Razão da rejeição:** O modelo **Filesystem (volume Docker) por padrão com adaptador plugável para S3** oferece simplicidade imediata em self-hosting e caminho limpo para cloud/escalabilidade.

### Alternativa C: Mensageria via Redis Streams / Kafka
- **Prós:** Alta vazão (Kafka) ou baixa latência em memória (Redis).
- **Contras:** Introduziria um novo componente de infraestrutura redundante, já que o **RabbitMQ** já está provisionado e operando no ambiente do servidor.
- **Razão da rejeição:** Reutilizar o RabbitMQ existente reduz complexidade operacional e oferece recursos maduros de roteamento, ACKs e DLQ.

---

## 5. Consequências

### Impactos Positivos
- **Consolidação de infraestrutura:** Um único banco (`PostgreSQL` + `pgvector`) cobre dados relacionais, metadados, busca textual e busca vetorial, reduzindo pontos de falha e sincronização.
- **Reaproveitamento imediato do servidor:** Integração direta com o **RabbitMQ** já disponível no ambiente.
- **Portabilidade de armazenamento e embeddings:** Adaptadores plugáveis para S3 e provedores de embeddings preservam a independência tecnológica e de fornecedores externos.
- **Operação visível e auditável:** `/health`, `/metrics`, logs JSON com `correlation_id` e suporte a OpenTelemetry dão visibilidade completa à API de Gerenciamento de Microsserviços.

### Impactos Negativos e Custos
- **Carga concentrada no PostgreSQL:** Em volumes muito altos de ingestão ou milhões de vetores, será necessário tuning de índices HNSW/`GIN` ou eventual migração do adaptador de busca para motor dedicado.
- **Gestão de volumes no Filesystem:** Enquanto o adaptador padrão em volume Docker estiver ativo, backups e eventual replicação multi-nó exigirão atenção ao volume compartilhado até a adoção de S3.
- **Disciplina de contratos em mensageria:** Mensagens no RabbitMQ exigirão versionamento de payload e tratamento idempotente nos consumidores Python.

---

## 6. Referências e Links
- Decisão de Stack: `docs/decisions/0001-stack-microsservicos-e-backoffice.md`
- Arquitetura Conceitual: `docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md`
- Documento de Requisitos Técnicos: `docs/trd.md`
- PRD Mestre: `docs/prds/PRD-001-visao-e-requisitos-osknow.md`
