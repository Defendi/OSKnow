# ARCH-001: Arquitetura Conceitual Inicial e Contratos do OSKnow

> **Projeto:** OSKnow (Open Source Knowledge)  
> **Status:** Arquitetura Base Consolidada (`ADR-0001`, `ADR-0002`, `ADR-0003`) — Pronta para Especificação OpenSPEC

---

## 1. Visão Arquitetural em Camadas

A arquitetura do OSKnow separa explicitamente a **captura**, a **plataforma de conhecimento** e a **camada de acesso programático**:

```text
[ Camada de Captura, Importação & Interface Humana (HTML5 + TypeScript) ]
  ├── OSKnow Clipper (WebExtensions / Manifest V3 · React · Tailwind · Vite · IndexedDB)
  ├── OSKnow Web / Backoffice (Páginas HTML5 · TypeScript · Login/SSO Google · Cadernos · Upload/Importação)
  └── Importações Externas (.enex Evernote · PDF · Word .docx/.doc · Markdown .md · Outros)
         │  (HTTPS / REST API)
         ▼
[ Backend Core & Orquestração — Go (Golang) em Containers Docker ]
  ├── API Gateway & Roteamento
  ├── Auth / SSO Service (Credenciais + OAuth 2.0 / OIDC Google)
  ├── API de Gerenciamento de Microsserviços (Ciclo de vida, health checks, orquestração)
  └── Core Services (Recepção/Upload de Importações, Documentos, Cadernos/Coleções, Permissões, Versionamento)
         │  (REST/HTTP Interno & RabbitMQ)
         ▼
[ Backend de Processamento, Search & MCP — Python (FastAPI + FastMCP) em Containers Docker ]
  ├── Ingestion & Parsing Workers (.enex, PDF, Word, Markdown — extração de texto, anexos/imagens, tags e metadados)
  ├── OSKnow Search API (FastAPI — Busca híbrida PostgreSQL FTS + pgvector e embeddings plugáveis)
  └── OSKnow MCP Server (FastMCP — Exposição de ferramentas para consumidores externos)
         │
         ▼
[ Camada de Persistência & Infraestrutura (`ADR-0002`) ]
  ├── PostgreSQL + pgvector (Dados relacionais, metadados, conteúdo processado, FTS e vetores)
  ├── OSKnow Library Storage (Filesystem / Volume Docker padrão com adaptador plugável para S3)
  └── RabbitMQ (Mensageria assíncrona com filas dedicadas e DLQ)
```

### Invariantes Arquiteturais
1. **Desacoplamento da Captura:** O `Clipper` não deve conter lógica central de conhecimento; comunica-se exclusivamente via API com o `Core`.
2. **Desacoplamento dos Agentes:** Agentes externos não acessam diretamente o banco de dados; todo acesso passa pela **REST API** ou pelo **MCP Server** com controle de permissões.
3. **Separação na Library:** Conteúdo original, conteúdo processado e índices de pesquisa devem ser armazenados/tratados de forma separada.
4. **Independência de Provedor de IA:** O OSKnow atua como infraestrutura de memória e recuperação, sem acoplamento obrigatório a um modelo de IA específico.
5. **Core 100% em Microsserviços em Containers Docker:** O backend do `OSKnow Core` deve ser construído integralmente em **microsserviços** independentes, executados em **containers Docker**, e gerenciados por uma **API dedicada de gerenciamento de microsserviços** (ciclo de vida, saúde, descoberta/roteamento e governança operacional).

---

## 2. Componentes e Fronteiras

| Componente | Responsabilidade Principal | Stack Definida / Considerada |
| :--- | :--- | :--- |
| **OSKnow Clipper** | Captura web, extração DOM/Readability, edição, cache local, envio à API | **TypeScript**, React, Tailwind CSS, Vite, Manifest V3, IndexedDB |
| **OSKnow Web (Backoffice)** | Interface em páginas HTML5 com login, SSO Google e páginas internas de documentos organizados em **Cadernos** | **HTML5 + TypeScript** (detalhes de renderização/bundler e fluxo OAuth2/OIDC em especificação) |
| **OSKnow Core** | Gateway, Auth/SSO, recepção/orquestração de importações, regras de negócio, documentos, coleções/Cadernos, permissões, versões (100% em microsserviços) | **Go (Golang)** em **containers Docker** (`ADR-0001`) |
| **API de Gerenciamento de Microsserviços** | Orquestração, gerenciamento, health check, descoberta e roteamento dos microsserviços | **Go (Golang)** em **container Docker** (`ADR-0001`) |
| **OSKnow Ingestion & Search** | Pipelines de ingestão/parsing (`.enex`, PDF, `.docx`/`.doc`, `.md`), extração de anexos/metadados, indexação e busca híbrida | **Python (FastAPI)** em **containers Docker** (`ADR-0001`); **PostgreSQL FTS + `pgvector`**, **RabbitMQ** e adaptador de embeddings plugável (`ADR-0002`) |
| **OSKnow MCP Server** | Exposição de ferramentas e recursos no padrão Model Context Protocol | **Python (FastMCP)** em **container Docker** (`ADR-0001`) |
| **OSKnow Library (Persistência)** | Persistência estruturada de documentos, anexos, metadados e histórico | **PostgreSQL + `pgvector`** (dados/índices) e **Filesystem (volume Docker)** com adaptador plugável para **S3** (`ADR-0002`) |

### 2.1 Arquitetura do Backoffice (`OSKnow Web`)
- **Design System & Identidade Visual:** Segue estritamente [`docs/design/DESIGN-SYSTEM.md`](../design/DESIGN-SYSTEM.md) (*Digital Binder* com Tema Claro e Tema Escuro alternáveis pelo usuário), utilizando os logos/ícones oficiais em `docs/images/` e os 11 boards de referência no Penpot.
- **Estrutura em Páginas HTML5 e Menus:** Interface web em páginas HTML5 semânticas (`login.html`, `cadernos.html`, `documento.html`, `importar.html`, `busca.html`, `configuracoes.html`), com sidebar de Coleções/Cadernos/Tags, topbar com busca `Ctrl+K` e alternador de tema, e inspetor contextual direito, consumindo exclusivamente a **REST API / Gateway** do `Core` em Go.
- **Autenticação e SSO Google:**
  - Página de login HTML5 com suporte a autenticação padrão (credenciais) e **SSO com Google (OAuth 2.0 / OpenID Connect)**.
  - Sessão gerenciada diretamente pelo Gateway/Auth em **Go** via **cookies `HttpOnly` + `Secure` + `SameSite=Lax`**, protegendo as rotas e páginas internas com isolamento multi-tenant.
- **Páginas Internas Orientadas a Cadernos:**
  - Organização visual dos documentos para leitura e gestão humana seguindo a hierarquia **`Tenant/Workspace → Coleção → Cadernos → Documentos`** (com tags e categorias associadas).
  - Fluxo mínimo previsto de páginas internas: seleção/navegação de Workspaces, Coleções e Cadernos, visualização dos documentos dentro de um Caderno, leitura do documento (conteúdo processado, histórico de versões, metadados, tags e fonte original) e busca/filtragem.

### 2.2 Fluxo de Importação e Processamento de Documentos
Para suportar importações individuais e em lote (incluindo **Evernote `.enex`**, **PDF**, **Word `.docx`/`.doc`**, **Markdown `.md`** e outros formatos estruturados/textuais), o fluxo respeita estritamente a separação de responsabilidades entre os ambientes:
1. **Recepção e Orquestração (`Core` em Go):** O Gateway e os serviços do `Core` em Go recebem o upload (via Backoffice HTML5 ou API), validam permissões do Tenant/Workspace, tipo/tamanho do arquivo e verificam duplicidade no contexto de destino (criando uma **nova versão** em caso de reimportação ou recaptura pelo `Clipper`, preservando o histórico completo).
2. **Preservação do Original (`Library`):** O arquivo bruto/original é armazenado de forma isolada na `OSKnow Library`, separado do conteúdo que será extraído e processado (Invariante #3).
3. **Parsing e Extração (`Ingestion Workers` em Python):** O `Core` despacha o processamento (via REST interno ou fila assíncrona) para os microsserviços Python em containers Docker, que executam o parsing específico por formato, extraindo texto normalizado, anexos/imagens, tags, estrutura de Cadernos/coleções e metadados originais.
4. **Consolidação e Indexação (`Library` + `Search`):** O conteúdo processado e os anexos extraídos são persistidos na `Library`, e o `OSKnow Search` (Python/FastAPI) atualiza os índices textuais e vetoriais para consulta humana e programática.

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

1. ~~Linguagem e framework do backend (`Core` / `REST API` / `MCP Server`)~~ — **Definido em `ADR-0001`** (`Go` para Core/Gateway/Gerenciamento e `Python` com `FastAPI` + `FastMCP` para Ingestão/Search/MCP em containers Docker);
2. ~~Banco de dados relacional e estratégia de armazenamento de arquivos/anexos (`OSKnow Library`)~~ — **Definido em `ADR-0002`** (**PostgreSQL** + **Filesystem em volume Docker** com adaptador plugável para **S3**);
3. ~~Motor de busca textual, motor vetorial e estratégia de embeddings (`OSKnow Search`)~~ — **Definido em `ADR-0002`** (**PostgreSQL FTS + `pgvector`** com ranking híbrido e adaptador de embeddings plugável);
4. ~~Modelo de dados central (entidades, relacionamentos, Cadernos e versionamento)~~ — **Definido em `ADR-0003`** (hierarquia **`Tenant/Workspace → Coleção → Cadernos → Documentos`** com tags/categorias e versionamento obrigatório em reimportações/recapturas);
5. ~~Autenticação, autorização detalhada, multiusuário, multi-tenant e permissões de acesso programático~~ — **Definido em `ADR-0003`** (**Multi-tenant** com permissões granulares por Coleção/Caderno; sessão Backoffice via **cookies `HttpOnly` + `Secure` + `SameSite=Lax`**; dois perfis distintos de acesso programático: **API Keys** de Tenant para REST API e **tokens granulares** Usuário/Tenant por Coleção/Caderno com separação leitura/escrita para MCP Server);
6. ~~Fila/broker de processamento assíncrono entre serviços Go e Python~~ — **Definido em `ADR-0002`** (**RabbitMQ** com filas dedicadas e DLQ);
7. ~~Estratégia de containerização e observabilidade~~ — **Definido em `ADR-0002`** (**Docker Compose**, `/health`, `/metrics`, logs JSON com `correlation_id` e OpenTelemetry); testes integrados e CI/CD a detalhar nas especificações;
8. ~~Licença open source e governança de contribuição~~ — **Definido em `ADR-0003`** (**Licença MIT** para todo o projeto: Go, Python e TypeScript).
