---
prd_number: "005"
status: pronto
priority: alta
created: 2026-12-17
depends_on: ["002", "004"]
references:
  - "docs/prds/PRD-001-visao-e-requisitos-osknow.md"
  - "docs/prds/PRD-002-etapa-1-foundation.md"
  - "docs/prds/PRD-004-etapa-3-knowledge.md"
  - "docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md"
  - "docs/trd.md"
  - "docs/decisions/0001-stack-microsservicos-e-backoffice.md"
  - "docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md"
---

# PRD 005: Etapa 4 — Agents & Integrations (REST API e MCP Server)

## 1. Contexto

- **Produto/área:** OSKnow (`REST API Pública` e `OSKnow MCP Server`).
- **Estado atual:** Com as Etapas 1 a 3 (`PRD-002`, `PRD-003` e `PRD-004`), o OSKnow captura, organiza, versiona e pesquisa conhecimento para usuários humanos no Backoffice HTML5, mas ainda não oferece contratos programáticos padronizados e segregados para sistemas externos e agentes de IA.
- **Problema:** Automações corporativas e agentes de IA externos precisam consultar a base de conhecimento do OSKnow de forma segura e estruturada, sem acessar diretamente o banco de dados e sem herdar permissões amplas demais que comprometam o isolamento multi-tenant ou permitam escritas acidentais.

> **Contexto técnico** (Gateway em Go, MCP Server em Python/FastMCP e separação de perfis de acesso) vive em [`docs/trd.md`](../trd.md) e [`docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md`](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md).

---

## 2. Solução Proposta

### Visão de produto

- Estabelecer **dois perfis de acesso programático estritamente separados**:
  1. **REST API para sistemas externos:** autenticada por **API Keys de integração** vinculadas ao `Tenant/Workspace` com escopos explícitos de API.
  2. **MCP Server para agentes externos:** autenticado por **tokens específicos vinculados ao par Usuário/Tenant**, com escopos granulares por **Coleção/Caderno** e separação estrita entre **leitura** e **escrita** (princípio do menor privilégio).
- Expor contratos padronizados no MCP Server e na REST API para busca, recuperação de documentos/trechos com citação de fonte e versão, listagem de coleções/cadernos e descoberta de documentos relacionados.
- Garantir que o OSKnow atue como infraestrutura neutra de memória e recuperação, **sem exigir modelo de IA próprio**.

### Decisões de produto

1. **Separação estrita entre API Keys de sistema e Tokens MCP de agente:** Uma API Key de integração de Workspace não pode ser usada para contornar escopos granulares de agente no MCP, e um token MCP nunca concede acesso irrestrito ao Workspace inteiro salvo se explicitamente autorizado *(decisão alinhada à `ADR-0003`)*.
2. **Tokens MCP somente-leitura por padrão:** Ao criar um novo token MCP no Backoffice, o perfil padrão é exclusivamente de leitura; permissões de escrita (ex.: registrar nova nota ou atualizar documento) exigem habilitação explícita por Coleção/Caderno *(premissa — confirme ou corrija)*.
3. **Exibição única de segredos na criação:** O valor completo de uma API Key ou Token MCP é exibido uma única vez no momento da geração; após isso, apenas prefixo identificador, escopos, data de criação e último uso ficam visíveis *(premissa — confirme ou corrija)*.
4. **Respostas estruturadas com proveniência para agentes:** Toda recuperação de conteúdo/trecho retorna identificador do documento, versão, título, Caderno/Coleção e origem, permitindo que agentes externos citem fontes com precisão.

### Fora do escopo

- Hospedagem ou execução de LLMs/chatbots proprietários dentro do OSKnow (`PRD-001`).
- Quotas avançadas por cliente, painel completo de auditoria histórica e métricas de SLA — cobertos na **Etapa 5 (`PRD-006`)**.
- Webhooks bidirecionais de eventos para sistemas terceiros nesta etapa *(premissa — confirme ou corrija)*.

---

## 3. Funcionalidades

### US01: Gestão de API Keys para Sistemas Externos (REST API)

Como **administrador de Workspace**, quero **criar, configurar escopos, rotacionar e revogar API Keys vinculadas ao meu Workspace**, para **integrar sistemas externos e automações pela REST API com segurança**.

**Rules:**
- Cada API Key pertence a um único `Tenant/Workspace` e possui nome descritivo, escopos explícitos (ex.: leitura de documentos, busca, ingestão/importação) e data de expiração opcional *(premissa — confirme ou corrija)*.
- Somente Administradores do Workspace podem criar, rotacionar ou revogar API Keys de sistema.
- Uma API Key revogada ou expirada é rejeitada imediatamente em qualquer chamada à REST API.

**Edge cases:**
- Sistema externo envia API Key pertencente ao Workspace A tentando acessar recurso do Workspace B → rejeitar imediatamente sem vazar existência do recurso.
- Administrador rotaciona API Key sem janela de transição vs. com revogação imediata → invalidar chave anterior imediatamente após confirmação ou conforme política de rotação *(premissa — confirme ou corrija)*.

---

### US02: Gestão de Tokens MCP Granulares para Agentes Externos

Como **usuário ou administrador de Workspace**, quero **gerar tokens MCP vinculados ao meu usuário e Workspace com escopos granulares por Coleção/Caderno e separação estrita leitura vs. escrita**, para **conceder a agentes externos apenas o contexto mínimo necessário**.

**Rules:**
- Todo token MCP é vinculado ao par `(Usuário, Tenant/Workspace)` e limitado à interseção entre as permissões do usuário e os escopos explícitos atribuídos ao token.
- Escopos do token MCP especificam explicitamente: quais **Coleções** ou **Cadernos** são acessíveis e qual o nível (`somente leitura` ou `leitura e escrita`).
- Ferramentas MCP de escrita (quando habilitadas na plataforma) ficam bloqueadas para tokens de `somente leitura`, retornando erro claro de autorização insuficiente.
- O usuário pode revogar qualquer token MCP próprio a qualquer momento pelo Backoffice; Administradores podem revogar qualquer token do Workspace.

**Edge cases:**
- Usuário perde permissão em um Caderno após ter emitido um token MCP → o token perde imediatamente o acesso àquele Caderno (interseção dinâmica de permissões).
- Token MCP configurado apenas para o Caderno X tenta buscar ou ler documento do Caderno Y do mesmo Workspace → retornar apenas resultados do Caderno X na busca e negar acesso direto ao Caderno Y.

---

### US03: Contratos de Busca e Listagem para Sistemas e Agentes (`list_collections`, `search_knowledge`, `search_by_collection`)

Como **agente externo ou sistema integrado**, quero **listar coleções/cadernos autorizados e executar buscas textuais/semânticas/híbridas com filtros**, para **localizar rapidamente conhecimento relevante dentro do contexto permitido**.

**Rules:**
- `list_collections` retorna apenas as Coleções e Cadernos acessíveis pelo escopo do token/chave autenticado.
- `search_knowledge` executa busca (textual, semântica ou híbrida) com filtros opcionais por coleção, caderno, tag e origem, retornando trechos relevantes, score e metadados de referência.
- `search_by_collection` restringe a busca ou listagem a uma Coleção específica autorizada.
- Respostas para agentes devem ser compactas, estruturadas e prontas para compor janela de contexto, respeitando limites configuráveis de quantidade de resultados/trechos *(premissa — confirme ou corrija)*.

**Edge cases:**
- Agente solicita `search_by_collection` para uma Coleção fora do escopo do token → rejeitar com erro de permissão insuficiente sem vazar metadados da Coleção.
- Consulta retorna grande volume de documentos → aplicar paginação ou limite máximo por chamada com indicação de truncamento.

---

### US04: Recuperação de Documentos, Trechos e Relacionamentos (`get_document`, `get_document_content`, `get_related_documents`)

Como **agente externo ou sistema integrado**, quero **recuperar metadados de um documento, seu conteúdo processado ou trechos específicos, além de documentos relacionados**, para **responder tarefas com base em fontes completas, atualizadas e rastreáveis**.

**Rules:**
- `get_document` retorna metadados completos do documento (título, versão atual, Coleção, Caderno, tags, origem, timestamps e referências).
- `get_document_content` retorna o conteúdo processado completo ou trechos específicos (ex.: por seção/intervalo ou versão solicitada), sempre indicando a versão retornada.
- `get_related_documents` retorna os documentos vinculados ao documento alvo que também estejam dentro do escopo autorizado do token/chave.

**Edge cases:**
- Documento relacionado pertence a um Caderno fora do escopo do token MCP → omitir o documento restrito da lista de relacionados retornada ao agente.
- Solicitação de versão específica inexistente de um documento válido → retornar erro claro informando versão não encontrada.

---

## 4. Fluxo de Negócio

```text
Consumidor Programático solicita acesso
   │
   ├── Canal: REST API (Sistema Externo)
   │      └── Valida API Key do Workspace + Escopo de API
   │             └── Executa operação no escopo do Workspace
   │
   └── Canal: MCP Server (Agente Externo)
          └── Valida Token (Usuário + Workspace)
                 ├── Verifica interseção com permissões do Usuário
                 ├── Verifica escopo granular (Coleção / Caderno)
                 └── Verifica operação (Leitura vs. Escrita)
                        ├── Negado ──▶ Rejeita (fail-closed)
                        └── Permitido ──▶ Executa busca/leitura + retorna com fonte/versão
```

---

## 5. Critérios de Aceite

### 5a. Critérios de aceite da feature

| Critério | Razão de negócio | Como verificar (observável) |
|---|---|---|
| API Keys de REST API e Tokens MCP possuem gestão e validação separadas | Garantir menor privilégio entre sistemas de automação e agentes | Tentar usar API Key de sistema no MCP Server (e vice-versa) e confirmar rejeição |
| Token MCP respeita escopo granular por Coleção/Caderno e separação leitura vs. escrita | Evitar que agentes leiam áreas privadas ou modifiquem dados sem autorização | Emitir token `somente leitura` para Caderno A e verificar bloqueio no Caderno B e em ações de escrita |
| Contratos MCP (`list_collections`, `search_knowledge`, `search_by_collection`, `get_document`, `get_document_content`, `get_related_documents`) operacionais | Entregar interface padrão utilizável por clientes compatíveis com MCP | Conectar cliente MCP externo, autenticar com token e executar as 6 operações ponta a ponta |
| Perda de permissão do usuário revoga imediatamente alcance do token MCP derivado | Evitar acesso residual após saída de membro ou restrição de Caderno | Remover acesso do usuário a um Caderno e confirmar negação imediata usando token MCP já emitido |
| Respostas programáticas incluem identificação de fonte e versão do documento | Permitir rastreabilidade e citação confiável por agentes | Inspecionar payload de `search_knowledge` e `get_document_content` confirmando ID, versão e origem |

### 5b. Métricas de sucesso

| Métrica | Baseline (fonte) | Meta | Prazo | Mín. aceitável | Responsável |
|---|---|---|---|---|---|
| Conformidade dos contratos MCP com clientes padrão do protocolo | A levantar (Etapa 4) | 100% das 6 ferramentas operando sem erro | Fim da Etapa 4 | 100% das ferramentas de leitura operacionais | Engenharia / QA |
| Vazamento de escopo entre Coleções/Cadernos via token MCP | 0 tolerados | 0 vazamentos | Fim da Etapa 4 | 0 vazamentos | Segurança / QA |
| Latência de resposta das ferramentas MCP de busca/recuperação (p95) | A levantar (Etapa 4) | <= 1,5s | Fim da Etapa 4 | <= 2,5s | Engenharia |

---

## 6. Milestones

### Milestone 1: Perfis de Autenticação Programática (API Keys REST e Tokens MCP Granulares)

**Por que é um marco:** Estabelece a fronteira segura de acesso para automações e agentes antes de expor dados da biblioteca.

**Funcionalidades:** US01, US02

**Checklist de aceite:**
- [ ] Criação, listagem, rotação e revogação de API Keys de Workspace no Backoffice
- [ ] Criação e revogação de tokens MCP por Usuário/Workspace com escopo por Coleção/Caderno e leitura vs. escrita
- [ ] Rejeição fail-closed de chamadas fora de escopo ou com credenciais revogadas

**Aprovador:** Product Owner / Tech Lead

### Milestone 2: Contratos REST API e MCP Server para Consumo de Conhecimento

**Por que é um marco:** Torna o OSKnow efetivamente consumível por sistemas externos e agentes de IA compatíveis com MCP em produção.

**Funcionalidades:** US03, US04

**Checklist de aceite:**
- [ ] Endpoints REST equivalentes para consulta, busca e recuperação operando com API Keys
- [ ] MCP Server expondo `list_collections`, `search_knowledge`, `search_by_collection`, `get_document`, `get_document_content` e `get_related_documents`
- [ ] Retorno padronizado com conteúdo, metadados de origem, versão e respeito estrito aos relacionamentos autorizados

**Aprovador:** Product Owner / Tech Lead

---

## 7. Riscos e Dependências

| Risco | Impacto | Mitigação | Status |
|---|---|---|---|
| Incompatibilidade de clientes MCP externos com parâmetros ou formatos de resposta | Médio | Testar com múltiplos clientes compatíveis com MCP durante homologação | Monitorando |
| Exposição acidental de tokens em logs ou histórico de ferramentas | Alto | Sanitização obrigatória de credenciais e exibição única no momento da criação | Monitorando |
| Agentes realizarem rajadas excessivas de consultas degradando a busca humana | Médio | Documentar limites de paginação/payload na Etapa 4 e aplicar rate limiting completo na Etapa 5 (`PRD-006`) | Pendente |

**Dependências:**

| Dependência | Tipo | Status | Impacto se bloqueado |
|---|---|---|---|
| `PRD-002` (Etapa 1 — Multi-Tenant, Usuários e Permissões por Coleção/Caderno) | Interna | Rascunho | Bloqueia modelo de autorização de API Keys e Tokens MCP |
| `PRD-004` (Etapa 3 — `OSKnow Library` e `OSKnow Search`) | Interna | Rascunho | Bloqueia ferramentas de busca, conteúdo processado e documentos relacionados |

---

## 8. Referências

- [PRD-001: Visão Mestre e Requisitos do OSKnow](./PRD-001-visao-e-requisitos-osknow.md)
- [PRD-002: Etapa 1 — Foundation](./PRD-002-etapa-1-foundation.md)
- [PRD-004: Etapa 3 — Knowledge](./PRD-004-etapa-3-knowledge.md)
- [ARCH-001: Arquitetura Conceitual](../architecture/ARCH-001-arquitetura-conceitual-osknow.md)
- [TRD — Technical Requirements Document](../trd.md)
- [ADR-0001](../decisions/0001-stack-microsservicos-e-backoffice.md), [ADR-0003](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md)

---

## 9. Registro de Decisões

- **2026-12-17:** Definido `depends_on: ["002", "004"]` porque a camada programática depende diretamente das permissões multi-tenant (`PRD-002`) e dos serviços de `Library` e `Search` (`PRD-004`).
- **2026-12-17:** Mantida a regra de token MCP `somente leitura` como padrão na criação *(premissa de produto para reforçar segurança por padrão no consumo por agentes externos)*.
