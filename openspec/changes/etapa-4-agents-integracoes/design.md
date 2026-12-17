# Design

## Context

Ver `proposal.md` para motivação. A Etapa 4 adiciona a camada de acesso programático prevista em `ARCH-001` e `ADR-0003`: Gateway em **Go** validando API Keys/Tokens e servidor **`FastMCP`** em **Python** em container Docker dedicado.

## Goals / Non-Goals

**Goals:**
- Separar criptograficamente e funcionalmente `API Keys` (REST) de `Tokens MCP`;
- Garantir interseção dinâmica entre permissões do usuário e escopos do Token MCP;
- Entregar as 6 ferramentas MCP (`list_collections`, `search_knowledge`, `search_by_collection`, `get_document`, `get_document_content`, `get_related_documents`) com latência `p95 <= 1,5s` (máx. `2,5s`) e proveniência explícita.

**Non-Goals:**
- Hospedagem de LLMs/chatbots no OSKnow;
- Quotas avançadas por credencial e trilha completa de auditoria — `etapa-5-maturity`;
- Webhooks bidirecionais para terceiros.

## Decisions

1. **Prefixos distintos e hashes independentes (`osk_api_...` vs. `osk_mcp_...`):**
   - *Racional:* Impede uso cruzado já na camada de parsing do token, além de permitir exibição segura apenas do prefixo no Backoffice e nos logs.
2. **`mcp-server` (Python/FastMCP) como adaptador sem acesso direto ao PostgreSQL:**
   - *Racional:* O `mcp-server` consulta `core` (Go) e `search-service` (Python) com o contexto já autorizado e resolvido, mantendo uma única fonte de verdade para permissões e `Zero Leakage`.

## Risks / Trade-offs

- **Vazamento de segredo em logs ou payloads de erro** → Mitigar aplicando middleware de sanitização e nunca persistindo o segredo completo (apenas hash SHA-256/Argon2id + prefixo).
- **Rajadas de chamadas MCP degradando o Backoffice humano** → Mitigar impondo limites de paginação/tamanho de resposta nesta etapa e adicionando rate limiting completo na `etapa-5-maturity`.
