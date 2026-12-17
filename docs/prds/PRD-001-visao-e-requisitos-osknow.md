# PRD-001: Visão Mestre e Requisitos do OSKnow

> **Projeto:** OSKnow (Open Source Knowledge)  
> **Jira:** [OSK](https://mygotryx.atlassian.net/jira/software/projects/OSK/boards/74)  
> **Status:** Rascunho Inicial (Etapa 0 — Harness)

---

## 1. Visão Geral e Problema

**OSKnow (Open Source Knowledge)** é uma plataforma open source de infraestrutura de conhecimento projetada para capturar, organizar, armazenar, pesquisar e disponibilizar informações para **pessoas** e **agentes de inteligência artificial**.

A proposta não é construir apenas um aplicativo de notas ou uma extensão de navegador, mas sim uma **infraestrutura reutilizável de conhecimento**, com interfaces visuais para humanos, integração com sistemas externos e acesso programático para agentes.

### O Problema: Fragmentação do Conhecimento
Atualmente, informações importantes ficam dispersas em:
- Páginas da internet e documentações técnicas;
- Artigos e tutoriais;
- PDFs e documentos;
- Sistemas empresariais;
- Repositórios de código;
- Anotações pessoais, conversas e materiais de pesquisa.

O OSKnow centraliza esse conteúdo em uma biblioteca estruturada, consultável tanto por humanos quanto por agentes de IA como fonte de contexto.

---

## 2. Objetivos Principais

1. Capturar conhecimento de diferentes fontes.
2. Armazenar informações de forma estruturada e persistente.
3. Organizar conteúdos por categorias, tags, coleções e relacionamentos.
4. Pesquisar e recuperar informações relevantes (busca textual, metadados, semântica e contextual).
5. Disponibilizar conhecimento para humanos através de uma interface web.
6. Permitir que agentes externos consultem e utilizem o conhecimento.
7. Expor funcionalidades através de **API REST** e **MCP (Model Context Protocol)**.
8. Manter o projeto open source, extensível e independente de fornecedores de IA.

---

## 3. Escopo de Componentes

### 3.1 OSKnow Clipper (Camada de Captura)
Extensão para navegadores **Chrome** e **Firefox** (WebExtensions / Manifest V3), independente do backend e comunicando-se via API.
- **Responsabilidades:** capturar página completa, extrair artigos (DOM / Readability), capturar trechos selecionados, elementos específicos do DOM, imagens e tabelas; permitir anotações, tags e categorias durante a captura; exibir preview e edição antes de salvar; exportar para Markdown; manter capturas temporárias localmente (IndexedDB).
- **Stack considerada:** TypeScript, React, Tailwind CSS, Vite, WebExtensions / Manifest V3, Content Scripts, DOM / Readability, IndexedDB.

### 3.2 OSKnow Core (Plataforma)
Núcleo da plataforma responsável por:
- Receber conteúdos capturados via Clipper/API;
- **Importar documentos em lote ou individuais** a partir de arquivos e exportações externas, incluindo **Evernote (`.enex`)**, **PDF**, **Word (`.docx`/`.doc`)**, **Markdown (`.md`)** e outros formatos estruturados/textuais;
- Gerenciar documentos, metadados, coleções, cadernos e categorias;
- Processar conteúdo e coordenar indexação;
- Gerenciar usuários, permissões, versionamento de documentos e relacionamentos;
- Disponibilizar serviços para o frontend e agentes.

### 3.3 OSKnow Library (Armazenamento)
Biblioteca central de conhecimento para armazenar documentos, artigos, páginas web, notas, imagens e anexos, metadados, tags, categorias, coleções, referências, fontes e histórico de alterações.
- **Diretriz arquitetural:** separar conteúdo original, conteúdo processado e índices de pesquisa.

### 3.4 OSKnow Search (Recuperação)
Mecanismo de recuperação de conhecimento com suporte previsto para busca textual, busca por metadados, busca semântica, recuperação contextual, filtros por coleção/tag/origem, ranking de relevância e preparação de contexto para agentes.

### 3.5 OSKnow Agents & Integrações (MCP / API)
Camada de acesso que permite a agentes externos consultar a biblioteca, pesquisar conteúdos, recuperar documentos/trechos e obter referências sem depender diretamente do banco de dados e sem exigir modelo de IA próprio no OSKnow.
- **REST API:** integração com aplicações tradicionais, serviços e automações.
- **MCP Server:** exposição de ferramentas de consulta e recuperação para agentes compatíveis com Model Context Protocol.

### 3.6 OSKnow Web / Backoffice (Interface Humana)
Interface web para humanos construída em **páginas HTML5**, composta por:
- **Acesso e Autenticação:** tela de login com suporte a **SSO Google** (OAuth 2.0 / OIDC) e proteção das áreas internas;
- **Páginas Internas em Cadernos:** visualização, navegação e leitura de documentos armazenados na `Library` organizados em **Cadernos**, permitindo consultar conteúdos, metadados, tags e realizar buscas via API do `Core`.

---

## 4. Roadmap em Etapas

| Etapa | Entrega |
| :--- | :--- |
| **0 — Harness** | Estrutura, regras, arquitetura, papéis de agentes e quality gates |
| **1 — Foundation** | Core, persistência, autenticação e estrutura de documentos |
| **2 — Capture** | Extensão Chrome/Firefox (Clipper) e ingestão |
| **3 — Knowledge** | Library, organização, processamento e Search |
| **4 — Agents** | REST API, MCP Server e consumo por agentes |
| **5 — Maturity** | Segurança, desempenho, observabilidade e escalabilidade |

---

## 5. Decisões Pendentes (A Definir na Etapa de Arquitetura)

- Linguagem e framework do backend;
- Banco de dados relacional e armazenamento de arquivos;
- Motor de busca textual, busca vetorial e estratégia de embeddings;
- Autenticação, autorização, multiusuário e multi-tenant;
- Fila de processamento assíncrono;
- Estratégia de testes, CI/CD, containerização, deploy e observabilidade;
- Modelo de dados central, contratos finais da API/MCP e permissões de acesso dos agentes;
- Licença do projeto e modelo de contribuição open source.
