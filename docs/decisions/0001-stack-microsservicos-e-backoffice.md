# ADR-0001 — Definição da Stack em 3 Ambientes, Microsserviços em Docker e Backoffice HTML5

## Metadados
- **Status:** ACEITO
- **Data:** 2026-12-17
- **Autores / Decisores:** Arquiteto, Tech Lead
- **Issue do Jira:** [OSK](https://mygotryx.atlassian.net/jira/software/projects/OSK/boards/74)
- **Substitui:** —

---

## 1. Contexto
O projeto **OSKnow (Open Source Knowledge)** é uma plataforma de infraestrutura de conhecimento projetada para capturar, organizar, armazenar, pesquisar e disponibilizar informações para humanos e consumidores programáticos externos.

A arquitetura conceitual (`ARCH-001`) e os requisitos do produto (`PRD-001`) estabelecem a separação estrita entre:
1. Camada de captura no navegador (`OSKnow Clipper`) e interface humana web (`OSKnow Web / Backoffice`);
2. Núcleo de plataforma (`OSKnow Core`) construído integralmente como microsserviços independentes em containers Docker, incluindo uma API dedicada de gerenciamento de microsserviços;
3. Pipelines de ingestão, processamento de conteúdo, mecanismo de busca (`OSKnow Search`) e exposição via **Model Context Protocol (MCP)**.

Para avançar para o detalhamento técnico, modelagem de dados e especificações formais (OpenSPEC), é necessário consolidar as linguagens, frameworks e fronteiras tecnológicas de cada ambiente.

---

## 2. Declaração do Problema
Quais linguagens, frameworks e modelos de empacotamento devem ser adotados para os ambientes de Frontend, Backend Core e Backend de Ingestão/Search/MCP do OSKnow, garantindo desacoplamento, segurança, escalabilidade operacional e aderência às necessidades específicas de cada domínio?

---

## 3. Decisão
Adotaremos uma arquitetura poliglota organizada em **3 ambientes claramente delimitados**, com execução do backend isolada em **containers Docker**:

1. **Frontend (`OSKnow Web / Backoffice` e `OSKnow Clipper`) — HTML5 + TypeScript**
   - **OSKnow Web / Backoffice:** Construído em **páginas HTML5** semânticas com TypeScript, oferecendo tela de login com autenticação padrão e **SSO Google (OAuth 2.0 / OIDC)**, além de páginas internas protegidas para visualização, navegação e busca de documentos organizados em **Cadernos**. Toda comunicação ocorre exclusivamente via API/Gateway do Core.
   - **OSKnow Clipper:** Extensão para navegadores (Chrome e Firefox) baseada em **WebExtensions (Manifest V3)**, desenvolvida com **TypeScript, React, Tailwind CSS, Vite**, Content Scripts (DOM / Readability) e **IndexedDB** para armazenamento temporário local.

2. **Backend Core, API de Gerenciamento de Microsserviços, Gateway e Auth/SSO — Go (Golang)**
   - Implementado **100% em microsserviços** independentes e desacoplados, empacotados em **containers Docker**.
   - Inclui a **API de Gerenciamento de Microsserviços** (orquestração, health checks, ciclo de vida, descoberta e roteamento).
   - Inclui Gateway de API, serviço de Autenticação/SSO (OAuth 2.0 / OIDC com Google e gestão de sessões/tokens), controle de acesso/permissões, gestão de documentos, coleções/Cadernos e versionamento.

3. **Backend de Ingestão/Processamento, Search e MCP Server — Python (FastAPI + FastMCP)**
   - Executado em **containers Docker** dedicados e separados dos serviços em Go.
   - Responsável pelos pipelines de ingestão, parsing e processamento de conteúdo — incluindo importações individuais e em lote de formatos externos como **Evernote (`.enex`)**, **PDF**, **Word (`.docx`/`.doc`)**, **Markdown (`.md`)** e outros formatos estruturados/textuais (extraindo conteúdo, anexos/imagens, tags e metadados, enquanto o `Core` em Go orquestra a recepção/upload e preserva o arquivo original separado do processado na `Library`).
   - Responsável também pelo mecanismo **`OSKnow Search`** (busca textual, semântica e vetorial) exposto via **FastAPI**, e pelo **MCP Server** construído com **FastMCP** para acesso programático padronizado.
   - A comunicação entre os serviços em **Go** e os serviços em **Python** ocorre estritamente por contratos explícitos (REST/HTTP interno e filas assíncronas).

As decisões específicas sobre banco de dados relacional, armazenamento de arquivos/objetos, motor de busca textual/vetorial e broker de mensageria/fila permanecem pendentes e serão formalizadas em ADRs dedicadas.

---

## 4. Alternativas Consideradas

### Alternativa A: Backend unificado em Node.js / TypeScript
- **Prós:** Linguagem única entre frontend e backend; compartilhamento direto de tipos TypeScript.
- **Contras:** Menor eficiência para serviços de gateway, proxy e gerenciamento de containers/microsserviços em comparação com Go; ecossistema menos maduro para processamento de linguagem natural, geração de embeddings e servidores MCP em comparação com Python (`FastAPI` + `FastMCP`).
- **Razão da rejeição:** Compromete o desempenho e a ergonomia tanto da camada de infraestrutura/core quanto da camada de processamento/busca/MCP.

### Alternativa B: Backend integralmente em Python ou integralmente em Go
- **Prós:** Menor quantidade de toolchains, linters e runtimes para manter no repositório e no CI/CD.
- **Contras:** Uma stack única em Python adiciona maior consumo de memória e menor previsibilidade de latência no Gateway, Auth e API de gerenciamento de microsserviços; uma stack única em Go abre mão do ecossistema consolidado de Python para ingestão documental, busca semântica/vetorial e `FastMCP`.
- **Razão da rejeição:** A especialização por domínio de microsserviços permite usar a ferramenta mais adequada em cada fronteira sem acoplamento interno, pois todos os serviços rodam isolados em Docker.

---

## 5. Consequências

### Impactos Positivos
- **Especialização por responsabilidade:** Go atende com alta concorrência, binários enxutos e baixa latência o Gateway, Auth/SSO, regras centrais e a API de gerenciamento de microsserviços; Python potencializa ingestão, `OSKnow Search` e `FastMCP`; HTML5 + TypeScript entrega interfaces web e extensão de navegador modernas e tipadas.
- **Isolamento operacional:** Cada microsserviço possui ciclo de vida, dependências e container Docker independentes.
- **Fronteiras contratuais explícitas:** A separação física entre Go e Python força a definição formal de contratos REST/HTTP, schemas e eventos assíncronos antes da implementação.

### Impactos Negativos e Custos
- **Governança poliglota:** Exige manutenção de três perfis de toolchain, testes e análise estática (`TypeScript`, `Go`, `Python`) no harness e nos pipelines de CI/CD.
- **Custo de integração entre serviços:** Demanda versionamento rigoroso de contratos entre os microsserviços Go e Python, além de observabilidade distribuída (logs estruturados e health checks).
- **Dependência de ADRs complementares:** Persistência relacional, motor vetorial e fila assíncrona ainda precisam ser escolhidos antes da implementação da Etapa 1/3.

---

## 6. Referências e Links
- PRD Mestre: `docs/prds/PRD-001-visao-e-requisitos-osknow.md`
- Arquitetura Conceitual: `docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md`
- Documento de Requisitos Técnicos: `docs/trd.md`
