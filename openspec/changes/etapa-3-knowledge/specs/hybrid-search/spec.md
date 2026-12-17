# Spec Delta

## Purpose

Fornecer busca textual, por metadados, semântica e híbrida com filtros combináveis e filtragem estrita por permissões (Zero Leakage) sobre a biblioteca de conhecimento.

## ADDED Requirements

### Requirement: Busca textual, por metadados, semântica e híbrida
The `OSKnow Search` SHALL support exact text search (FTS), metadata search, semantic vector search (`pgvector`), and hybrid search combining both rankings with combinable filters (`Workspace`, `Collection`, `Notebook`, `Tag`, `Category`, `Origin`, and date range).

#### Scenario: Documento ainda sem vetor semântico permanece encontrável
- **WHEN** um documento recém-extraído ainda aguarda geração assíncrona de embeddings na fila
- **THEN** a busca textual e por metadados já retorna o documento normalmente

#### Scenario: Consulta com caracteres especiais ou operadores inválidos
- **WHEN** um usuário envia termos com caracteres especiais ou sintaxe inválida de busca
- **THEN** o sistema sanitiza a entrada tratando-a como busca literal segura sem gerar erro interno

### Requirement: Filtragem estrita por permissões (Zero Leakage)
The `OSKnow Search` MUST enforce the authenticated user's Workspace, Collection, and Notebook read permissions at query time, returning zero results, titles, or counts for unauthorized resources.

#### Scenario: Termo presente apenas em Caderno privado sem acesso
- **WHEN** um usuário busca por um termo que existe apenas em um Caderno privado ao qual não tem acesso
- **THEN** o sistema retorna lista vazia sem revelar existência, título ou contagem do recurso restrito
