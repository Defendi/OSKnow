# Docs: PRDs (Product Requirements Documents)

Índice dos documentos de requisitos de produto do projeto **OSKnow (Open Source Knowledge)** versionados em `docs/prds/`.

## Mapa de PRDs por Etapa

| PRD | Etapa | Título | Status | Dependências | Arquivo |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **PRD-001** | Etapa 0 (Visão Mestre) | Visão Mestre e Requisitos do OSKnow | Rascunho Inicial | — | [PRD-001-visao-e-requisitos-osknow.md](./PRD-001-visao-e-requisitos-osknow.md) |
| **PRD-002** | Etapa 1 — Foundation | Núcleo Multi-Tenant, Auth/SSO, Versionamento Base e Backoffice Inicial | Rascunho | `001` | [PRD-002-etapa-1-foundation.md](./PRD-002-etapa-1-foundation.md) |
| **PRD-003** | Etapa 2 — Capture | `OSKnow Clipper` (Chrome/Firefox) e Importação de Documentos (`.enex`, PDF, Word, `.md`) | Rascunho | `002` | [PRD-003-etapa-2-capture.md](./PRD-003-etapa-2-capture.md) |
| **PRD-004** | Etapa 3 — Knowledge | `OSKnow Library`, `OSKnow Search` e Experiência Completa em Cadernos | Rascunho | `002`, `003` | [PRD-004-etapa-3-knowledge.md](./PRD-004-etapa-3-knowledge.md) |
| **PRD-005** | Etapa 4 — Agents & Integrations | REST API (API Keys) e MCP Server (Tokens Granulares por Coleção/Caderno) | Rascunho | `002`, `004` | [PRD-005-etapa-4-agents-e-integracoes.md](./PRD-005-etapa-4-agents-e-integracoes.md) |
| **PRD-006** | Etapa 5 — Maturity | Segurança, Auditoria, Quotas, Observabilidade, Escalabilidade e Governança Open Source | Pronto | `002`, `003`, `004`, `005` | [PRD-006-etapa-5-maturity.md](./PRD-006-etapa-5-maturity.md) |
| **PRD-007** | Governança & UX | SSO via LLDAP, Perfil de Administrador com Painéis de Governança e Menu de Contexto na Sidebar (`OSK-49`, `OSK-50`, `OSK-51`) | Pronto | `002`, `005`, `006` | [PRD-007-lldap-admin-e-menu-contexto.md](./PRD-007-lldap-admin-e-menu-contexto.md) |
| **PRD-008** | Evolução & Ecossistema | Experiência de Escrita, Produtividade, Portabilidade e Ecossistema Open Source White-Label (`OSK-53`, `OSK-54`, `OSK-55`, `OSK-56`) | Pronto | `002`, `003`, `004`, `005`, `006`, `007` | [PRD-008-editor-produtividade-portabilidade-ecossistema.md](./PRD-008-editor-produtividade-portabilidade-ecossistema.md) |

## Grafo de Dependências

```text
PRD-001 (Visão Mestre)
   │
   ▼
PRD-002 (Etapa 1: Foundation)
   ├──▶ PRD-003 (Etapa 2: Capture)
   │       │
   │       ▼
   └──▶ PRD-004 (Etapa 3: Knowledge) ◀── PRD-003
           │
           ▼
        PRD-005 (Etapa 4: Agents & Integrations)
           │
           ▼
        PRD-006 (Etapa 5: Maturity) ◀── PRD-002, PRD-003, PRD-004, PRD-005
           │
           ▼
        PRD-007 (LLDAP, Admin & Menu de Contexto) ◀── PRD-002, PRD-005, PRD-006
           │
           ▼
        PRD-008 (Escrita, Produtividade, Portabilidade & Ecossistema) ◀── PRD-002..007
```
