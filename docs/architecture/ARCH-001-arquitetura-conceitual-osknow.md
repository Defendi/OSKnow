# ARCH-001: Arquitetura Conceitual Inicial e Contratos do OSKnow

> **Projeto:** OSKnow (Open Source Knowledge)  
> **Status:** Arquitetura Conceitual Inicial (Decisões de Backend/Infraestrutura Pendentes)

---

## 1. Visão Arquitetural em Camadas

A arquitetura do OSKnow separa explicitamente a **captura**, a **plataforma de conhecimento** e a **camada de acesso programático**:

```text
[ Camada de Captura ]
  OSKnow Clipper (Chrome / Firefox / WebExtensions / Manifest V3)
         │  (REST API)
         ▼
[ OSKnow Knowledge Platform ]
  ├── Core (Serviços centrais, regras, versionamento, permissões, orquestração)
  ├── Library (Conteúdo original vs. conteúdo processado vs. metadados)
  ├── Search (Indexação e recuperação textual/semântica/contextual)
  └── Frontend Web (Interface de gerenciamento - React)
         │
         ▼
[ Camada de Acesso ao Conhecimento ]
  ├── REST API (Aplicações externas, automações, serviços)
  └── MCP Server (Model Context Protocol para agentes externos)
         │
         ▼
[ Consumidores ]
  Humanos · Agentes Externos · Aplicações Externas
```

### Invariantes Arquiteturais
1. **Desacoplamento da Captura:** O `Clipper` não deve conter lógica central de conhecimento; comunica-se exclusivamente via API com o `Core`.
2. **Desacoplamento dos Agentes:** Agentes externos não acessam diretamente o banco de dados; todo acesso passa pela **REST API** ou pelo **MCP Server** com controle de permissões.
3. **Separação na Library:** Conteúdo original, conteúdo processado e índices de pesquisa devem ser armazenados/tratados de forma separada.
4. **Independência de Provedor de IA:** O OSKnow atua como infraestrutura de memória e recuperação, sem acoplamento obrigatório a um modelo de IA específico.

---

## 2. Componentes e Fronteiras

| Componente | Responsabilidade Principal | Stack Definida / Considerada |
| :--- | :--- | :--- |
| **OSKnow Clipper** | Captura web, extração DOM/Readability, edição, cache local, envio à API | TypeScript, React, Tailwind CSS, Vite, Manifest V3, IndexedDB |
| **OSKnow Web** | Interface administrativa e de consulta para humanos | React, TypeScript (considerados) |
| **OSKnow Core** | Ingestão, regras de negócio, documentos, coleções, permissões, versões | **Pendente (ADR futura)** |
| **OSKnow Library** | Persistência estruturada de documentos, anexos, metadados e histórico | **Pendente (ADR futura)** |
| **OSKnow Search** | Indexação e recuperação textual, por metadados e semântica | **Pendente (ADR futura)** |
| **OSKnow MCP / API** | Exposição de contratos REST e ferramentas MCP para agentes | **Pendente (ADR futura)** |

---

## 3. Proposta Inicial de Contratos MCP (Não Implementados)

Os nomes abaixo representam **propostas iniciais de interface** para o servidor MCP, sujeitas à formalização na etapa de especificação (OpenSPEC):

- `search_knowledge` — Pesquisa textual/semântica com filtros por coleção, tag e origem.
- `get_document` — Recupera metadados e referências de um documento.
- `get_document_content` — Recupera o conteúdo processado ou trechos específicos.
- `search_by_collection` — Lista/pesquisa documentos dentro de uma coleção.
- `list_collections` — Lista coleções disponíveis para o contexto autorizado.
- `get_related_documents` — Retorna documentos relacionados e referências cruzadas.

---

## 4. Decisões Arquiteturais Pendentes (ADRs Planejadas)

Nenhuma tecnologia de backend, banco de dados ou infraestrutura deve ser assumida sem passar pelo workflow de arquitetura (`.agents/workflows/architecture.md`) e registro em `docs/decisions/`:

1. Linguagem e framework do backend (`Core` / `REST API` / `MCP Server`);
2. Banco de dados relacional e estratégia de armazenamento de arquivos/anexos;
3. Motor de busca textual, busca vetorial e estratégia de embeddings;
4. Modelo de dados central (entidades, relacionamentos, versionamento);
5. Autenticação, autorização, multiusuário, multi-tenant e permissões de agentes;
6. Fila de processamento assíncrono;
7. Estratégia de testes, CI/CD, containerização e observabilidade;
8. Licença open source e governança de contribuição.
