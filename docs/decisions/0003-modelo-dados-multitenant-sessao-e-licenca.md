# ADR-0003 — Modelo de Dados, Multi-Tenant, Sessão, Perfis de Acesso, Versionamento e Licença

## Metadados
- **Status:** ACEITO
- **Data:** 2026-12-17
- **Autores / Decisores:** Arquiteto, Tech Lead
- **Issue do Jira:** [OSK](https://mygotryx.atlassian.net/jira/software/projects/OSK/boards/74)
- **Substitui:** —

---

## 1. Contexto
Com a stack (`ADR-0001`) e a infraestrutura de persistência, mensageria, busca e observabilidade (`ADR-0002`) definidas, restava formalizar o modelo organizacional do conhecimento na `OSKnow Library`, a política de versionamento em reimportações/recapturas, o modelo de isolamento multi-tenant, o mecanismo de sessão do Backoffice HTML5, os perfis de autenticação programática (REST API vs. MCP Server) e a licença open source do projeto.

---

## 2. Declaração do Problema
Como estruturar a hierarquia de dados, o versionamento de documentos, o isolamento multi-tenant, a autenticação de usuários web e clientes programáticos, e o licenciamento do OSKnow de modo a garantir segurança Zero Trust, rastreabilidade histórica e adoção open source sem atrito?

---

## 3. Decisão

### 3.1 Modelo de Dados e Hierarquia Organizacional
A organização do conhecimento no OSKnow segue a hierarquia estrita:
`Tenant / Workspace → Coleção → Cadernos → Documentos`
- **Tags e Categorias** são associadas aos Documentos (e opcionalmente filtráveis em nível de Caderno/Coleção).
- Todo registro de domínio carrega o identificador de isolamento do **Tenant/Workspace**.

### 3.2 Versionamento e Tratamento de Duplicidade
- Toda **reimportação** (`.enex`, PDF, Word `.docx`/`.doc`, Markdown `.md` e outros formatos) ou **recaptura** pelo plugin `OSKnow Clipper` de um documento já existente no mesmo contexto (mesma origem/URL ou identificador externo no mesmo Caderno/Workspace) **cria obrigatoriamente uma nova versão** do documento.
- O histórico completo de versões (incluindo referência ao arquivo/snapshot original e ao conteúdo processado correspondente) é preservado na `OSKnow Library`, evitando sobrescrita destrutiva.

### 3.3 Modelo de Acesso Multi-Tenant
- A plataforma adota modelo **Multi-tenant** baseado em **Workspaces compartilhados**.
- O acesso é isolado por `Tenant/Workspace` e controlado por **permissões granulares de leitura e edição por Coleção e por Caderno**, aplicadas no `Core` (Go) e propagadas nas consultas do `Search` e do `MCP Server`.

### 3.4 Perfis de Acesso Programático (REST API vs. MCP Server)
Serão mantidos **dois perfis distintos** de autenticação e autorização programática:
1. **Sistemas Externos (REST API):** Autenticação via **API Keys / credenciais de integração** vinculadas ao `Tenant/Workspace`, com escopos de API específicos para integrações, automações e pipelines.
2. **Consumidores Externos via MCP (MCP Server / `FastMCP`):** Autenticação via **tokens específicos** vinculados ao par **Usuário / Tenant**, com **escopos granulares** por **Coleção/Caderno** e **separação estrita entre operações de leitura e escrita** (princípio do menor privilégio).

### 3.5 Sessão no Backoffice HTML5 + SSO Google
- A autenticação de usuários humanos no **Backoffice HTML5** (login tradicional e **SSO Google via OAuth 2.0 / OIDC**) utiliza **cookies `HttpOnly` + `Secure` + `SameSite=Lax`**, emitidos e validados diretamente pelo **Gateway / Auth Service em Go**.
- Tokens de sessão não são expostos em `localStorage` ou JavaScript do navegador, reduzindo a superfície de ataque contra XSS e CSRF.

### 3.6 Licença Open Source
- Todo o código-fonte do projeto OSKnow — abrangendo os 3 ambientes (**Go**, **Python** e **TypeScript**) — é licenciado sob a **Licença MIT**.

---

## 4. Alternativas Consideradas

### Alternativa A: Armazenar JWT de sessão em `localStorage` no Backoffice HTML5
- **Prós:** Simplicidade para clientes SPA enviarem header `Authorization: Bearer`.
- **Contras:** Exposição direta de credenciais de sessão a vulnerabilidades XSS no navegador.
- **Razão da rejeição:** Cookies `HttpOnly` + `Secure` + `SameSite=Lax` gerenciados pelo Gateway em Go oferecem proteção superior para aplicações baseadas em páginas HTML5.

### Alternativa B: Sobrescrever documento existente em reimportações/recapturas ou usar perfil único de API Key para REST e MCP
- **Prós:** Menor volume de armazenamento e um único mecanismo de token.
- **Contras:** Perda de histórico/auditoria de alterações em documentos; mistura de permissões amplas de sistema (REST) com escopos granulares de leitura/escrita por Caderno exigidos no MCP Server.
- **Razão da rejeição:** O versionamento imutável preserva rastreabilidade, e a separação dos perfis REST vs. MCP garante o princípio do menor privilégio.

### Alternativa C: Licença Copyleft (GPLv3 / AGPLv3)
- **Prós:** Obriga derivativos fechados a abrirem o código.
- **Contras:** Pode criar barreiras de adoção corporativa e de integração em ecossistemas mistos.
- **Razão da rejeição:** A licença **MIT** maximiza a adoção aberta, contribuição e reutilização da infraestrutura OSKnow.

---

## 5. Consequências

### Impactos Positivos
- **Segurança em camadas:** Isolamento multi-tenant, cookies `HttpOnly` no Backoffice e separação estrita entre API Keys de sistema (REST) e tokens granulares por Coleção/Caderno (MCP).
- **Rastreabilidade completa:** Reimportações e recapturas nunca destroem versões anteriores do conhecimento.
- **Clareza de domínio:** A hierarquia `Tenant/Workspace → Coleção → Cadernos → Documentos` orienta diretamente a modelagem relacional no PostgreSQL e os endpoints da API.
- **Adoção open source simplificada:** Licença **MIT** uniforme em todo o monorepo/repositórios.

### Impactos Negativos e Custos
- **Crescimento de armazenamento:** O versionamento contínuo exige políticas futuras de retenção/arquivamento na `OSKnow Library`.
- **Complexidade de autorização:** Consultas de busca híbrida (`PostgreSQL FTS + pgvector`) deverão aplicar filtros de `tenant_id` e permissões de Coleção/Caderno em tempo de execução.

---

## 6. Referências e Links
- Decisão de Stack: `docs/decisions/0001-stack-microsservicos-e-backoffice.md`
- Decisão de Infraestrutura e Busca: `docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md`
- Arquitetura Conceitual: `docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md`
- Documento de Requisitos Técnicos: `docs/trd.md`
- PRD Mestre: `docs/prds/PRD-001-visao-e-requisitos-osknow.md`
