# Tasks

## 1. Credenciais Programáticas (`auth` e `gateway` em Go)

- [x] 1.1 Criar migração SQL para `api_keys` e `mcp_tokens` (hash do segredo, prefixo, `tenant_id`, `user_id`, escopos JSON/relacionais, `read_only`, `expires_at`, `revoked_at`, `last_used_at`), verificando aplicação limpa.
- [x] 1.2 Implementar em `auth` (Go) criação com exibição única, rotação, revogação e validação de `API Keys` (REST) e `Tokens MCP` com interseção dinâmica de permissões do usuário e rejeição cruzada entre canais, verificando com `go test`.
- [ ] 1.3 Implementar endpoints REST públicos equivalentes no `gateway` (Go) autenticados por `API Key` e atualizar `web-backoffice` (HTML5 + TypeScript) com telas de gestão de API Keys (Admin) e Tokens MCP, verificando com testes de integração e `pnpm test`.

## 2. Servidor MCP (`mcp-server` em Python / `FastMCP`) e Validação

- [ ] 2.1 Estruturar container Docker `mcp-server` com `FastMCP` e cliente interno autenticado para `core` e `search-service`, validando rejeição de `API Key` no canal MCP com `pytest`.
- [ ] 2.2 Implementar as 6 ferramentas MCP (`list_collections`, `search_knowledge`, `search_by_collection`, `get_document`, `get_document_content`, `get_related_documents`) com paginação, proveniência (`document_id`, `version`, `origin`), omissão de relacionados fora de escopo e bloqueio de escrita em tokens `somente leitura`, verificando com `pytest`.
- [ ] 2.3 Executar validação ponta a ponta em runtime Docker com cliente MCP compatível exercitando as 6 ferramentas, revogação imediata após remoção de permissão de usuário e latência `p95 <= 1,5s`.
