# Spec Delta

## Purpose

Expor contratos padronizados no MCP Server (FastMCP) e na REST API para listagem, busca e recuperação de documentos, trechos e relacionamentos com proveniência.

## ADDED Requirements

### Requirement: Ferramentas MCP de listagem e busca autorizada
The MCP Server SHALL expose `list_collections`, `search_knowledge`, and `search_by_collection` returning compact structured results restricted to the token's authorized scope, with pagination or truncation indicators.

#### Scenario: Solicitação fora do escopo do token em search_by_collection
- **WHEN** um cliente MCP chama `search_by_collection` informando uma Coleção fora do escopo do token
- **THEN** o servidor rejeita com erro de permissão insuficiente sem vazar metadados da Coleção

### Requirement: Ferramentas MCP de recuperação com proveniência e versão
The MCP Server SHALL expose `get_document`, `get_document_content`, and `get_related_documents`, returning document ID, version, title, Collection/Notebook, and origin, while omitting restricted related documents.

#### Scenario: Recuperação de conteúdo e versão específica
- **WHEN** um cliente MCP solicita `get_document_content` para um documento autorizado
- **THEN** o servidor retorna o conteúdo processado (ou trecho) acompanhado do ID, versão e origem do documento

#### Scenario: Omissão de relacionados fora do escopo do token
- **WHEN** um documento autorizado possui vínculo com um documento em Caderno fora do escopo do token MCP
- **THEN** `get_related_documents` omite o documento fora de escopo da lista retornada
