# Release Notes — OSKnow v1.0.1

**Data de lançamento:** 2026-12-23  
**Versão anterior:** `v1.0.0`  
**Demandas contempladas:** `OSK-50`, `OSK-51`, `OSK-49`

---

## Visão Geral da Versão

A versão **v1.0.1** inaugura a Etapa 6 de evolução do OSKnow, introduzindo autenticação corporativa via **LLDAP (Conta Corporativa)**, governança centralizada de plataforma por meio do **Perfil Administrador** e uma experiência refinada de navegação no Backoffice com o novo **Menu de Contexto do Usuário** e **Wiki integrada**.

Esta atualização também corrige pontos críticos de operação em ambiente containerizado, incluindo o roteamento de proxy reverso e o limite de upload no Nginx do Backoffice (`25 MB`) e o reposicionamento do painel de vínculos na gestão administrativa de usuários.

---

## Melhorias e Novas Funcionalidades

### Autenticação Corporativa via LLDAP (`OSK-50`)
- **Login com Conta Corporativa (`POST /auth/lldap/login`):** suporte nativo a autenticação em diretórios LLDAP com busca de usuário (`LLDAP_USER_SEARCH_BASE`), validação de senha via bind LDAP e provisionamento automático de conta e Workspace pessoal no primeiro acesso.
- **Governança de Grupo Administrador:** sincronização automática do papel global `platform_role` com base na participação do usuário no grupo configurado em `LLDAP_ADMIN_GROUP` (padrão `osknow_admin`).
- **Experiência de Login Atualizada:** tela de autenticação do Backoffice atualizada com seletor dedicado para acesso com Conta Corporativa.
- **Bootstrap para Desenvolvimento:** inclusão do serviço `lldap` no `docker-compose.yml` e do script `scripts/lldap-init.sh` para criação automatizada de grupos e usuários de teste.

### Perfil Administrador, Cotas Dinâmicas e Usabilidade (`OSK-51`)
- **Controle de Acesso Global (`platform_role`):** separação entre papel de membro/administrador de Workspace e papel global de **Administrador da plataforma**, garantindo acesso exclusivo ao painel de **Observabilidade** e aos endpoints administrativos (`/api/v1/admin/*`).
- **Gestão Global de Usuários:** listagem centralizada com busca, ativação/suspensão de contas, alteração de papel global e gerenciamento direto de vínculos em Workspaces.
- **Workspaces Globais e Cotas Dinâmicas:** ajuste do limite padrão para **100 documentos por Workspace** (sincronizado entre `workspaces.max_documents` e `workspace_quotas.documents_limit`), com alteração dinâmica de cotas e status (`active` / `suspended`) pelo Administrador.
- **Auditoria de Conexões API/MCP:** visualização e revogação centralizada de chaves e integrações ativas em todos os Workspaces.
- **Gráficos de Usabilidade:** painel analítico alimentado pela view `v_workspace_usage_daily`, apresentando métricas diárias de documentos criados, ingeridos, buscas, chamadas REST/MCP e usuários ativos.

### Menu de Contexto do Usuário, Perfil e Wiki Integrada (`OSK-49`)
- **Menu de Contexto no Rodapé da Sidebar:** menu compacto ancorado no rodapé da barra lateral esquerda, mantendo o botão **Sair** sempre visível e acessível.
- **Limpeza do Cabeçalho Principal:** reorganização da barra superior do Backoffice para priorizar busca e leitura sem distrações.
- **Modal Editar Usuário (`GET/PATCH /auth/me`):** edição direta de nome, e-mail de contato, cargo, avatar e biografia (até 300 caracteres).
- **Modal Editar Workspaces:** criação e edição de nome/descrição de Workspaces diretamente a partir do menu do usuário.
- **Ajuda / Wiki Integrada:** central de ajuda embutida no Backoffice para consulta rápida de fluxos e recursos sem sair da aplicação.

---

## Correções Aplicadas (Bug Fixes)

- **Proxy reverso local e limite de upload (`web/nginx.conf`):** configurado proxy dinâmico (`resolver 127.0.0.11`) para `/auth/`, `/api/` e `/health` apontando para `gateway:8080`, além de `client_max_body_size 25m` para alinhar o limite do Nginx ao parâmetro `MAX_IMPORT_FILE_BYTES` e evitar falhas `413` em importações em lote.
- **Painel de Vínculos na aba Usuários:** movido o painel de gestão de **Vínculos de Workspaces** para o topo da aba Usuários no modal administrativo, garantindo visibilidade imediata ao selecionar um usuário.

---

## Segurança e Governança

- **Segregação de Privilégios (RBAC Global):** rotas de observabilidade, métricas operacionais e administração multi-tenant exigem estritamente `platform_role = admin`, bloqueando acesso por administradores restritos apenas a um Workspace individual.
- **Sincronização Segura com Diretório Corporativo:** a promoção ou remoção do grupo `LLDAP_ADMIN_GROUP` no LLDAP reflete automaticamente no papel global do usuário na próxima autenticação, sem necessidade de intervenção manual no banco de dados.
- **Migração Idempotente e Integridade:** todas as alterações de schema em `migrations/0008_lldap_admin_governance.sql` utilizam constraints `CHECK`, índices únicos parciais (`auth_provider, external_id`) e comandos idempotentes para atualização segura sem perda de dados.
- **Proteção de Credenciais:** todas as credenciais e segredos LDAP permanecem isolados em variáveis de ambiente fora do controle de versão.

---

## Guia de Atualização

### 1. Atualizar variáveis de ambiente (`.env`)

Adicione as variáveis `LLDAP_*` ao seu arquivo `.env` (consulte `.env.example` ou `.env.prod.example` para referência):

```env
LLDAP_ENABLED=true
LLDAP_URL=ldap://lldap:3890
LLDAP_BASE_DN=dc=gotryx,dc=com,dc=br
LLDAP_BIND_DN=uid=admin,ou=people,dc=gotryx,dc=com,dc=br
LLDAP_BIND_PASSWORD=<senha_de_bind_lldap>
LLDAP_USER_SEARCH_BASE=ou=people,dc=gotryx,dc=com,dc=br
LLDAP_GROUP_SEARCH_BASE=ou=groups,dc=gotryx,dc=com,dc=br
LLDAP_ADMIN_GROUP=osknow_admin
LLDAP_TIMEOUT_SECONDS=5
```

> Caso sua instância não utilize LLDAP, defina `LLDAP_ENABLED=false`.

### 2. Aplicar a migração de banco de dados

Execute a migração idempotente `migrations/0008_lldap_admin_governance.sql` no PostgreSQL antes de reiniciar os serviços:

```bash
psql "$DATABASE_URL" -f migrations/0008_lldap_admin_governance.sql
```

Principais efeitos da migração:
- Adiciona colunas de provedor, perfil e `platform_role` em `users` (com backfill automático de contas Google existentes).
- Atualiza o limite padrão de documentos para `100` em `workspaces` e `workspace_quotas` e sincroniza ambos os campos.
- Cria índices analíticos e a view `v_workspace_usage_daily`.

### 3. Reconstruir e reiniciar os containers

```bash
docker compose build --pull
docker compose up -d
```

Em produção (`docker-compose.prod.yml`):

```bash
docker compose -f docker-compose.prod.yml up -d --build
```

### 4. Validar saúde pós-atualização

Verifique o endpoint `/health` e confirme que o login corporativo (quando habilitado), o painel administrativo (para contas com `platform_role = admin`) e o novo menu de contexto do usuário estão operacionais.
