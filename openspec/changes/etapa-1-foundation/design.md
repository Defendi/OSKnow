# Design

## Context

Ver `proposal.md` para motivação. A Etapa 1 estabelece a fundação do OSKnow sobre a stack definida em `ADR-0001`, `ADR-0002` e `ADR-0003`:
- Microsserviços **Go (Golang)** em containers Docker (`gateway`, `auth`, `core`, `management-api`);
- Frontend **HTML5 + TypeScript** (`web-backoffice`) comunicando-se exclusivamente com o `gateway`;
- **PostgreSQL** como banco relacional único e **Docker Compose** para orquestração local/runtime.

## Goals / Non-Goals

**Goals:**
- Garantir isolamento multi-tenant (`tenant_id`) em todas as camadas de acesso e persistência;
- Implementar autenticação local (throttling) e SSO Google (OAuth 2.0 / OIDC) com cookies `HttpOnly + Secure + SameSite=Lax`;
- Modelar a hierarquia `Workspace → Coleção → Caderno → Documento` com permissões (`Leitura`, `Leitura e Edição`) e versionamento imutável (`v1`, `v2`, ...);
- Disponibilizar `/health` individual e agregado na `management-api`.

**Non-Goals:**
- Captura via extensão `Clipper` e importação de arquivos externos (`.enex`, PDF, Word, `.md`) — `etapa-2-capture`;
- Busca híbrida FTS/`pgvector` e comparação visual de versões — `etapa-3-knowledge`;
- API Keys, MCP Server (`FastMCP`), auditoria avançada e quotas — `etapa-4-agents-integracoes` e `etapa-5-maturity`.

## Decisions

1. **Gateway como ponto único de entrada e validação de sessão:**
   - *Racional:* Centraliza validação do cookie `HttpOnly`, extração do `user_id`/`tenant_id` e propagação de `correlation_id` para os serviços `auth` e `core`.
   - *Alternativa considerada:* Validar sessão diretamente em cada microsserviço — rejeitada por duplicar lógica de cookie/OAuth e aumentar superfície de erro.
2. **Versionamento sequencial com controle otimista (`base_version`):**
   - *Racional:* Exigir `base_version` na atualização de documento permite detectar concorrência e retornar `409 Conflict` sem locks distribuídos pesados.
   - *Alternativa considerada:* Sobrescrita "last-write-wins" — rejeitada por violar o requisito de não perder histórico.
3. **Permissões efetivas resolvidas por interseção + herança:**
   - *Racional:* Coleção define o padrão herdado e o Caderno permite sobrescrita explícita dentro do mesmo Workspace, sempre limitado ao vínculo ativo do usuário no Workspace.

## Risks / Trade-offs

- **Vazamento cross-tenant por omissão de filtro SQL** → Mitigar exigindo `tenant_id` obrigatório na assinatura de todos os repositórios e cobrindo com testes de integração cruzada.
- **Dependência de credenciais OAuth Google em ambiente local/CI** → Mitigar abstraindo o provedor OIDC atrás de interface para permitir testes herméticos com mock OIDC e validação real com variáveis de ambiente.
- **Timeout em cascata na `management-api`** → Mitigar usando sondagem paralela com `context.WithTimeout` curto por microsserviço.
