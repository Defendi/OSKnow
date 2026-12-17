# Proposal

## Why

Após as Etapas 1 a 3, o OSKnow captura, organiza, versiona e pesquisa conhecimento para humanos no Backoffice HTML5, mas ainda não oferece acesso programático padronizado e segregado para sistemas externos e consumidores MCP. Sem perfis de credenciais distintos e escopos granulares, integrações poderiam acessar diretamente o banco ou herdar permissões excessivas.

## What Changes

- Introduzir gestão e autenticação por **API Keys de Workspace** (Go `auth`/`gateway`) para consumo da **REST API pública** por sistemas externos e automações.
- Introduzir gestão e autenticação por **Tokens MCP granulares** vinculados ao par `(Usuário, Tenant/Workspace)`, com escopos explícitos por `Coleção/Caderno`, perfil `somente leitura` por padrão e interseção dinâmica com as permissões do usuário.
- Introduzir o **`OSKnow MCP Server`** (`Python / FastMCP` em container Docker) expondo as 6 ferramentas padronizadas (`list_collections`, `search_knowledge`, `search_by_collection`, `get_document`, `get_document_content`, `get_related_documents`) com metadados de proveniência e versão, além dos endpoints REST equivalentes.

## Capabilities

### New Capabilities

- `rest-api-keys`: Criação, rotação, revogação, exibição única e validação de API Keys vinculadas ao Tenant/Workspace para a REST API pública.
- `mcp-tokens-scopes`: Emissão (somente leitura por padrão), revogação e validação por interseção dinâmica de Tokens MCP por Usuário/Workspace/Coleção/Caderno.
- `mcp-server-tools`: Servidor `FastMCP` e endpoints REST equivalentes expondo busca, listagem e recuperação de documentos/trechos/relacionados com proveniência e versão.

### Modified Capabilities

<!-- Nenhuma capability arquivada em openspec/specs/ até o momento. -->

## Impact

- **Documentação de Origem:** `docs/prds/PRD-005-etapa-4-agents-e-integracoes.md`, `docs/trds/TRD-004-etapa-4-agents-e-integracoes.md`, `docs/decisions/0001` e `0003`.
- **Serviços e Componentes Alvo:** Novo container `mcp-server` (`Python / FastMCP`), extensão de `auth` e `gateway` (Go) para API Keys e Tokens MCP, e novas telas no `web-backoffice` (HTML5 + TypeScript).
