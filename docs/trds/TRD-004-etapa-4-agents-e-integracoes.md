# TRD-004: Etapa 4 — Agents & Integrations (`REST API Pública` e `MCP Server`)

> **Documento de Origem:** [`docs/prds/PRD-005-etapa-4-agents-e-integracoes.md`](../prds/PRD-005-etapa-4-agents-e-integracoes.md)  
> **Baseline Global:** [`docs/trd.md`](../trd.md)  
> **Depende de:** `TRD-001` (Etapa 1) e `TRD-003` (Etapa 3)  
> **Escopo:** Dois perfis distintos de acesso programático (API Keys de Workspace para REST API e Tokens MCP granulares por Usuário/Tenant/Coleção/Caderno com separação leitura vs. escrita), contratos públicos REST e 6 ferramentas padronizadas no `MCP Server` (`FastMCP`) com proveniência e versão.

---

## Stack

| Dimensão | Valor |
|---|---|
| Linguagem principal (Gateway / Gestão de Credenciais / REST Pública) | Go (Golang) |
| Linguagem principal (MCP Server) | Python (`FastMCP`) |
| Linguagem principal (UI de Gestão de Chaves/Tokens) | HTML5 + TypeScript (Backoffice) |
| Runtime / plataforma | Containers Docker separados (Go Gateway/Core + Python `FastMCP` + Python `FastAPI` Search) |
| Framework principal | Python: `FastMCP` (Model Context Protocol); Go: stdlib HTTP / middleware de API Key e Token |
| Banco de dados | PostgreSQL (armazenamento de hashes de API Keys, Tokens MCP, escopos por Coleção/Caderno, expiração e último uso) |
| Ferramentas de build / pacotes | Python: `uv` / `pip`; Go: `go` toolchain; TS: `pnpm` + `Vite` |

---

## Arquitetura

### Padrão arquitetural

Arquitetura de **fronteira programática dupla com validação centralizada e princípio do menor privilégio**:
1. **Canal REST API (Sistemas Externos):** Autenticado no Gateway em **Go** via **API Keys** vinculadas ao `Tenant/Workspace` com escopos de API explícitos (leitura, busca, ingestão).
2. **Canal MCP Server (Consumidores/Clientes MCP Externos):** Servidor **`FastMCP`** em **Python** executado em container Docker dedicado, autenticado por **Tokens MCP** vinculados ao par `(Usuário, Tenant/Workspace)`.
3. **Resolução Dinâmica de Escopo (Interseção):** Em toda chamada MCP, o Gateway/Auth em Go (ou serviço de autorização) calcula a **interseção dinâmica** entre as permissões atuais do Usuário, os escopos explícitos do Token MCP (Coleções/Cadernos permitidos) e o tipo de operação (`leitura` vs. `escrita`). Por padrão, tokens MCP nascem `somente leitura`.
4. **Proveniência Obrigatória:** Toda resposta REST/MCP inclui metadados de rastreabilidade (`document_id`, `version`, `title`, `collection`, `notebook`, `source_origin`).

### Estrutura de pastas dominante

```text
OSKnow/
├── src/
│   ├── gateway/              # Middleware de validação de API Keys (REST), rate/payload bounds e roteamento
│   ├── auth/                 # Emissão (exibição única), hashing, rotação e revogação de API Keys e Tokens MCP
│   ├── mcp-server/           # FastMCP: 6 ferramentas MCP, validação de escopo/leitura-escrita e formatação compacta
│   └── web-backoffice/       # Telas HTML5 para gestão de API Keys (Admin) e Tokens MCP (Usuário/Admin)
└── tests/
    ├── unit/                 # Testes de interseção de escopos, bloqueio leitura vs. escrita e mascaramento de segredos
    └── integration/          # Testes de conformidade MCP (6 ferramentas), rejeição cruzada API Key <-> MCP e revogação imediata
```

### Módulos / camadas principais

| Módulo | Responsabilidade |
|---|---|
| `auth` — Credenciais Programáticas (Go) | Geração com exibição única do segredo em texto claro, armazenamento exclusivo por hash criptográfico, prefixo identificador, rotação e revogação imediata |
| `gateway` — REST API Pública (Go) | Validação de API Keys de Workspace, verificação de escopos de API e exposição dos endpoints REST equivalentes |
| `mcp-server` (Python / `FastMCP`) | Exposição das ferramentas `list_collections`, `search_knowledge`, `search_by_collection`, `get_document`, `get_document_content` e `get_related_documents`, com validação fail-closed de escopo |
| `web-backoffice` (HTML5 + TS) | Interface para criação/rotação/revogação de API Keys (Administradores) e Tokens MCP granulares (Usuários/Administradores) |

---

## Requisitos Não-Funcionais

| Dimensão | Requisito |
|---|---|
| Performance | Latência de resposta das ferramentas MCP de busca/recuperação `p95 <= 1,5s` (mínimo aceitável `<= 2,5s`); respostas compactas e paginadas para otimizar contexto |
| Disponibilidade / SLA | Revogação de API Key, Token MCP ou remoção de permissão do Usuário no Caderno com efeito **imediato** na próxima requisição |
| Escalabilidade | `mcp-server` (`FastMCP`) e `gateway` stateless escaláveis em containers Docker; paginação e limites máximos por chamada |
| Segurança | **Separação estrita** entre API Keys (REST) e Tokens MCP (uso cruzado rejeitado); tokens MCP `somente leitura` por padrão; armazenamento exclusivo de hashes (nunca segredo em texto claro no banco); exibição única na criação; 0 vazamentos entre Coleções/Cadernos ou Workspaces; sanitização contra vazamento de tokens em logs ou saídas de ferramentas |
| Observabilidade | Registro de `last_used_at` por credencial; logs JSON estruturados com `correlation_id` e prefixo mascarado da credencial (jamais o token completo) |

---

## Dependências Externas

| Serviço / Sistema | Tipo | Constraint relevante | Dono |
|---|---|---|---|
| Clientes Compatíveis com MCP | Consumidores Externos | Conformidade estrita com o protocolo Model Context Protocol exposto via `FastMCP` | Externo |
| Sistemas e Automações REST | Consumidores Externos | Consumo exclusivo via REST API autenticada por API Key de Workspace; acesso direto ao PostgreSQL é proibido | Externo |
| PostgreSQL + `Search Service` | Dependência Interna | `mcp-server` consulta o `Core`/`Search` via contratos internos autorizados, nunca diretamente no banco sem verificação de escopo | Infraestrutura / Interno |

---

## Padrões

### Testes

| Item | Valor |
|---|---|
| Framework | Python: `pytest`; Go: `go test`; TS: `Vitest` |
| Comando completo | Python: `pytest`; Go: `go test ./...`; TS: `pnpm test` |
| Cobertura mínima | 100% das 6 ferramentas MCP testadas quanto a contrato, proveniência e bloqueio de escopo/escrita |
| Estratégia | Testes unitários de interseção de permissões; testes de integração validando rejeição cruzada (`API Key` no MCP e `Token MCP` na REST), revogação dinâmica de permissão do usuário e omissão de relacionados fora de escopo |

### Estilo de código

- **Linter:** Python: `Ruff`; Go: `golangci-lint` / `go vet`; TS: `Biome`
- **Formatter:** Python: `Ruff`; Go: `gofmt`; TS: `Biome`
- **Convenções de nomenclatura:** Nomes de ferramentas MCP em `snake_case` conforme contratos em `ARCH-001`

### Error handling

Design **fail-closed**: credencial expirada, revogada, fora de escopo ou tentativa de escrita com token `somente leitura` retornam erro estruturado imediato (`401`/`403` na REST; erro MCP padronizado) sem revelar metadados ou existência de Coleções/Cadernos restritos. Solicitação de versão inexistente retorna erro claro de versão não encontrada.

### Logging

- **Formato:** JSON estruturado com `correlation_id`, `credential_prefix` e `scope_check`
- **Nível padrão:** `INFO` em produção, `DEBUG` em desenvolvimento
- **Restrição de segurança:** Sanitização absoluta — tokens completos e API Keys jamais podem aparecer em logs, traces ou payloads de erro

### Autenticação / autorização

- **Perfil 1 (REST API):** `API Key` vinculada ao `Tenant/Workspace` + escopos de API.
- **Perfil 2 (MCP Server):** `Token MCP` vinculado a `(Usuário, Tenant/Workspace)` + interseção dinâmica com permissões do usuário + escopo por `Coleção/Caderno` + separação `somente leitura` vs. `leitura e escrita`.

---

## Decisões Globais (ADRs)

| # | Título | Data | Status | Link |
|---|---|---|---|---|
| 0001 | Definição da Stack em 3 Ambientes, Microsserviços em Docker e Backoffice HTML5 | 2026-12-17 | ACEITO | [0001-stack-microsservicos-e-backoffice.md](../decisions/0001-stack-microsservicos-e-backoffice.md) |
| 0002 | Persistência, Mensageria, Motor de Busca/Embeddings, Orquestração e Observabilidade | 2026-12-17 | ACEITO | [0002-persistencia-mensageria-busca-e-observabilidade.md](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md) |
| 0003 | Modelo de Dados, Multi-Tenant, Sessão, Perfis de Acesso, Versionamento e Licença | 2026-12-17 | ACEITO | [0003-modelo-dados-multitenant-sessao-e-licenca.md](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md) |
