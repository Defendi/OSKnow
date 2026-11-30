# Manual Operacional do Harness

Este documento define a mecânica operacional do Application Development Harness sob `.agents/`.

## 1. Como Usar o Harness

O harness fornece uma infraestrutura de engenharia de software automatizada e orientada por especificações. Sempre que um agente atuar em um item de trabalho:

1. Validar pré-condições e conectividade com o Jira.
2. Identificar o workflow necessário em `.agents/workflows/`.
3. Carregar o perfil de papel relevante de `.agents/agents/`.
4. Carregar apenas as regras específicas de `.agents/rules/` e skills de `.agents/skills/` necessárias para a etapa atual.
5. Aplicar o perfil de linguagem de `.agents/languages/<language>/`.
6. Aplicar os Quality Gates antes da transição de estado.

## 2. Protocolo de Seleção de Regras

Não carregue todas as regras no contexto simultaneamente. Selecione as regras com base na atividade:
- Arquitetura / Design: `architecture.md`, `security.md`
- Implementação / Codificação: `coding-standards.md`, `security.md`, `<language>/rules.md`
- Testes / Verificação: `testing.md`
- Gestão de Trabalho & Rastreamento: `jira.md`, `jira-card-lifecycle.md`
- Controle de Versão: `git.md`
- Documentação: `documentation.md`

## 3. Protocolo de Seleção de Skills

Skills são capacidades funcionais modulares localizadas sob `.agents/skills/`.
Carregue uma skill apenas ao executar seu procedimento específico:
- Brainstorming & Ideação: `.agents/skills/brainstorming/SKILL.md` (obrigatório antes do trabalho criativo)
- Product Requirements Document (PRD): `.agents/skills/escrever-prd/SKILL.md`
- Technical Requirements Document (TRD): `.agents/skills/escrever-trd/SKILL.md`
- Análise de Requisitos: `.agents/skills/requirements-analysis/SKILL.md`
- Escrita de Especificação OpenSPEC: `.agents/skills/specification/SKILL.md`
- Design de Arquitetura: `.agents/skills/architecture-design/SKILL.md`
- Implementação: `.agents/skills/implementation/SKILL.md`
- Testes Herméticos: `.agents/skills/testing/SKILL.md`
- Code Review: `.agents/skills/code-review/SKILL.md`
- Security Review: `.agents/skills/security-review/SKILL.md`
- Gestão do Ciclo de Vida de Cards no Jira: `.agents/skills/jira-management/SKILL.md`
- Sincronização de Documentação: `.agents/skills/documentation/SKILL.md`

## 4. Protocolo de Seleção de Workflows

Execute tarefas estritamente de acordo com os workflows de ciclo de vida definidos em `.agents/workflows/`:
- Onboarding de projeto: `bootstrap.md`
- Exploração do espaço do problema & Brainstorming: `discovery.md`
- Formalização de requisitos OpenSPEC: `specification.md`
- Modelagem de sistemas & ADRs: `architecture.md`
- Decomposição de tarefas: `planning.md`
- Desenvolvimento: `implementation.md`
- Verificação hermética: `testing.md`
- Inspeção multifacetada: `review.md`
- Sincronização de conhecimento: `documentation.md`
- Empacotamento para entrega: `release.md`
- Fluxo contínuo ponta a ponta: `full-cycle.md`

## 5. Especialização & Delegação de Agentes

As tarefas devem seguir o gate estrito de papéis:
- **Orchestrator (Main Agent)**: Coordena, despacha subagentes, gerencia o status e as transições do Jira. Proibido de editar código diretamente.
- **Product Owner (P.O.)**: Lidera a descoberta de problemas, regras de negócio, User Stories e elabora PRDs em `docs/prds/`.
- **Architect**: Elabora o Technical Requirements Document (`docs/trd.md`), ADRs, arquitetura de sistemas e especificações formais do OpenSPEC (`docs/specs/`).
- **Developer**: Implementa código e testes unitários estritamente baseados nas especificações OpenSPEC.
- **Tester**: Executa suítes de testes herméticos, testes de regressão e validação de cobertura.
- **Reviewer**: Realiza code review estático, checagens de aderência e feedback construtivo.
- **Security**: Valida isolamento de credenciais, scans de vulnerabilidades e controle de acesso.
- **Documentation**: Sincroniza especificações, documentos de arquitetura e referências técnicas.
- **Release**: Prepara tags de versão, release notes e pacotes de entrega.

## 6. Carregamento do Perfil de Linguagem

O perfil de linguagem ativo é determinado por `.agents/config/harness.yaml` e `.agents/config/language.yaml`.
Carregue:
- Definições de perfil: `.agents/languages/<selected-language>/PROFILE.md`
- Regras específicas da linguagem: `.agents/languages/<selected-language>/rules.md`
- Comandos de execução da toolchain: `.agents/languages/<selected-language>/toolchain.md`

## 7. Precedência de Configuração

Quando existirem diretivas conflitantes, resolva-as nesta ordem:
1. `AGENTS.md` (Contrato Raiz Canônico)
2. `.agents/rules/jira-card-lifecycle.md` (Máquina de Estados Estrita do Jira)
3. `.agents/rules/` (Regras Fundamentais de Disciplina)
4. `.agents/languages/<language>/rules.md` (Especificidades da Linguagem)
5. Arquivos individuais de workflow e skill.

## 8. Protocolo de Handoff

As transições de estado entre agentes devem produzir artefatos persistentes e rastreáveis utilizando templates de `.agents/templates/`:
- Brainstorming → PRD: `docs/prds/PRD-<number>-<slug>.md` (elaborado pelo agente P.O.)
- PRD → TRD: `docs/trd.md` + `docs/decisions/<number>-<title>.md` (elaborado pelo agente Architect)
- TRD & PRD → OpenSPEC: `docs/specs/<jira>-<slug>.md` (metodologia OpenSPEC)
- OpenSPEC → Arquitetura: `docs/architecture/<jira>-<slug>.md`
- Arquitetura → Planejamento: `docs/execution/<jira>-plan.md`
- Implementação → Review: Código-fonte + Testes + Resumo de diff
- Review → Testes / Handoff: `docs/execution/<jira>-review.md`
- Testes → Release / Done: Relatório de execução de testes + Quality gates verificados

## 9. Regras Adicionadas à Governança

### Ciclo de Entrega (Build, Deploy, Anotação e Fechamento Integral)
O ciclo de entrega de qualquer demanda de software é composto obrigatoriamente por três etapas operacionais integradas:
1. **Build** (História, Épico ou Tarefa): Compilação, empacotamento e geração dos artefatos executáveis ou distribuições.
2. **Deploy** (História, Épico ou Tarefa): Publicação, disponibilização e ativação no ambiente de execução/runtime alvo.
3. **Anotação da Execução e Fechamento dos Cards**: Registro completo das evidências de execução técnica, resumo para stakeholders e encerramento formal dos cards no Jira.

#### Dependência do Card Mais Superior na Ordem (Hierarquia: História > Épico > Tarefa)
O Build, o Deploy e as anotações dependem estritamente do **card mais superior na ordem hierárquica** da demanda em execução:
- **Demanda orientada a História (Story como raiz):** Caso a entrega pertença a uma História (que agrupa Épicos e Tarefas), o Build consolidado, o Deploy final e as anotações globais de entrega ocorrem ancorados no nível da História, após a prontidão das tarefas e épicos subordinados.
- **Demanda orientada a Épico (Epic como raiz):** Caso a entrega pertença a um Épico sem História superior (agrupando Tarefas), o Build, o Deploy e as anotações consolidam-se no nível do Épico após a execução das tarefas subordinadas.
- **Demanda isolada em Tarefa (Task isolada):** Caso a demanda seja uma Tarefa pontual ou Bug Fix independente, o Build, Deploy e anotações ocorrem diretamente no escopo da respectiva Tarefa.

#### Regra Inegociável: Nenhum Card Aberto Após a Conclusão
Ao finalizar o ciclo de entrega, **nenhum card da árvore de trabalho deve permanecer aberto**:
- Todas as Tarefas filhas, Épicos intermediários e a História mais superior devem ser obrigatoriamente transicionados para **`Concluído`**.
- O fechamento ocorre de forma consistente (todas as tarefas executadas fechadas, o épico agrupador fechado e a história consolidada fechada).
- É terminantemente proibido deixar cards órfãos, subtarefas pendentes ou cards pais abertos após a conclusão e validação operacional da entrega.

### Critério Inegociável de Conclusão (100% Operacional em Runtime)
Uma tarefa ou bug somente pode ser considerada executada e transicionada para Concluído quando a entrega estiver 100% implementada, integrada e comprovadamente operacional em seu ambiente de execução real (runtime ativa, serviço carregado, integrado e funcionando na prática de ponta a ponta, e não apenas como código estático commitado em repositório ou testes teóricos/mockados). A validação em execução real no sistema alvo é obrigatória antes de encerrar o ciclo.

### Protocolo de Bloqueio e Escalação de Infraestrutura ao Humano
Caso o agente encontre qualquer impossibilidade de implementar, configurar ou disponibilizar a tarefa em estado 100% operacional por ausência de infraestrutura, falta de acessos/credenciais, dependências externas não provisionadas ou restrições de ambiente:
- É terminantemente proibido mascarar a entrega ou avançar o card falsamente como concluído;
- O agente deve parar a esteira imediatamente, registrar um comentário detalhado no Jira (`addCommentToJiraIssue`) documentando as evidências do bloqueio;
- Deve notificar formalmente o operador humano no chat, descrevendo com precisão técnica qual infraestrutura, credencial ou estrutura externa precisa ser providenciada para desbloquear a tarefa.

