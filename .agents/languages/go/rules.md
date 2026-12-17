# Regras de Engenharia para Projetos Go

## 1. Toolchain Padrão
- **Linguagem / Runtime:** `go` (`>= 1.23`), módulos Go nativos (`go.mod` / `go.sum`). Caso o host possua versão inferior a `1.23` ou não tenha as ferramentas globais no PATH, executar `go test`, `go vet`, `golangci-lint` e `govulncheck` dentro do container Docker (`golang:1.23` / `Dockerfile` de build/teste).
- **Linter & Verificação Estática:** `golangci-lint run` e `go vet ./...`.
- **Formatter:** `gofmt -s -w .`.
- **Test Runner:** `go test ./...` com `-race` e `-cover` nos Quality Gates.
- **Auditoria de Segurança:** `govulncheck ./...`.

## 2. Padrões de Código
- **Tratamento de Erros:** Sempre verificar e propagar erros explicitamente (`fmt.Errorf("context: %w", err)`). Nunca ignorar erros com `_` sem justificativa.
- **Contexto e Timeouts:** Propagar `context.Context` em todas as chamadas de banco, HTTP, RabbitMQ e Docker.
- **Design Defensivo:** Falhar fechado (`fail-closed`) em validação de sessão, cookies `HttpOnly`, permissões multi-tenant (`tenant_id`) e `/health`.
- **Isolamento de Segredos:** Nunca registrar tokens, senhas, segredos OAuth ou strings de conexão em logs JSON ou respostas HTTP.

## 3. Estrutura de Diretórios por Serviço
```text
src/services/<service-name>/
├── cmd/                # Ponto de entrada (main.go)
├── internal/
│   ├── domain/         # Entidades, erros e interfaces
│   ├── application/    # Casos de uso e orquestração
│   ├── infrastructure/ # PostgreSQL, RabbitMQ, StorageAdapter, clientes HTTP
│   └── presentation/   # Handlers HTTP, middlewares e rotas
└── Dockerfile
```
