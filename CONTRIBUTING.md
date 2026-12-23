# Contribuindo para o OSKnow

Obrigado pelo interesse em contribuir com o **OSKnow**! Este guia descreve a estrutura do repositório, os padrões de código e commit, e como executar os testes antes de abrir um Pull Request.

---

## Estrutura do Monorepo

```text
OSKnow/
├── docker-compose.yml          # Orquestração completa dos serviços
├── .env.example                # Modelo de variáveis de ambiente
├── migrations/                 # Migrações SQL do PostgreSQL (pgvector)
├── services/                   # Microsserviços backend (Go e Python)
│   ├── shared/                 # Pacotes Go compartilhados (config, health, audit, storage, etc.)
│   ├── gateway/                # API Gateway, auth/sessão, rate limit e roteamento (Go)
│   ├── auth/                   # Autenticação local, SSO Google OIDC e API Keys (Go)
│   ├── core/                   # Domínio multi-tenant, cadernos, versões e library (Go)
│   ├── management-api/         # Health agregado, métricas e gestão de filas/DLQ (Go)
│   ├── audit-service/          # Consumidor assíncrono de trilha de auditoria (Go)
│   ├── ingestion-workers/      # Workers de parsing e ingestão assíncrona (Python)
│   ├── search-service/         # Busca híbrida FTS + pgvector e embeddings (Python)
│   └── mcp-server/             # Servidor MCP via FastMCP (Python)
├── web/                        # Backoffice Web HTML5 + TypeScript (Vite + Nginx)
├── src/clipper/                # Extensão de navegador Chrome/Firefox (React + TS + Vite)
└── docs/                       # Documentação técnica, PRDs, TRDs e ADRs
```

---

## Padrão de Commits

Utilizamos o padrão **Conventional Commits**:

- `feat(<escopo>): ...` — nova funcionalidade
- `fix(<escopo>): ...` — correção de bug
- `docs(<escopo>): ...` — alteração em documentação
- `refactor(<escopo>): ...` — refatoração sem alteração de comportamento
- `test(<escopo>): ...` — adição ou ajuste de testes
- `chore(<escopo>): ...` — manutenção, build, dependências

Exemplos:
```text
feat(gateway): add workspace-scoped rate limiter
fix(search-service): handle empty embedding query gracefully
docs(readme): update self-hosting quickstart instructions
```

---

## Como Executar os Testes

### 1. Microsserviços Go (`services/`)

Recomendamos executar com Go `>= 1.26` (ou via container oficial `golang:1.26-alpine`):

```bash
docker run --rm --network osknow_osknow-net \
  -v "$(pwd)/services:/src" -w /src \
  -e DATABASE_URL="postgres://osknow:osknow_dev_password@postgres:5432/osknow?sslmode=disable" \
  -e RABBITMQ_URL="amqp://osknow:osknow_dev_pass@rabbitmq:5672/" \
  golang:1.26-alpine sh -c "go vet ./... && go test ./shared/... ./audit-service/... ./auth/... ./core/... ./gateway/... ./management-api/..."
```

Para auditoria de vulnerabilidades:
```bash
docker run --rm -v "$(pwd)/services:/src" -w /src golang:1.26-alpine \
  sh -c "go install golang.org/x/vuln/cmd/govulncheck@latest && govulncheck ./..."
```

### 2. Serviços Python (`ingestion-workers`, `search-service`, `mcp-server`)

Em cada diretório de serviço Python (utilizando `uv` ou `pytest`):

```bash
cd services/search-service
uv run pytest
```

Ou via Docker após construir as imagens:
```bash
docker compose run --rm search-service pytest
docker compose run --rm ingestion-workers pytest
docker compose run --rm mcp-server pytest
```

### 3. Frontend Web (`web/`) e Extensão Clipper (`src/clipper/`)

```bash
# Backoffice Web
cd web
pnpm install
pnpm run typecheck
pnpm run lint
pnpm run test
pnpm run build

# Extensão OSKnow Clipper (Chrome e Firefox)
cd src/clipper
pnpm install
pnpm run typecheck
pnpm run lint
pnpm run test
pnpm run package
```

---

## Fluxo de Pull Requests

1. Crie uma branch a partir de `main` (`feat/minha-feature` ou `fix/meu-fix`).
2. Mantenha mudanças pequenas, focadas e acompanhadas de testes unitários/integração.
3. Garanta que **todos** os linters, checagens de tipo, `go vet`, `govulncheck` e suítes de teste passam sem erros.
4. Nunca inclua segredos, tokens, arquivos `.env` ou credenciais OAuth no commit.
5. Abra o Pull Request descrevendo o problema, a solução aplicada e como validar.
