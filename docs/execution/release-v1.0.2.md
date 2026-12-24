# Release Notes — OSKnow v1.0.2

**Data de lançamento:** 2026-12-23  
**Versão anterior:** `v1.0.1`  
**Demandas contempladas:** `OSK-52`

---

## Visão Geral da Versão

A versão **v1.0.2** amplia a governança de membros do OSKnow com a gestão completa de **Vínculos de Usuários por Workspace** diretamente nos dois pontos de controle do Backoffice: no modal **Editar Workspaces** (acessível pelo menu de contexto do usuário) e na aba **Workspaces** do **Painel Administrativo**.

Com esta evolução, administradores de Workspace e administradores globais da plataforma passam a consultar, vincular, alterar papéis e desvincular usuários a partir do próprio contexto de cada Workspace, sem depender exclusivamente da visão centrada em usuários.

---

## Melhorias e Novas Funcionalidades

### Gestão de Vínculos de Usuários por Workspace (`OSK-52`)
- **Vinculação direta no serviço Core (`POST /api/v1/workspaces/{workspaceID}/members`):** novo endpoint REST para associar usuários existentes diretamente a um Workspace com papel configurável (`Administrador` ou `Membro`), complementando as rotas de listagem (`GET`), atualização de papel (`PATCH`) e remoção (`DELETE`).
- **Listagem administrativa de membros por Workspace (`GET /api/v1/admin/workspaces/{workspaceID}/members`):** novo endpoint na `management-api` que permite ao Administrador global inspecionar os membros vinculados a qualquer Workspace da instância.
- **Gestão de vínculos em Editar Workspaces:** o modal **Editar Workspaces** no Backoffice agora exibe e gerencia os membros do Workspace selecionado, possibilitando adicionar vínculos, alterar papéis e remover acessos em um único fluxo.
- **Gestão de vínculos em Painel Administrativo → Workspaces:** a aba **Workspaces** do painel administrativo passou a incluir o gerenciamento direto de vínculos de usuários por Workspace, trazendo simetria operacional com a aba de Usuários.
- **Cobertura de Testes:** adicionados testes unitários e de rotas em `services/core`, `services/management-api` e `web` (`admin-panel.test.ts` e `context-menu-and-modals.test.ts`).

---

## Correções Aplicadas (Bug Fixes)

- Nenhuma correção de bug isolada nesta versão; entrega focada na evolução funcional de vínculos de usuários por Workspace (`OSK-52`) com compatibilidade total sobre a `v1.0.1`.

---

## Segurança e Governança

- **Autorização estrita por escopo:** o endpoint `POST /api/v1/workspaces/{workspaceID}/members` valida rigorosamente que o solicitante possui privilégio administrativo no Workspace alvo antes de criar ou alterar vínculos.
- **Proteção RBAC Global:** o endpoint `GET /api/v1/admin/workspaces/{workspaceID}/members` permanece protegido pelo guard de `platform_role = admin`, garantindo isolamento entre administração de Workspace e administração global da plataforma.
- **Integridade de vínculos:** preserva as validações existentes contra duplicidade de vínculo e remoção indevida do último administrador de um Workspace.

---

## Guia de Atualização

Esta versão é totalmente compatível com o schema de banco de dados e as variáveis de ambiente da `v1.0.1` (**não requer novas migrações SQL nem alterações no `.env`**).

### 1. Atualizar o código e reconstruir os containers

Em ambiente local (`docker-compose.yml`):

```bash
git pull origin main
docker compose build --pull core management-api web-backoffice
docker compose up -d
```

Em produção (`docker-compose.prod.yml`):

```bash
git pull origin main
docker compose -f docker-compose.prod.yml up -d --build core management-api web-backoffice
```

### 2. Validar operação pós-atualização

1. Acesse o menu de contexto do usuário → **Editar Workspaces** e confirme a exibição e edição dos vínculos de usuários do Workspace.
2. Com uma conta de Administrador da plataforma, abra **Painel Administrativo → Workspaces** e valide a listagem e gestão de vínculos de usuários por Workspace.
