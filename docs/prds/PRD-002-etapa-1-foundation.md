---
prd_number: "002"
status: pronto
priority: crítica
created: 2026-12-17
depends_on: ["001"]
references:
  - "docs/prds/PRD-001-visao-e-requisitos-osknow.md"
  - "docs/architecture/ARCH-001-arquitetura-conceitual-osknow.md"
  - "docs/trd.md"
  - "docs/decisions/0001-stack-microsservicos-e-backoffice.md"
  - "docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md"
  - "docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md"
---

# PRD 002: Etapa 1 — Foundation (Núcleo Multi-Tenant, Auth/SSO, Versionamento Base e Backoffice Inicial)

## 1. Contexto

- **Produto/área:** OSKnow (`Core`, `Backoffice HTML5` e `API de Gerenciamento de Microsserviços`).
- **Estado atual:** O projeto possui a visão mestre (`PRD-001`), a arquitetura conceitual (`ARCH-001`) e as decisões estruturantes (`ADR-0001`, `ADR-0002`, `ADR-0003`) consolidadas, mas ainda não dispõe de núcleo funcional executável para gerenciar workspaces, usuários, autenticação, estrutura de cadernos ou saúde operacional dos serviços.
- **Problema:** Sem uma fundação multi-tenant segura, com autenticação confiável, hierarquia de conhecimento estruturada, base de versionamento e visibilidade operacional dos microsserviços, nenhuma funcionalidade de captura (`Etapa 2`), busca (`Etapa 3`) ou acesso por agentes (`Etapa 4`) pode operar com isolamento, rastreabilidade e segurança.

> **Contexto técnico** (stack em Go/Python/HTML5+TypeScript, PostgreSQL, RabbitMQ e containers Docker) vive em [`docs/trd.md`](../trd.md) e nas ADRs em [`docs/decisions/`](../decisions/). Este documento especifica exclusivamente comportamento, regras de negócio e critérios de produto.

---

## 2. Solução Proposta

### Visão de produto

- Estabelecer o núcleo multi-tenant do OSKnow seguindo a hierarquia **`Tenant/Workspace → Coleção → Caderno → Documento`**, garantindo isolamento estrito entre workspaces.
- Permitir que pessoas acessem o Backoffice HTML5 por login local ou **SSO Google**, com proteção automática de todas as rotas internas e controle granular de acesso por Coleção e Caderno.
- Garantir desde o início a **base de versionamento imutável** de documentos, impedindo sobrescritas destrutivas quando um conteúdo for atualizado no mesmo contexto.
- Entregar a estrutura inicial do Backoffice HTML5 para login e navegação básica em Workspaces, Coleções e Cadernos, além da fundação da API de Gerenciamento para monitorar a saúde e o status operacional dos microsserviços.

### Decisões de produto

1. **Hierarquia obrigatória de quatro níveis (`Workspace → Coleção → Caderno → Documento`):** Todo documento pertence a um Caderno, que pertence a uma Coleção, que pertence a um Workspace; não existem documentos "órfãos" fora de um Workspace *(premissa alinhada à `ADR-0003` — confirme ou corrija)*.
2. **Workspace pessoal padrão no primeiro acesso:** Ao concluir o primeiro login (local ou SSO Google), o usuário recebe automaticamente um Workspace padrão privado para começar a operar sem fricção de onboarding *(premissa — confirme ou corrija)*.
3. **Permissão explícita por menor privilégio:** Usuários convidados para um Workspace não enxergam automaticamente todas as Coleções/Cadernos privados; o acesso é concedido por papel no Workspace (Administrador, Membro) e refinado por permissões de leitura/edição em Coleções e Cadernos.
4. **Versionamento sem sobrescrita:** Toda alteração de conteúdo ou metadados estruturais relevantes de um documento gera uma nova versão sequencial (`v1`, `v2`, ...), mantendo a versão anterior acessível.
5. **Visibilidade operacional mínima desde a Etapa 1:** Administradores e operadores devem conseguir verificar em tempo real se cada microsserviço do Core está saudável e operacional via API de Gerenciamento.

### Fora do escopo

- Extensão de navegador `OSKnow Clipper` e importação em lote de arquivos externos (`.enex`, PDF, Word, Markdown) — cobertos na **Etapa 2 (`PRD-003`)**.
- Busca semântica/vetorial, ranking híbrido e comparação/restauração visual avançada de versões — cobertos na **Etapa 3 (`PRD-004`)**.
- API Keys de integração externa para sistemas e servidor MCP para agentes — cobertos na **Etapa 4 (`PRD-005`)**.
- Quotas de uso multi-tenant, auditoria detalhada de agentes e painel completo de métricas/observabilidade — cobertos na **Etapa 5 (`PRD-006`)**.

---

## 3. Funcionalidades

### US01: Cadastro, Login Local e SSO Google no Backoffice

Como **usuário do OSKnow**, quero **autenticar-me no Backoffice HTML5 usando credenciais locais ou minha conta Google (SSO)**, para **acessar meus workspaces e cadernos com segurança**.

**Rules:**
- O acesso às páginas internas do Backoffice exige sessão autenticada válida; requisições não autenticadas devem ser redirecionadas para a tela de login.
- O login via SSO Google deve criar automaticamente a conta do usuário no primeiro acesso ou vinculá-la à conta existente com o mesmo e-mail verificado *(premissa — confirme ou corrija)*.
- O encerramento de sessão (logout) deve invalidar imediatamente a sessão ativa no servidor e impedir o acesso subsequente às rotas protegidas.
- Credenciais inválidas devem retornar mensagem genérica sem revelar se o e-mail existe ou qual campo falhou.

**Edge cases:**
- Sessão expirada durante navegação em rota interna → redirecionar para a tela de login preservando a URL de destino para retorno após autenticação *(premissa — confirme ou corrija)*.
- Conta Google sem e-mail verificado ou falha/cancelamento no consentimento OAuth → negar acesso e exibir mensagem clara na tela de login sem criar conta parcial.
- Múltiplas tentativas consecutivas de login local inválido → aplicar bloqueio temporário/throttling progressivo após 5 falhas em 15 minutos *(premissa — confirme ou corrija)*.

---

### US02: Gestão de Workspaces (Multi-Tenant) e Membros

Como **administrador de Workspace**, quero **criar workspaces, convidar membros e atribuir papéis de acesso**, para **compartilhar conhecimento com minha equipe mantendo isolamento total de outros tenants**.

**Rules:**
- Todo usuário autenticado pode criar um ou mais Workspaces (respeitando limites da plataforma) e torna-se seu Administrador inicial.
- Dados de um Workspace (Coleções, Cadernos, Documentos, tags) jamais podem ser listados, acessados ou referenciados por usuários sem vínculo ativo com aquele Workspace.
- Um Workspace deve possuir ao menos um Administrador ativo; não é permitido remover ou rebaixar o último Administrador.
- Papéis iniciais de Workspace: `Administrador` (gerencia membros, coleções e configurações) e `Membro` (acessa coleções/cadernos conforme permissões concedidas) *(premissa — confirme ou corrija)*.

**Edge cases:**
- Convite enviado para usuário ainda não cadastrado → registrar convite pendente com validade de 7 dias e ativar vínculo assim que o usuário concluir o primeiro login *(premissa — confirme ou corrija)*.
- Usuário removido do Workspace com sessão ativa → revogar imediatamente o acesso daquele usuário aos recursos do Workspace na próxima requisição.

---

### US03: Estrutura de Coleções, Cadernos e Permissões Granulares

Como **membro ou administrador de Workspace**, quero **organizar meu conhecimento em Coleções e Cadernos com permissões granulares de leitura e edição**, para **controlar quem pode visualizar ou modificar cada conjunto de informações**.

**Rules:**
- Uma **Coleção** agrupa um ou mais **Cadernos** dentro de um único Workspace.
- Permissões podem ser atribuídas no nível de **Coleção** (aplicando-se por herança aos Cadernos filhos, salvo sobrescrita explícita) ou diretamente no nível de **Caderno**: `Leitura` ou `Leitura e Edição` *(premissa — confirme ou corrija)*.
- O criador de uma Coleção ou Caderno e os Administradores do Workspace possuem acesso completo de leitura e edição por padrão, salvo restrição explícita de privacidade configurada pelo criador *(premissa — confirme ou corrija)*.
- Não é permitido excluir uma Coleção que ainda contenha Cadernos ativos sem confirmação explícita ou movimentação prévia *(premissa — confirme ou corrija)*.

**Edge cases:**
- Usuário com permissão apenas de `Leitura` tenta criar, editar ou mover um documento no Caderno → rejeitar operação com erro de permissão insuficiente.
- Tentativa de vincular um Caderno a uma Coleção de outro Workspace → bloquear operação e registrar violação de fronteira multi-tenant.

---

### US04: Base de Documentos e Versionamento Imutável

Como **editor de conhecimento**, quero **criar e atualizar documentos dentro de um Caderno mantendo automaticamente o histórico de versões**, para **garantir rastreabilidade e nunca perder o conteúdo anterior**.

**Rules:**
- Todo documento criado pertence a um Caderno específico e nasce com a versão `v1`, registrando autor, origem (`manual` nesta etapa), data/hora de criação e estado inicial.
- Toda atualização de conteúdo do documento gera obrigatoriamente uma nova versão incremental (`v2`, `v3`, ...), preservando intactas todas as versões anteriores.
- A consulta padrão de um documento retorna sua versão mais recente (atual), mantendo acessível o identificador e o metadado das versões anteriores.
- Tags e categorias básicas podem ser associadas ao documento para organização dentro do Caderno.

**Edge cases:**
- Dois editores atualizam o mesmo documento simultaneamente → detectar conflito de versão base e impedir sobrescrita silenciosa, solicitando atualização ou criando ramificação explícita de versão *(premissa — confirme ou corrija)*.
- Tentativa de criar documento sem título ou sem Caderno de destino → rejeitar com validação clara antes da persistência.

---

### US05: Navegação Básica em Cadernos no Backoffice HTML5

Como **usuário autenticado**, quero **navegar pelos meus Workspaces, Coleções e Cadernos no Backoffice HTML5 e visualizar os documentos cadastrados**, para **validar e consultar a base de conhecimento diretamente no navegador**.

**Rules:**
- Após o login, a página inicial interna exibe o seletor de Workspace ativo e a lista de Coleções e Cadernos aos quais o usuário tem acesso.
- Ao selecionar um Caderno, o usuário visualiza a lista de documentos contidos nele (com título, tags e data da última atualização) e pode abrir a leitura básica do conteúdo e dos metadados do documento.
- Usuários com permissão de edição podem criar Coleções, criar Cadernos e criar/editar documentos básicos diretamente pelo Backoffice.
- A interface HTML5 comunica-se exclusivamente com os serviços do Core, sem acesso direto ao banco de dados.

**Edge cases:**
- Usuário sem permissão em nenhuma Coleção do Workspace → exibir estado vazio informativo orientando solicitar acesso ao Administrador.
- Acesso direto via URL a um Caderno ou Documento inexistente ou sem permissão → exibir página de erro apropriada (403/404) sem vazar título ou existência do recurso em caso de falta de permissão *(premissa — confirme ou corrija)*.

---

### US06: Fundação dos Microsserviços do Core e API de Gerenciamento de Saúde

Como **operador da plataforma**, quero **consultar o status operacional e a saúde dos microsserviços do Core por meio da API de Gerenciamento**, para **garantir que todos os serviços críticos estejam ativos e saudáveis antes de liberar uso e próximas etapas**.

**Rules:**
- Todos os microsserviços do Core devem expor verificação de saúde individual informando estado (`saudável`, `degradado` ou `indisponível`) e status das dependências críticas (banco relacional e fila assíncrona).
- A API de Gerenciamento de Microsserviços agrega o status de todos os serviços registrados e expõe uma visão consolidada do ecossistema Core.
- Se uma dependência crítica estiver indisponível, o serviço afetado deve reportar estado `indisponível` (fail-closed) e não aceitar tráfego de escrita.

**Edge cases:**
- Um microsserviço deixa de responder ao health check → a API de Gerenciamento deve marcá-lo como `indisponível` dentro da janela de tolerância sem derrubar a consulta dos demais serviços saudáveis.

---

## 4. Fluxo de Negócio

```text
Usuário acessa Backoffice HTML5
   │
   ▼
Possui sessão válida?
   ├── Não ──▶ Tela de Login (Local ou SSO Google)
   │              ├── Falha / Cancelado ──▶ Exibe erro, mantém bloqueado
   │              └── Sucesso ──▶ Primeiro acesso?
   │                                 ├── Sim ──▶ Cria conta + Workspace padrão
   │                                 └── Não ──▶ Carrega Workspaces vinculados
   └── Sim ──▶ Seleciona Workspace ──▶ Lista Coleções/Cadernos autorizados
                                           │
                                           ▼
                                    Abre Caderno ──▶ Lê ou Edita Documento
                                                        │
                                                        └── Edição gera nova versão (vN+1)
```

---

## 5. Critérios de Aceite

### 5a. Critérios de aceite da feature

| Critério | Razão de negócio | Como verificar (observável) |
|---|---|---|
| Rotas internas do Backoffice bloqueiam acesso sem sessão e redirecionam para login | Evitar exposição não autorizada de conhecimento multi-tenant | Acessar URL interna sem cookie de sessão e confirmar redirecionamento para tela de login |
| Login local e SSO Google autenticam usuário e criam Workspace padrão no 1º acesso | Garantir onboarding imediato sem configuração manual prévia | Autenticar usuário novo via SSO Google e verificar criação automática do Workspace pessoal |
| Isolamento estrito entre Workspaces distintos | Requisito essencial de segurança multi-tenant | Usuário do Workspace A tenta consultar Coleção/Caderno/Documento do Workspace B e recebe negação de acesso |
| Permissões granulares (`Leitura` vs `Leitura e Edição`) respeitadas em Coleções e Cadernos | Permitir compartilhamento controlado sem risco de alteração indevida | Usuário com permissão `Leitura` consegue visualizar documentos do Caderno, mas recebe erro ao tentar editar |
| Atualização de documento cria nova versão preservando a anterior | Impedir perda acidental de conhecimento histórico | Editar documento existente (`v1`) e confirmar existência simultânea de `v1` e `v2` com timestamps e autores |
| Navegação `Workspace → Coleção → Caderno → Documento` funcional no Backoffice HTML5 | Entregar experiência humana básica utilizável já na Etapa 1 | Realizar fluxo completo no navegador: login, criar coleção, criar caderno, criar e editar documento |
| API de Gerenciamento reporta saúde consolidada dos microsserviços do Core em < 2s | Permitir validação rápida de disponibilidade operacional | Consultar endpoint de saúde consolidado e verificar status de cada serviço e dependências |

### 5b. Métricas de sucesso

| Métrica | Baseline (fonte) | Meta | Prazo | Mín. aceitável | Responsável |
|---|---|---|---|---|---|
| Fluxo completo de login (Local e SSO Google) com criação de Workspace | A levantar (Etapa 1 — sem histórico prévio) | 100% dos fluxos válidos concluídos sem erro | Fim da Etapa 1 | >= 99% em testes E2E | Product Owner / QA |
| Isolamento multi-tenant em testes de autorização cruzada | 0 vazamentos permitidos | 0 vazamentos entre Workspaces | Fim da Etapa 1 | 0 vazamentos | Segurança / QA |
| Disponibilidade dos serviços do Core reportada pela API de Gerenciamento | A levantar no deploy inicial | 100% dos serviços Core reportando `saudável` em runtime | Fim da Etapa 1 | 100% dos serviços essenciais saudáveis | Engenharia / Operações |

---

## 6. Milestones

### Milestone 1: Acesso Seguro e Isolamento Multi-Tenant

**Por que é um marco:** Garante que usuários possam entrar na plataforma com segurança (local ou Google) e operar em Workspaces isolados com permissões confiáveis.

**Funcionalidades:** US01, US02, US03

**Checklist de aceite:**
- [ ] Login local e SSO Google operacionais no Backoffice HTML5 com proteção de rotas internas
- [ ] Criação automática de Workspace padrão no primeiro login
- [ ] Isolamento multi-tenant validado entre Workspaces distintos
- [ ] Permissões granulares (`Leitura` e `Leitura e Edição`) aplicadas por Coleção e Caderno

**Aprovador:** Product Owner / Tech Lead

### Milestone 2: Núcleo de Documentos, Backoffice Inicial e Saúde Operacional

**Por que é um marco:** Entrega a experiência funcional inicial ponta a ponta para humanos organizarem conhecimento em Cadernos com versionamento e garantia operacional dos microsserviços.

**Funcionalidades:** US04, US05, US06

**Checklist de aceite:**
- [ ] Criação e edição de documentos gerando novas versões imutáveis (`v1`, `v2`, ...)
- [ ] Navegação completa `Workspace → Coleção → Caderno → Documento` funcional no Backoffice HTML5
- [ ] Microsserviços do Core e API de Gerenciamento respondendo com status de saúde consolidado em runtime

**Aprovador:** Product Owner / Tech Lead

---

## 7. Riscos e Dependências

| Risco | Impacto | Mitigação | Status |
|---|---|---|---|
| Configuração incorreta de credenciais/callbacks OAuth 2.0 do Google impedir login SSO | Alto | Documentar variáveis e validar fluxo em ambiente de homologação desde o início | Pendente |
| Vazamento de dados entre tenants por falha de filtro em consultas | Alto | Exigir contexto de Workspace validado em todas as operações de leitura e escrita | Monitorando |
| Complexidade inicial da composição de múltiplos microsserviços atrasar o Backoffice | Médio | Priorizar API de Gerenciamento e health checks desde o primeiro incremento | Monitorando |

**Dependências:**

| Dependência | Tipo | Status | Impacto se bloqueado |
|---|---|---|---|
| `PRD-001` (Visão Mestre) e `ADR-0001`/`0002`/`0003` | Interna | Concluída | Sem impacto — baseline já aprovado |
| Provedor Google Identity (OAuth 2.0 / OIDC) | Externa | Pendente de credenciais de ambiente | Bloqueia teste real do fluxo SSO Google (Milestone 1) |

---

## 8. Referências

- [PRD-001: Visão Mestre e Requisitos do OSKnow](./PRD-001-visao-e-requisitos-osknow.md) — Visão global e roadmap das etapas
- [ARCH-001: Arquitetura Conceitual](../architecture/ARCH-001-arquitetura-conceitual-osknow.md) — Fronteiras de componentes e contratos iniciais
- [TRD — Technical Requirements Document](../trd.md) — Stack, padrões e requisitos não-funcionais globais
- [ADR-0001](../decisions/0001-stack-microsservicos-e-backoffice.md), [ADR-0002](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [ADR-0003](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md) — Decisões arquiteturais aceitas

---

## 9. Registro de Decisões

- **2026-12-17:** Definido `depends_on: ["001"]` pois a Etapa 1 materializa o núcleo fundacional definido na visão mestre `PRD-001`, servindo de pré-requisito direto para todas as etapas subsequentes (`PRD-003` a `PRD-006`).
- **2026-12-17:** Adotada a regra de criação automática de Workspace padrão no primeiro acesso para eliminar fricção de onboarding *(premissa de produto sujeita à confirmação dos stakeholders)*.
