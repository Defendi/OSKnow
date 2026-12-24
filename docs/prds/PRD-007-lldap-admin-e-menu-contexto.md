---
prd_number: "007"
status: pronto
priority: alta
created: 2026-12-23
issue: "OSK-49, OSK-50, OSK-51"
depends_on: ["002", "005", "006"]
references:
  - "docs/prds/PRD-002-etapa-1-foundation.md"
  - "docs/prds/PRD-005-etapa-4-agents-e-integracoes.md"
  - "docs/prds/PRD-006-etapa-5-maturity.md"
  - "docs/trd.md"
  - "docs/decisions/0001-stack-microsservicos-e-backoffice.md"
  - "docs/decisions/0002-persistencia-mensageria-busca-e-observabilidade.md"
  - "docs/decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md"
---

# PRD 007: SSO via LLDAP, Perfil de Administrador com Painéis de Governança e Menu de Contexto na Sidebar

## 1. Contexto

- **Produto/área:** OSKnow (`Backoffice HTML5`, `Core`, `API de Gerenciamento` e `Camada de Autenticação/Governança`).
- **Estado atual:** Atualmente o OSKnow oferece autenticação via Google SSO (e login local), gestão básica de Workspaces, visualização de "Uso do Workspace" com teto fixo de `10000 docs`, integrações via API Keys REST e tokens MCP (`osk_mcp_*`) acessíveis pelo cabeçalho superior, e painel de Observabilidade exposto no cabeçalho superior para todos os usuários autenticados. O rodapé da sidebar exibe apenas o nome do usuário e o botão **Sair**, sem ações de perfil, gestão rápida de workspaces ou central de ajuda integrada.
- **Problema:**
  1. **Ausência de identidade corporativa centralizada (OSK-50):** Clientes e administradores da organização ainda não conseguem autenticar-se usando o diretório LLDAP da GoTryx, e não há governança centralizada de quem detém privilégios globais de Administrador na plataforma.
  2. **Falta de segregação RBAC e governança operacional (OSK-51):** Usuários comuns conseguem acessar telas e endpoints de Observabilidade operacional; não existe painel administrativo global para gerenciar usuários, ajustar cotas reais por workspace (hoje travadas em `10000 docs`), administrar workspaces de forma consolidada, auditar/revogar conexões API/MCP ou acompanhar gráficos de usabilidade dos clientes.
  3. **Navegação dispersa e ausência de autoatendimento na sidebar (OSK-49):** Ações utilitárias (Integrações/Chaves e Observabilidade) competem por espaço no cabeçalho superior, não há como o usuário editar seu próprio perfil ou gerenciar seus workspaces rapidamente a partir da barra lateral, e falta uma Wiki integrada de ajuda para reduzir dúvidas operacionais.

> **Contexto técnico** (integração LDAP/LLDAP pela rede interna `composes_gotryx_net` em produção, container LLDAP dedicado para testes ponta a ponta em ambiente local, variável `LLDAP_ADMIN_GROUP`, stack Go/TypeScript e contratos REST) vive em [`docs/trd.md`](../trd.md) e nas especificações técnicas derivadas. Este PRD define exclusivamente o comportamento, as regras de negócio e os critérios de aceite de produto.

---

## 2. Solução Proposta

### Visão de produto

- **Identidade e governança via LLDAP (OSK-50):** Coexistência nativa entre login via **LLDAP da GoTryx** e **Google SSO** na tela de entrada, com provisionamento Just-In-Time (JIT) e governo exclusivo do papel global de **Administrador** por pertencimento ao grupo administrativo configurado no LLDAP (`LLDAP_ADMIN_GROUP`), sincronizado a cada login.
- **Segregação RBAC e Painel Administrativo completo (OSK-51):** Separação estrita entre **Administrador** e **Usuário Comum** em toda a interface e backend (`403 Forbidden`), tornando a **Observabilidade** exclusiva para Administradores e disponibilizando módulos de governança para Usuários, Cotas por Workspace, Workspaces Globais, Conexões API/MCP e Gráficos de Usabilidade (em temas claro e escuro).
- **Menu de Contexto no rodapé da sidebar e Wiki integrada (OSK-49):** Consolidação das ações pessoais, de workspaces, integrações, governança e ajuda em um menu de contexto flutuante acionado pelo bloco do usuário no canto inferior esquerdo da sidebar — preservando o botão **Sair** visível ao lado —, limpando o cabeçalho superior e incorporando a **Wiki do OSKnow** em modal navegável.

### Decisões de produto

1. **Fonte única de verdade para o papel de Administrador:** O papel global `Administrador` do OSKnow é governado exclusivamente pelo grupo configurado em `LLDAP_ADMIN_GROUP` no LLDAP da GoTryx. Não existe auto-promoção local, promoção via tela administrativa ou atribuição automática ao primeiro usuário cadastrado.
2. **Sincronização de papel a cada autenticação:** Ao autenticar-se via LLDAP, o papel administrativo é sempre recalculado a partir dos grupos retornados pelo diretório. A remoção do usuário do grupo no LLDAP revoga automaticamente o papel de Administrador no próximo login.
3. **Observabilidade como capacidade estritamente administrativa:** Saúde de microsserviços, filas, métricas operacionais e diagnósticos não fazem parte da experiência do Usuário Comum e passam a ser bloqueados na UI e na API (`403 Forbidden`) para perfis não administrativos.
4. **Cota de documentos configurável por Workspace:** O limite estático anterior é substituído por uma cota dinâmica por Workspace (com `100` documentos como valor padrão inicial para workspaces existentes e novos, ajustável pelo Administrador), refletida na barra "Uso do Workspace" e aplicada na criação e ingestão de documentos.
5. **Preservação do botão "Sair" fora do menu de contexto:** Para manter a agilidade operacional e a segurança em estações compartilhadas, o botão **Sair** permanece visível e acessível com um clique ao lado do acionador de perfil no rodapé da sidebar.
6. **Limpeza do cabeçalho superior:** Os botões de **Integrações / Chaves** e **Observabilidade** são removidos do cabeçalho superior e concentrados no menu de contexto do usuário, reduzindo ruído visual na área de leitura e edição de conhecimento.

### Fora do escopo

- Criação, alteração de senha ou gestão de grupos dentro do servidor LLDAP a partir da interface do OSKnow (o diretório LLDAP continua sendo administrado pela sua própria console de governança).
- Suporte a outros provedores de identidade corporativa (SAML, Okta, Azure AD/Entra ID) nesta entrega *(premissa — confirme ou corrija)*.
- Faturamento, planos pagos ou cobrança automática por excedente de cota de documentos.
- Edição colaborativa da Wiki do OSKnow por usuários finais dentro do modal de ajuda (a Wiki é um conteúdo curado de documentação da plataforma) *(premissa — confirme ou corrija)*.

---

## 3. Funcionalidades

### US01: Autenticação SSO via LLDAP com Provisionamento JIT e Sincronização de Papel Administrativo (OSK-50)

Como **cliente ou administrador da GoTryx**, quero **autenticar-me no OSKnow usando minhas credenciais do LLDAP (coexistindo com o Google SSO)**, para **acessar a plataforma com minha identidade corporativa e receber automaticamente o papel de Administrador quando pertencer ao grupo autorizado no diretório**.

**Rules:**
- A tela de login exibe claramente a opção de autenticação via **LLDAP** (usuário/e-mail e senha corporativos) coexistindo com o botão de **Google SSO**, sem remover nem degradar o fluxo Google existente.
- No primeiro login bem-sucedido via LLDAP, o OSKnow executa **provisionamento Just-In-Time (JIT)**: cria a conta vinculada ao provedor `lldap` com nome, e-mail e identificador externo do diretório, além do workspace padrão inicial quando o usuário ainda não possuir vínculo.
- A definição do papel global `Administrador` ocorre exclusivamente pela verificação de pertencimento do usuário ao grupo configurado na variável `LLDAP_ADMIN_GROUP` no momento da autenticação.
- Não existe nenhum mecanismo local (interface, API ou bootstrap de primeiro usuário) para promover uma conta Google ou conta comum a `Administrador`.
- A cada login via LLDAP, o sistema reavalia os grupos do usuário: se adicionado ao `LLDAP_ADMIN_GROUP`, concede o papel `Administrador`; se removido do grupo no LLDAP, rebaixa imediatamente a conta para `Usuário Comum`.
- Contas desativadas pelo Administrador no OSKnow têm o login bloqueado mesmo com credenciais válidas no LLDAP ou Google, exibindo mensagem clara de conta inativa.
- O ambiente de desenvolvimento/testes local dispõe de instância LLDAP conteinerizada para validação ponta a ponta do fluxo de login, JIT e promoção/rebaixamento de grupo; em produção, a conexão ocorre contra o LLDAP da GoTryx via rede interna `composes_gotryx_net`.

**Edge cases:**
- Credenciais inválidas no LLDAP → negar autenticação com mensagem genérica ("Usuário ou senha inválidos") sem revelar se a conta existe no diretório ou se o erro foi de senha.
- Servidor LLDAP indisponível ou timeout de comunicação → rejeitar o login LLDAP com mensagem clara de indisponibilidade temporária do diretório, mantendo o login via Google SSO plenamente funcional.
- Usuário com mesmo e-mail já existente via Google SSO tenta logar via LLDAP → vincular ou tratar conflito de provedor de forma determinística sem sobrescrever silenciosamente dados ou conceder privilégio indevido *(premissa — confirme ou corrija)*.
- Usuário perde o papel de `Administrador` no LLDAP enquanto possuía sessão anterior ativa → ao renovar/reautenticar, o acesso a rotas administrativas é revogado imediatamente e retorna `403 Forbidden`.

---

### US02: Segregação Estrita RBAC e Observabilidade Exclusiva para Administradores (OSK-51)

Como **administrador do OSKnow**, quero **garantia de segregação estrita entre os papéis de Administrador e Usuário Comum no frontend e no backend, restringindo a Observabilidade exclusivamente a Administradores**, para **proteger dados operacionais, métricas de infraestrutura e ações de governança contra acesso indevido**.

**Rules:**
- Todo usuário autenticado possui um papel global explícito na sessão: `Administrador` ou `Usuário Comum`.
- Todas as rotas de backend referentes à **Observabilidade** e aos módulos do **Painel Administrativo** exigem verificação estrita do papel `Administrador`, retornando HTTP `403 Forbidden` para qualquer `Usuário Comum` autenticado (e `401 Unauthorized` para sessões ausentes/expiradas).
- Na interface do Backoffice, menus, links, abas e rotas de **Observabilidade** e **Painel Administrativo** não são renderizados para `Usuário Comum`.
- A tentativa direta de navegação por URL para rotas de Observabilidade ou Painel Administrativo por um `Usuário Comum` deve bloquear a renderização do conteúdo restrito e redirecionar ou exibir aviso claro de acesso negado.
- Toda tentativa de acesso negado (`403 Forbidden`) a endpoints administrativos deve ser registrada na trilha de auditoria.

**Edge cases:**
- Usuário Comum dispara requisição direta via API/curl para endpoints de Observabilidade ou Administração usando seu cookie/token de sessão válido → backend rejeita obrigatoriamente com `403 Forbidden` sem vazar payload ou metadados internos.
- Sessão de Administrador expira enquanto o usuário está no Painel Administrativo → interromper chamadas protegidas e redirecionar para a tela de login preservando a rota de destino *(premissa — confirme ou corrija)*.

---

### US03: Painel Administrativo — Administração de Usuários (OSK-51)

Como **administrador do OSKnow**, quero **listar, filtrar, visualizar provedor e papel sincronizado, ativar/desativar acesso e gerenciar vínculos de usuários a workspaces**, para **governar o acesso de todos os clientes da plataforma em um único lugar**.

**Rules:**
- O módulo **Administração de Usuários** lista todos os usuários cadastrados na instância com: nome, e-mail, provedor de autenticação (`LLDAP`, `Google`, `Local`), papel global sincronizado (`Administrador` ou `Usuário Comum`), status (`Ativo` ou `Inativo`), quantidade de workspaces vinculados e data do último acesso.
- Suporta busca textual (nome ou e-mail) e filtros combináveis por provedor, papel global e status.
- O papel global (`Administrador` / `Usuário Comum`) é exibido em modo somente-leitura com indicação visual de que sua gestão ocorre via LLDAP da GoTryx.
- O Administrador pode **ativar** ou **desativar** o acesso de qualquer usuário (exceto desativar a si próprio); ao desativar, sessões ativas do usuário são invalidadas imediatamente.
- O Administrador pode visualizar e gerenciar os **vínculos do usuário a workspaces** (adicionar a um workspace existente com papel de workspace definido, alterar papel no workspace ou remover vínculo).
- Todas as ações de ativação, desativação e alteração de vínculo são registradas em auditoria com autor e timestamp.

**Edge cases:**
- Administrador tenta desativar sua própria conta → bloquear ação com mensagem clara impedindo auto-bloqueio administrativo.
- Remoção de vínculo de usuário que é o único administrador de um workspace → exibir alerta exigindo definição de outro responsável ou confirmação administrativa explícita *(premissa — confirme ou corrija)*.
- Lista sem resultados para os filtros aplicados → exibir estado vazio informativo com botão rápido para limpar filtros.

---

### US04: Painel Administrativo — Gerenciamento de Cotas (Uso do Workspace) (OSK-51)

Como **administrador do OSKnow**, quero **configurar o limite máximo de documentos por workspace, substituindo o teto fixo de 10.000 documentos**, para **alocar capacidade conforme a necessidade de cada cliente e aplicar bloqueio real ao atingir o limite**.

**Rules:**
- Cada workspace possui uma cota configurável de documentos (valor inteiro positivo), substituindo o valor fixo `10000 docs` anteriormente exibido na interface.
- Workspaces já existentes e recém-criados iniciam com o padrão configurável de `100` documentos até serem ajustados pelo Administrador.
- O módulo **Gerenciamento de Cotas** exibe todos os workspaces com: documentos utilizados, limite configurado, percentual de uso, indicador visual de saúde (normal `< 80%`, atenção `80%–99%`, esgotado `100%`) e ação para editar o limite.
- A barra **"Uso do Workspace"** na sidebar passa a refletir em tempo real a contagem atual sobre a cota efetiva daquele workspace (ex.: `420 / 25.000 docs`).
- A criação manual de documentos, captura via extensão e importação/ingestão validam a cota configurada no backend: ao atingir `100%`, novas criações/ingestões são bloqueadas com mensagem clara de cota atingida, preservando leitura, busca e exclusão para liberação de espaço.
- Alterações de cota entram em vigor imediatamente e são registradas na auditoria.

**Edge cases:**
- Administrador define um novo limite inferior à quantidade de documentos já existentes no workspace → permitir o ajuste com aviso explícito de que o workspace ficará em estado `100%+` (somente leitura/exclusão até reduzir documentos ou ampliar a cota), sem apagar documentos existentes.
- Valor inválido informado na edição de cota (zero, negativo ou não numérico) → rejeitar com validação clara no formulário e na API.
- Importação em lote atinge 100% da cota no meio do processo → interromper a criação dos itens excedentes informando quantos documentos foram aceitos e o motivo da interrupção, sem corromper documentos já salvos.

---

### US05: Painel Administrativo — Controles Globais dos Workspaces (OSK-51)

Como **administrador do OSKnow**, quero **ter uma visão global para listar, criar, editar, suspender/reativar e excluir qualquer workspace da instância**, para **administrar o ciclo de vida dos tenants com rastreabilidade e segurança**.

**Rules:**
- O módulo **Controles dos Workspaces** exibe todos os workspaces da instância com: nome, identificador/slug, status (`Ativo` ou `Suspenso`), quantidade de membros, uso atual vs. cota de documentos e data de criação.
- O Administrador pode **criar** novos workspaces diretamente pelo painel, **editar** metadados (nome, descrição e cota inicial), **suspender** ou **reativar** um workspace, e **excluir** um workspace.
- Enquanto um workspace estiver **Suspenso**, seus usuários comuns não conseguem criar, editar ou ingerir conteúdo nem consumir API/MCP vinculada àquele workspace, recebendo aviso claro de workspace suspenso *(premissa — confirme ou corrija)*.
- A **exclusão** de um workspace exige confirmação explícita em diálogo seguro (ex.: digitar o nome do workspace para confirmar) e registra evento crítico na auditoria.
- Todas as operações de criação, edição, suspensão, reativação e exclusão são auditadas.

**Edge cases:**
- Tentativa de excluir workspace com documentos ou tokens ativos → exibir resumo do impacto (quantidade de documentos, membros e chaves que serão revogadas) antes da confirmação final.
- Tentativa de criar ou renomear workspace com nome vazio ou duplicado no mesmo escopo de slug → validar e retornar erro claro sem alterar registros existentes.

---

### US06: Painel Administrativo — Conexões com Outros Sistemas (API Keys REST e Tokens MCP) (OSK-51)

Como **administrador do OSKnow**, quero **auditar, criar, revogar e monitorar todas as API Keys REST e tokens MCP (`osk_mcp_*`) da plataforma**, para **controlar integrações externas, escopos concedidos e uso efetivo das credenciais**.

**Rules:**
- O módulo **Conexões com Outros Sistemas** consolida todas as credenciais de integração da instância (API Keys REST e tokens MCP `osk_mcp_*`), permitindo filtrar por tipo (`API Key` / `MCP`), workspace, status (`Ativo` / `Revogado` / `Expirado`) e escopo (`read`, `write`, `ingest`).
- Para cada credencial, a listagem exibe: nome/descrição, tipo, prefixo mascarado (ex.: `osk_mcp_****1a2b`), workspace vinculado, escopos atribuídos (`read`, `write`, `ingest`), criador, data de criação, data/hora do **último uso** e status.
- O Administrador pode **criar** uma nova API Key ou Token MCP associando workspace, nome, escopos e expiração opcional; o segredo completo é exibido uma única vez no momento da criação com aviso para cópia imediata.
- O Administrador pode **revogar** imediatamente qualquer API Key ou Token MCP ativa; após revogação, requisições subsequentes com aquela credencial são rejeitadas com `401 Unauthorized` / `403 Forbidden`.
- O campo **último uso** é atualizado automaticamente quando a credencial autentica chamadas na REST API ou no MCP Server.

**Edge cases:**
- Credencial recém-criada cujo modal é fechado antes da cópia → não permitir reexibir o segredo completo posteriormente; orientar o administrador a revogar e gerar nova credencial.
- Tentativa de criar credencial sem selecionar ao menos um escopo (`read`, `write`, `ingest`) ou sem workspace alvo → bloquear submissão com mensagem de validação clara.
- Credencial revogada usada em integração externa → negar acesso imediatamente e registrar tentativa com credencial revogada na auditoria.

---

### US07: Painel Administrativo — Gráficos de Usabilidade dos Clientes (OSK-51)

Como **administrador do OSKnow**, quero **visualizar um dashboard analítico com gráficos de usabilidade dos clientes filtráveis por período e workspace nos temas claro e escuro**, para **acompanhar adoção, volume de ingestão, buscas e consumo de integrações API/MCP**.

**Rules:**
- O módulo **Usabilidade dos Clientes** disponibiliza filtros globais por **período** (ex.: últimos 7 dias, 30 dias, 90 dias e intervalo personalizado) e por **workspace** (Todos os Workspaces ou um workspace específico).
- O dashboard apresenta indicadores resumidos e gráficos interativos para:
  1. **Documentos criados e ingeridos** ao longo do período (série temporal).
  2. **Buscas realizadas** ao longo do período.
  3. **Chamadas de integração (REST API e MCP)** separadas por canal ao longo do período.
  4. **Usuários ativos** no período (ativos únicos e tendência).
  5. **Ranking de consumo por Workspace** (comparativo de documentos, buscas e chamadas API/MCP).
- Todos os gráficos, legendas, tooltips, grades e contrastes de cores devem se adaptar perfeitamente aos **temas claro e escuro** do Backoffice sem perda de legibilidade.

**Edge cases:**
- Período ou workspace sem eventos registrados → exibir gráficos/cards com estado vazio claro ("Sem dados no período selecionado") e valores zerados, sem quebrar a renderização.
- Intervalo personalizado com data inicial posterior à data final → impedir consulta e exibir validação imediata no seletor de período.

---

### US08: Menu de Contexto no Rodapé da Sidebar e Reorganização do Cabeçalho Superior (OSK-49)

Como **usuário do OSKnow (Comum ou Administrador)**, quero **clicar no meu nome/perfil no canto inferior esquerdo da sidebar para abrir um menu de contexto com destaque para o meu papel, mantendo o botão Sair ao lado e limpando o cabeçalho superior**, para **navegar pelas configurações, integrações, administração e ajuda de forma organizada e rápida**.

**Rules:**
- O bloco com o nome/avatar do usuário no canto inferior esquerdo da sidebar funciona como acionador de um **menu de contexto flutuante** (posicionado acima do rodapé da sidebar, acessível por clique e teclado).
- O bloco do usuário exibe destaque visual claro do papel atual — com diferenciação evidente (badge/cor/rótulo) quando o usuário for **Administrador**.
- O botão **Sair** permanece exatamente na posição atual (fora do menu de contexto, ao lado do bloco do usuário), executando logout imediato em um clique.
- Os botões **Integrações / Chaves** e **Observabilidade** são removidos do cabeçalho superior da aplicação.
- O menu de contexto exibe os itens abaixo, respeitando o papel do usuário:
  - **Editar o Usuário** (todos os usuários)
  - **Editar Workspaces** (todos os usuários)
  - **Integrações / Chaves** (todos os usuários)
  - **Observabilidade** (**somente Administradores**)
  - **Painel Administrativo** (**somente Administradores**)
  - **Ajuda** (todos os usuários)
- O menu fecha automaticamente ao selecionar um item, clicar fora da área do menu ou pressionar `Esc`.

**Edge cases:**
- Tela com altura reduzida ou dispositivo em viewport compacto → ajustar posicionamento/rolagem do menu flutuante para que nenhum item fique cortado fora da janela visível.
- Alternância entre tema claro e tema escuro com o menu aberto → aplicar imediatamente as cores, bordas e contrastes do tema ativo.

---

### US09: Edição de Perfil do Usuário e Gestão Rápida de Workspaces pelo Menu de Contexto (OSK-49)

Como **usuário autenticado do OSKnow**, quero **editar meus dados de perfil e criar, editar ou excluir meus workspaces diretamente a partir do menu de contexto**, para **manter minhas informações pessoais e meus espaços de conhecimento atualizados sem sair do fluxo de trabalho**.

**Rules:**
- Ao clicar em **Editar o Usuário**, abre-se modal/formulário contendo:
  - **Nome completo** (obrigatório)
  - **Foto / Avatar** (upload de imagem ou URL/seleção compatível com validação de formato e tamanho)
  - **Senha** (campos de senha atual e nova senha habilitados para contas locais compatíveis; para contas autenticadas exclusivamente via **Google SSO** ou **LLDAP**, exibir aviso claro informando que a senha é gerenciada pelo provedor de identidade)
  - **E-mail de contato** (com validação de formato)
  - **Cargo / Função**
  - **Biografia curta** (com limite claro de caracteres, ex.: 300 caracteres *(premissa — confirme ou corrija)*)
  - Botões **Salvar** e **Cancelar**.
- Ao salvar alterações de perfil, o nome e o avatar exibidos no rodapé da sidebar são atualizados imediatamente sem necessidade de recarregar a página.
- Ao clicar em **Editar Workspaces**, abre-se modal/interface dedicada listando os workspaces acessíveis ao usuário com permissão de gestão, permitindo:
  - **Criar novo workspace** (nome e descrição opcional)
  - **Editar workspace** existente (nome e descrição)
  - **Deletar workspace** (com confirmação explícita).
- A exclusão de workspace protege o **workspace atualmente ativo** (exigindo alternância prévia ou alternando automaticamente para outro workspace válido somente após confirmação) e impede que o usuário exclua seu **último workspace** ativo.

**Edge cases:**
- Usuário clica em **Cancelar** após digitar alterações no perfil → descartar alterações não salvas e fechar o modal mantendo os dados anteriores intactos.
- Upload de avatar em formato não suportado ou acima do limite permitido (ex.: > 2 MB) → rejeitar com mensagem clara sem perder os demais campos preenchidos *(premissa — confirme ou corrija)*.
- Tentativa de deletar o único workspace do usuário ou workspace onde o usuário não possui permissão de exclusão → desabilitar ou bloquear ação com explicação clara.

---

### US10: Modal de Ajuda com Wiki Navegável do OSKnow (OSK-49)

Como **usuário do OSKnow**, quero **abrir uma Wiki de ajuda navegável diretamente pelo item "Ajuda" do menu de contexto**, para **consultar guias de uso, conceitos, extensões/clipper, API/MCP e atalhos sem precisar sair da aplicação**.

**Rules:**
- Ao clicar em **Ajuda** no menu de contexto, abre-se um modal amplo e responsivo contendo a **Wiki do OSKnow**.
- A Wiki possui navegação lateral por seções/tópicos e busca/filtro rápido de conteúdo *(premissa — confirme ou corrija)*, cobrindo obrigatoriamente:
  1. **Guias de Uso** (primeiros passos, criação e edição de documentos, versionamento)
  2. **Conceitos do OSKnow** (hierarquia `Workspace → Coleção → Caderno → Documento`, busca híbrida, cotas e papéis)
  3. **Extensões e OSKnow Clipper** (instalação, captura de páginas e importação de arquivos)
  4. **Integrações API REST e MCP** (criação de chaves, tokens `osk_mcp_*`, escopos `read`/`write`/`ingest` e exemplos de uso)
  5. **Atalhos de Teclado** (lista organizada dos atalhos disponíveis na plataforma).
- Todo o conteúdo, blocos de código, tabelas e navegação da Wiki devem suportar integralmente os **temas claro e escuro** do Backoffice.
- O modal pode ser fechado pelo botão de fechar, clique no backdrop ou tecla `Esc`.

**Edge cases:**
- Usuário troca de tópico após rolar uma seção longa → resetar a rolagem do painel de leitura para o topo do novo tópico selecionado.
- Acesso em telas menores → recolher ou adaptar o menu lateral da Wiki de forma navegável sem sobrepor o texto principal.

---

## 4. Fluxo de Negócio

```text
Usuário acessa tela de Login
   ├── Escolhe Google SSO ──▶ Autentica no Google ──▶ Papel global = Usuário Comum
   └── Escolhe LLDAP ──▶ Autentica no LLDAP da GoTryx
                            ├── Conta inativa no OSKnow? ──▶ Bloqueia acesso
                            └── Conta ativa / JIT ──▶ Pertence a LLDAP_ADMIN_GROUP?
                                                         ├── Sim ──▶ Papel = Administrador
                                                         └── Não ──▶ Papel = Usuário Comum

Usuário autenticado abre Menu de Contexto na Sidebar
   ├── Editar o Usuário ──▶ Modal de Perfil (bloqueia troca de senha se SSO)
   ├── Editar Workspaces ──▶ Criar / Editar / Excluir (com proteção do workspace ativo)
   ├── Integrações / Chaves ──▶ Gestão de API Keys e Tokens MCP do Workspace
   ├── Ajuda ──▶ Modal com Wiki navegável do OSKnow
   ├── [Somente Admin] Observabilidade ──▶ Saúde, métricas e filas (403 p/ Comum)
   └── [Somente Admin] Painel Administrativo ──▶ Usuários | Cotas | Workspaces | API/MCP | Usabilidade
```

---

## 5. Critérios de Aceite

### 5a. Critérios de aceite da feature

| Critério | Razão de negócio | Como verificar (observável) |
|---|---|---|
| Login LLDAP funcional coexistindo com Google SSO, com JIT e sincronização de `LLDAP_ADMIN_GROUP` | Centralizar identidade e governança de administradores sem auto-promoção local | Autenticar usuário LLDAP fora do grupo (recebe `Usuário Comum`), adicioná-lo ao `LLDAP_ADMIN_GROUP` e relogar (vira `Administrador`), removê-lo e relogar (volta a `Usuário Comum`); validar login Google em paralelo |
| Segregação RBAC estrita em frontend e backend (`403 Forbidden`) para Observabilidade e Painel Admin | Impedir exposição de telemetria operacional e controles administrativos a usuários comuns | Logar como `Usuário Comum`, confirmar ausência dos itens no menu/cabeçalho e disparar chamadas diretas aos endpoints de Observabilidade e Admin verificando resposta HTTP `403 Forbidden` |
| Administração de Usuários funcional (listar, filtrar, ativar/desativar, gerenciar workspaces) | Permitir gestão completa de acessos sem intervenção manual em banco | Filtrar usuários por provedor/papel, desativar um usuário e confirmar bloqueio imediato de acesso, reativar e alterar vínculos de workspace com registro em auditoria |
| Cotas dinâmicas por Workspace aplicadas na barra "Uso do Workspace" e no bloqueio de criação/ingestão | Substituir teto estático de `10000 docs` por limite real configurável por cliente | Reduzir cota de um workspace de teste no Painel Admin, verificar atualização imediata da barra na sidebar e confirmar bloqueio ao tentar criar/ingerir documento acima de 100% |
| Controles Globais de Workspaces e Conexões API/MCP operacionais com auditoria | Garantir governança completa de tenants e credenciais externas | Criar, editar, suspender/reativar e excluir workspace de teste com confirmação; criar API Key e Token `osk_mcp_*`, validar exibição única do segredo, atualização de último uso e bloqueio imediato após revogação |
| Dashboard de Usabilidade dos Clientes funcional em temas claro e escuro | Dar visibilidade analítica da adoção da plataforma por período e workspace | Filtrar por período e workspace, validar renderização dos 5 conjuntos analíticos (documentos, buscas, API/MCP, usuários ativos, ranking) e alternar entre temas claro e escuro sem perda de contraste |
| Menu de contexto no rodapé da sidebar com cabeçalho limpo e botão Sair preservado | Melhorar ergonomia e centralizar controles pessoais/administrativos | Confirmar remoção de Integrações/Chaves e Observabilidade do cabeçalho, botão Sair fora do menu, badge de papel visível e exibição condicional de Observabilidade e Painel Admin apenas para Administradores |
| Modal de Perfil, Gestão de Workspaces e Wiki de Ajuda 100% operacionais | Viabilizar autoatendimento de perfil, workspaces e documentação integrada | Editar perfil (testando aviso SSO para senha e atualização imediata na sidebar), criar/editar/excluir workspace (validando proteções) e navegar por todas as 5 seções da Wiki nos temas claro e escuro |

### 5b. Métricas de sucesso

| Métrica | Baseline (fonte) | Meta | Prazo | Mín. aceitável | Responsável |
|---|---|---|---|---|---|
| Cobertura de proteção RBAC (`403 Forbidden`) em endpoints de Observabilidade e Administração | 0% (Observabilidade aberta a usuários comuns antes da entrega) | 100% dos endpoints restritos validados em testes automatizados | Entrega da release | 100% dos endpoints administrativos e de observabilidade | QA / Segurança |
| Precisão da sincronização de papel administrativo via `LLDAP_ADMIN_GROUP` | N/A (novo recurso) | 100% dos logins LLDAP refletem o estado atual do grupo | Entrega da release | 100% em testes E2E (promoção e rebaixamento) | Engenharia / QA |
| Aplicação efetiva da cota configurável na criação e ingestão | Teto fixo estático (`10000 docs`) | 100% dos workspaces usando cota dinâmica persistida | Entrega da release | 100% dos fluxos de criação e ingestão respeitando a cota | Engenharia / QA |

---

## 6. Milestones

### Milestone 1: Autenticação Corporativa via LLDAP e Governança de Administradores (OSK-50)

**Por que é um marco:** Estabelece a integração com o diretório LLDAP da GoTryx, viabiliza o login corporativo coexistindo com Google SSO e garante que o papel de Administrador seja governado exclusivamente pelo diretório.

**Funcionalidades:** US01

**Checklist de aceite:**
- [ ] Login via LLDAP funcionando na tela de login em paralelo com Google SSO
- [ ] Provisionamento JIT criando conta e vínculo inicial no primeiro login LLDAP
- [ ] Sincronização bidirecional de `LLDAP_ADMIN_GROUP` validada (promoção e rebaixamento a cada login) sem auto-promoção local
- [ ] Ambiente local com container LLDAP validando o fluxo ponta a ponta

**Aprovador:** Product Owner / Tech Lead

### Milestone 2: Segregação RBAC e Painéis Administrativos de Governança (OSK-51)

**Por que é um marco:** Entrega a camada completa de governança da plataforma, protegendo a Observabilidade para Administradores e disponibilizando controle centralizado de usuários, cotas, workspaces, integrações API/MCP e métricas de usabilidade.

**Funcionalidades:** US02, US03, US04, US05, US06, US07

**Checklist de aceite:**
- [ ] Observabilidade e rotas administrativas bloqueadas (`403 Forbidden`) para Usuários Comuns no backend e ocultas no frontend
- [ ] Módulo de Administração de Usuários operando filtros, ativação/desativação e vínculos a workspaces
- [ ] Módulo de Cotas substituindo o teto fixo de `10000 docs`, atualizado na barra "Uso do Workspace" e aplicado em criação/ingestão
- [ ] Módulo de Controles Globais de Workspaces suportando listar, criar, editar, suspender/reativar e excluir com confirmação e auditoria
- [ ] Módulo de Conexões API/MCP listando, criando, revogando e monitorando escopos (`read`, `write`, `ingest`) e último uso
- [ ] Dashboard de Usabilidade dos Clientes renderizando corretamente com filtros por período/workspace nos temas claro e escuro

**Aprovador:** Product Owner / Responsável de Segurança

### Milestone 3: Menu de Contexto na Sidebar, Perfil de Usuário e Wiki de Ajuda (OSK-49)

**Por que é um marco:** Reorganiza a experiência de navegação do Backoffice, limpa o cabeçalho superior e entrega autoatendimento completo de perfil, workspaces e documentação integrada via Wiki.

**Funcionalidades:** US08, US09, US10

**Checklist de aceite:**
- [ ] Menu de contexto flutuante funcionando no rodapé da sidebar com destaque visual do papel do usuário e botão **Sair** preservado ao lado
- [ ] Botões **Integrações / Chaves** e **Observabilidade** removidos do cabeçalho superior e acessíveis pelo menu de contexto (Observabilidade e Painel Admin restritos a Administradores)
- [ ] Modal **Editar o Usuário** salvando dados com tratamento claro de senha para contas SSO e atualização imediata na sidebar
- [ ] Modal **Editar Workspaces** criando, editando e deletando workspaces com confirmação e proteção do workspace ativo
- [ ] Modal **Ajuda** exibindo a **Wiki do OSKnow** navegável com todas as seções obrigatórias nos temas claro e escuro

**Aprovador:** Product Owner

---

## 7. Riscos e Dependências

| Risco | Impacto | Mitigação | Status |
|---|---|---|---|
| Indisponibilidade momentânea do LLDAP da GoTryx impedir acesso de administradores | Alto | Exibir falha clara sem derrubar Google SSO e garantir timeout curto com monitoramento na API de Gerenciamento | Monitorando |
| Conflito de e-mail entre conta Google existente e conta LLDAP da mesma pessoa | Médio | Definir regra determinística de vinculação/unicidade de identidade antes da implementação técnica | Pendente |
| Redução de cota abaixo do uso atual causar erro inesperado em ingestões assíncronas | Médio | Validar cota no ponto de entrada e no worker de ingestão preservando leitura e exclusão | Pendente |
| Quebra de contraste visual nos gráficos de usabilidade ou na Wiki ao alternar temas | Baixo | Utilizar exclusivamente tokens semânticos de cor do design system em claro e escuro | Pendente |

**Dependências:**

| Dependência | Tipo | Status | Impacto se bloqueado |
|---|---|---|---|
| `PRD-002` (Etapa 1 — Foundation) | Interna | Pronto | Base de autenticação, sessão, multi-tenant e Backoffice HTML5 |
| `PRD-005` (Etapa 4 — Agents & Integrations) | Interna | Pronto | Entidades de API Keys REST e tokens MCP (`osk_mcp_*`) e seus escopos |
| `PRD-006` (Etapa 5 — Maturity) | Interna | Pronto | Infraestrutura de observabilidade, trilha de auditoria e conceito de quotas |
| Conectividade de produção com o LLDAP da GoTryx (`composes_gotryx_net`) e definição do grupo `LLDAP_ADMIN_GROUP` | Externa (Infra) | Ativa em produção / Simulada em local | Impacta ativação de produção do Milestone 1 |

---

## 8. Referências

- [PRD-002: Etapa 1 — Foundation](./PRD-002-etapa-1-foundation.md) — Base de autenticação, workspaces e Backoffice
- [PRD-005: Etapa 4 — Agents & Integrations](./PRD-005-etapa-4-agents-e-integracoes.md) — API Keys REST e Tokens MCP
- [PRD-006: Etapa 5 — Maturity](./PRD-006-etapa-5-maturity.md) — Auditoria, quotas e observabilidade operacional
- [TRD — Technical Requirements Document](../trd.md) — Restrições técnicas e arquitetura de serviços
- [ADR-0001](../decisions/0001-stack-microsservicos-e-backoffice.md), [ADR-0002](../decisions/0002-persistencia-mensageria-busca-e-observabilidade.md), [ADR-0003](../decisions/0003-modelo-dados-multitenant-sessao-e-licenca.md)
- Cards Jira: `OSK-49`, `OSK-50`, `OSK-51`

---

## 9. Registro de Decisões

- **2026-12-23:** Definido `depends_on: ["002", "005", "006"]` pois este PRD estende diretamente a autenticação/multi-tenant (`PRD-002`), o controle de API Keys REST e tokens MCP (`PRD-005`) e as capacidades de quotas, auditoria e observabilidade (`PRD-006`).
- **2026-12-23:** Consolidado `OSK-50`, `OSK-51` e `OSK-49` em um único PRD (`PRD-007`) por formarem uma unidade coesa de governança de identidade, autorização administrativa e reorganização da navegação de perfil no Backoffice, estruturados em 3 milestones correspondentes.
- **2026-12-23:** Definido que o papel global de `Administrador` é exclusivamente derivado do grupo `LLDAP_ADMIN_GROUP` no LLDAP da GoTryx e sincronizado a cada login, vedando qualquer auto-promoção local.
- **2026-12-23:** Definido que a decisão técnica sobre protocolo de comunicação com o LLDAP, modelo de sessão/claims e agregação de telemetria analítica será documentada no TRD/ADR pela equipe de arquitetura.
