# Regras de Engenharia para Projetos Python

## 1. Toolchain Padrão
- **Gerenciador de Pacotes & Ambiente:** `uv` (`Python >= 3.10`, `pyproject.toml` / `uv.lock`).
- **Frameworks Principais:** `FastAPI` (APIs e Search) e `FastMCP` (MCP Server).
- **Linter & Formatter:** `ruff check .` e `ruff format --check .`.
- **Type Checker:** Type hints estritos (`mypy` / `pyright` quando configurado).
- **Test Runner:** `pytest` (testes unitários e de integração herméticos).
- **Auditoria de Segurança:** `pip-audit` (via `uv` ou ambiente virtual).

## 2. Padrões de Código
- **Validação em Runtime:** Usar `Pydantic` v2 para contratos de entrada/saída, configurações e payloads RabbitMQ/FastMCP.
- **Segurança em Parsers:** Desabilitar entidades externas (anti-XXE) em parsers XML/HTML (`.enex`) e aplicar limites de tamanho/descompressão (anti zip-bomb) em `.docx`/`.enex`.
- **Idempotência:** Consumidores RabbitMQ devem ser idempotentes, propagar `correlation_id` e encaminhar falhas persistentes para DLQ.
- **Isolamento de Segredos:** Nunca expor tokens MCP, credenciais de banco ou chaves de provedores de embeddings em logs ou saídas de ferramentas.

## 3. Estrutura de Diretórios por Serviço
```text
src/services/<service-name>/
├── app/
│   ├── domain/         # Modelos Pydantic, interfaces (EmbeddingProvider, etc.)
│   ├── application/    # Pipelines de parsing, indexação, busca e ferramentas MCP
│   ├── infrastructure/ # PostgreSQL/pgvector, RabbitMQ, clientes HTTP internos
│   └── presentation/   # Endpoints FastAPI / ferramentas FastMCP
├── tests/              # Testes pytest com fixtures
├── pyproject.toml
└── Dockerfile
```
