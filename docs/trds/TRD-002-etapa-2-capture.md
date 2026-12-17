# TRD-002: Etapa 2 — Capture (`OSKnow Clipper` e Pipeline de Importação de Documentos)

> **Documento de Origem:** [`docs/prds/PRD-003-etapa-2-capture.md`](../prds/PRD-003-etapa-2-capture.md)  
> **Baseline Global:** [`docs/trd.md`](../trd.md)  
> **Depende de:** `TRD-001` (Etapa 1 — Foundation)  
> **Escopo:** Extensão `OSKnow Clipper` (Chrome e Firefox, Manifest V3, cache offline IndexedDB, exportação `.md`) e pipeline assíncrono de importação individual/lote (`.enex`, PDF, `.docx`/`.doc`, `.md`, `.txt`, `.html`) com preservação do arquivo original na `Library` e versionamento automático.

---

## Stack

| Dimensão | Valor |
|---|---|
| Linguagem principal (Clipper) | TypeScript |
| Linguagem principal (Recepção / Orquestração) | Go (Golang) |
| Linguagem principal (Ingestion & Parsing Workers) | Python |
| Runtime / plataforma | WebExtensions (Chrome & Firefox, Manifest V3); Containers Docker (Go + Python) |
| Framework principal | Clipper: React + Tailwind CSS + Vite + DOM/Readability + IndexedDB; Core: Go HTTP; Workers: Python + FastAPI (endpoints internos/status) |
| Banco de dados & Storage | PostgreSQL (jobs de lote, metadados e versões); Filesystem em volume Docker com `StorageAdapter` plugável para S3 (originais e anexos); RabbitMQ (fila de ingestão) |
| Ferramentas de build / pacotes | TypeScript: `pnpm` + `Vite`; Go: `go` toolchain; Python: `uv` / `pip` |

---

## Arquitetura

### Padrão arquitetural

Arquitetura orientada a eventos e pipelines desacoplados:
1. **Camada de Captura (`OSKnow Clipper`):** Extensão Manifest V3 autônoma comunicando-se exclusivamente via HTTPS/REST com o Gateway em Go, com persistência temporária local em **IndexedDB** para resiliência offline.
2. **Camada de Recepção (`Core` em Go):** Recebe capturas e uploads individuais/em lote, valida permissões e limites, persiste o **arquivo original bruto** na `Library` (`StorageAdapter`), detecta duplicidade no Caderno para criar nova versão (`vN+1`) e publica mensagens de processamento no **RabbitMQ**.
3. **Camada de Parsing (`Ingestion Workers` em Python):** Consomem filas do RabbitMQ em containers Docker dedicados, executam parsing isolado por item (`.enex`, PDF, `.docx`/`.doc`, `.md`, `.txt`, `.html`), extraem texto estruturado, anexos/imagens, tags e metadados, e gravam o conteúdo processado de volta na `Library`.

### Estrutura de pastas dominante

```text
OSKnow/
├── src/
│   ├── clipper/              # WebExtension Manifest V3 (Chrome/Firefox): popup, content scripts, Readability, IndexedDB
│   ├── core/                 # Recepção de capturas/uploads, StorageAdapter (Filesystem/S3), controle de lotes e versionamento
│   └── ingestion-workers/    # Workers Python: parsers (.enex, PDF, Word, Markdown), extração de anexos e consumidor RabbitMQ
└── tests/
    ├── unit/                 # Testes de parsers Python, extratores Readability/IndexedDB e regras de deduplicação/versão
    └── integration/          # Testes de fluxo upload -> RabbitMQ -> worker -> Library (Filesystem + PostgreSQL)
```

### Módulos / camadas principais

| Módulo | Responsabilidade |
|---|---|
| `clipper` (TS / React / MV3) | Modos de captura (página, artigo Readability, trecho, elemento, imagem, tabela), preview editável, exportação `.md`, cache offline em IndexedDB e envio autenticado |
| `core` — Ingestão/Upload (Go) | Validação de tamanho/formato e permissão de edição no Caderno, gravação do arquivo original via `StorageAdapter`, deduplicação por URL canônica ou origem/nome para gerar `vN+1`, criação de lote e publicação no RabbitMQ |
| `ingestion-workers` (Python) | Consumo idempotente de filas RabbitMQ, parsing multi-nota `.enex`, extração PDF/Word/Markdown, extração de anexos/imagens, tratamento isolado de falhas por item e envio para DLQ |

---

## Requisitos Não-Funcionais

| Dimensão | Requisito |
|---|---|
| Performance | Aceite imediato de uploads em lote com processamento assíncrono em background; extração progressiva no Clipper respeitando limites configurados por Workspace |
| Disponibilidade / SLA | Retenção 100% garantida no IndexedDB do Clipper em quedas de rede ou expiração de sessão; durabilidade de jobs no RabbitMQ mesmo quando workers Python estiverem temporariamente indisponíveis |
| Escalabilidade | Workers Python stateless escaláveis horizontalmente consumindo filas RabbitMQ com isolamento por item (falha em 1 arquivo do lote não interrompe os demais) |
| Segurança | Validação estrita de tipo MIME/assinatura e tamanho máximo de upload antes do parsing; proteção contra XXE/path traversal em parsers `.enex`/XML e arquivos compactados; envio autenticado respeitando permissões de edição do Caderno |
| Observabilidade | Rastreamento de status por lote e por item (`pendente`, `processando`, `concluído`, `erro`); propagação de `correlation_id` do Gateway → RabbitMQ → Worker Python; métricas de fila e DLQ expostas em `/metrics` |

---

## Dependências Externas

| Serviço / Sistema | Tipo | Constraint relevante | Dono |
|---|---|---|---|
| RabbitMQ | Mensageria Assíncrona | Filas duráveis para ingestão/parsing com `ack` explícito após persistência, retry controlado e Dead Letter Queue (DLQ) | Infraestrutura |
| StorageAdapter (Filesystem / S3) | Armazenamento de Objetos | Arquivos originais e anexos gravados de forma imutável e separada do texto processado; limite de tamanho por upload validado antes da gravação | Infraestrutura |
| Navegadores Chrome e Firefox | Plataforma WebExtensions | Compatibilidade estrita com Manifest V3 (service worker / background script, Content Scripts e IndexedDB) | Externo |

---

## Padrões

### Testes

| Item | Valor |
|---|---|
| Framework | TypeScript: `Vitest`; Go: `go test`; Python: `pytest` |
| Comando completo | TS: `pnpm test`; Go: `go test ./...`; Python: `pytest` |
| Cobertura mínima | Cobertura obrigatória de parsers (`.enex`, PDF, Word, `.md`), regras de versionamento e falhas parciais de lote |
| Estratégia | Fixtures reais e corrompidas/criptografadas para cada parser Python; mocks de API/rede para testar retenção offline no IndexedDB; testes de integração com RabbitMQ e PostgreSQL em containers |

### Estilo de código

- **Linter:** TS: `Biome`; Go: `golangci-lint` / `go vet`; Python: `Ruff`
- **Formatter:** TS: `Biome`; Go: `gofmt`; Python: `Ruff`
- **Convenções de nomenclatura:** Padrões idiomáticos de cada linguagem (`snake_case` em Python, `camelCase`/`PascalCase` em TS, `MixedCaps` em Go)

### Error handling

Falhas em parsing (PDF protegido por senha, `.enex` malformado, formato inválido) devem falhar isoladamente no nível do item do lote, registrando motivo legível ao usuário e encaminhando mensagens irrecuperáveis para DLQ sem travar o worker nem corromper o lote.

### Logging

- **Formato:** JSON estruturado com `correlation_id`, `batch_id` e `item_id`
- **Nível padrão:** `INFO` em produção, `DEBUG` em desenvolvimento
- **Restrição de segurança:** Nunca registrar conteúdo integral de documentos privados ou cookies/tokens nos logs de parsing

### Autenticação / autorização

- O `Clipper` utiliza sessão autenticada válida (ou fluxo de login no popup/Backoffice) e exibe apenas Cadernos onde o usuário possui permissão `Leitura e Edição`.
- Uploads de importação no Backoffice validam permissão de edição no Caderno de destino no `Core` (Go) antes de gravar o original ou enfileirar no RabbitMQ.

---

## Decisões Globais (ADRs)

| # | Título | Data | Status | Link |
|---|---|---|---|---|
| 0001 | Definição da Stack em 3 Ambientes, Microsserviços em Docker e Backoffice HTML5 | 2026-12-17 | ACEITO | [0001-stack-microsservicos-e-backoffice.md](../decisions/0001-stack-microsservicos-e-backoffice.md) |
| 0002 | Persistência, Mensageria, Motor de Busca/Embeddings, Orquestração e Observabilidade | 2026-12-17 | ACEITO | [0002-persistencia-mensageria-busca-e-observabilidade.md](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md) |
| 0003 | Modelo de Dados, Multi-Tenant, Sessão, Perfis de Acesso, Versionamento e Licença | 2026-12-17 | ACEITO | [0003-modelo-dados-multitenant-sessao-e-licenca.md](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md) |
