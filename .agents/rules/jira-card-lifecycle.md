# Regras de Movimentação e Ciclo de Vida dos Cards no Jira

Este documento define as regras estritas de abertura, tipagem e movimentação de status dos cards no Jira, garantindo que **cada etapa do processo seja de responsabilidade de um agente especializado** com critérios de entrada e saída (Definition of Done) bem delimitados.

---

## 1. Regras para Abertura de Cards
- **Cards de História (Story)**: Destinados a contar a história do usuário. Somente podem ser abertos para agrupar épicos.
- **Cards de Épicos (Epic)**: Servem para agrupar as tarefas subdividindo por ação dentro da história.
- **Cards de Tarefas (Task)**: São os cards nos quais os agentes de execução vão se basear, podendo ser para Features ou Bugs.

---

## 2. Mapeamento de Status, Agentes e Transições

O ciclo de vida padrão de qualquer card obedece rigorosamente ao modelo **1 Etapa = 1 Agente Responsável**:

```mermaid
flowchart TD
    Backlog["1. Backlog\n(Triagem / Humano)"] -->|Card Selecionado| Refinamento["2. Em Refinamento\n(PO Agent)"]
    Refinamento -->|PRD Aprovado| Arquitetura["3. Em Arquitetura\n(Architect Agent)"]
    Arquitetura -->|TRD & ADRs Aprovados| Planejamento["4. Em Planejamento\n(Planner Agent)"]
    Planejamento -->|OpenSPEC & Tasks Prontas| AFazer["5. A Fazer\n(Fila de Execução)"]
    AFazer -->|Início da Implementação| Desenvolvimento["6. Em Desenvolvimento\n(Developer Agent)"]
    Desenvolvimento -->|Código & Testes Unitários OK| Review["7. Em Review\n(Reviewer Agent)"]
    
    Review -->|Com Apontamentos| Desenvolvimento
    Review -->|Aprovado 100%| Seguranca["8. Em Segurança\n(Security Agent)"]
    
    Seguranca -->|Vulnerabilidades Encontradas| Desenvolvimento
    Seguranca -->|Aprovado 100%| Testando["9. Em Testes\n(Tester Agent / QA)"]
    
    Testando -->|Falha em Testes / Bugs| Desenvolvimento
    Testando -->|100% Verde| Documentacao["10. Em Documentação\n(Documentation Agent)"]
    
    Documentacao -->|Docs Sincronizados| ProntoRelease["11. Pronto para Release\n(Release Agent)"]
    ProntoRelease -->|Tag & Changelog Concluídos| Concluido["12. Concluído\n(Fechamento do Card)"]
```

| Ordem | Status Canônico | Status / Transição no Board `OSK` | Agente Responsável | Artefato de Entrada | Trabalho Executado | Critério de Saída (DoD da Etapa) |
|:---:|:------------------------ |:---------------------------------- |:------------------ |:------------------- |:------------------ |:-------------------------------- |
| **1** | **Backlog** | `Backlog` (ID `11`) | *Humano / Triage* | Ideia ou Demanda Bruta | Triagem inicial e priorização da demanda | Card aceito para especificação formal |
| **2** | **Em Refinamento** | `Backlog` (ID `11`) | `po` | Card Bruto | Brainstorming com stakeholder + Regras de negócio | PRD aprovado em `docs/prds/PRD-NNN.md` |
| **3** | **Em Arquitetura** | `Backlog` (ID `11`) | `architect` | PRD aprovado | Modelagem de dados, limites de sistema e ADRs | TRD atualizado em `docs/trd.md` + ADRs |
| **4** | **Em Planejamento** | `Backlog` (ID `11`) | `planner` | PRD + TRD | Quebra técnica detalhada e cenários executáveis | OpenSPEC em `docs/specs/` + Tasks no Jira |
| **5** | **A Fazer** | `A fazer` (ID `21`) | *(Fila de Espera)* | OpenSPEC validado | Aguardando capacidade de desenvolvimento | Alocação do card para o desenvolvedor |
| **6** | **Em Desenvolvimento** | `Fazendo` (ID `31`) | `developer` | OpenSPEC | Implementação do código + testes unitários | Build passando e testes unitários 100% |
| **7** | **Em Review** | `Review` (ID `41`) | `reviewer` | PR / Git Diff | Revisão de padrões, clean code e arquitetura | Aprovação do Review Gate sem ressalvas |
| **8** | **Em Segurança** | `Review` (ID `41`) | `security` | Código em Review | Auditoria SAST, segredos e dependências | Aprovação do Security Gate sem vulnerabilidades |
| **9** | **Em Testes** | `Testar` (ID `51`) | `tester` | Branch com build | Suíte hermética completa, lint, tipos e testes | 100% testes verdes (Testing Gate) |
| **10** | **Em Documentação** | `Testar` (ID `51`) | `documentation` | Código validado | Atualização de docs, README e referências | Docs sincronizados com a codebase real |
| **11** | **Pronto para Release** | `Feito` (ID `61`) *(após release)* | `release` | Docs sincronizados | Versionamento semântico (SemVer), tags e release notes | Tag criada e release notes publicadas |
| **12** | **Concluído** | `Feito` (ID `61`) | *Sistema / Release* | Release finalizada e runtime 100% operacional | Encerramento do ciclo de vida | Entrega 100% integrada e comprovadamente operacional em runtime real no sistema alvo |

> **Nota de Resolução de IDs de Transição:** Cada espaço e projeto no Jira possui IDs numéricos próprios de status e transições. O agente deve inspecionar as transições disponíveis dinamicamente via MCP Atlassian (`getTransitionsForJiraIssue`) ou REST API (`/rest/api/3/issue/{key}/transitions`) para resolver o ID correspondente ao status desejado.

> **Fluxo Oficial de Transições no Board `OSK`:**
> **`Backlog` (`11`) → `A fazer` (`21`) → `Fazendo` (`31`) → `Review` (`41`) → `Testar` (`51`) → `Feito` (`61`)**
>
> - Enquanto um card executa sub-etapas dentro da mesma coluna do board `OSK` (ex.: `Review` e `Em Segurança` em `Review`, ou `Em Testes` e `Em Documentação` em `Testar`), o agente registra o avanço via comentário obrigatório no Jira e só move para **`Feito` (`61`)** após 100% de validação em runtime real e fechamento da release/documentação.

---

## 3. Regras Operacionais Detalhadas por Etapa

### 2.0 Criação e Preenchimento Obrigatório dos Cards (Nunca Deixar Vazio)
- **Proibição de Cards Vazios**: Nenhum card no Jira pode ser criado ou mantido com a descrição em branco (`description: null` ou apenas com o título/summary).
- **Sincronização Contínua**: O orquestrador e subagentes devem manter a descrição do card refinada e atualizada conforme o escopo e as decisões de arquitetura evoluem.

#### Regras de Criação de Cards de Tarefas (Implementação ou Correção)
> **Atenção:** As regras a seguir aplicam-se **estritamente a cards de tarefas (`Task` / `Subtask`) de implementação ou correção de bugs**. **Não se aplicam a cards de História (`Story`) ou Épicos (`Epic`)**, que servem para agrupamento macro.

Todo card de tarefa técnica de implementação ou correção deve conter obrigatoriamente as 7 seções:
1. **📌 Título da Tarefa (Resumo)**: Linha curta e direta no formato `Ação + Componente/Contexto` (Ex: *Implementar endpoint de paginação na API de listagem de produtos*).
2. **📖 Contexto e Objetivo (Background)**: Breve explicação do motivo pelo qual a tarefa é necessária e qual valor ela agrega. Dica para IA: explicar a dor atual ou funcionalidade macro para situar o agente no fluxo do software.
3. **🎯 Critérios de Aceitação (User Stories / Requisitos)**: Lista em tópicos do comportamento esperado após a implementação. Dica para IA: usar formato funcional ou comportamental (ex: `Dado que... Quando... Então...`).
4. **🛠️ Regras de Negócio e Restrições**: Limites do que pode e não pode ser feito (segurança, permissões, limites). Dica para IA: explicitar o que **não** fazer para evitar alucinações.
5. **💻 Especificações Técnicas (Arquitetura)**: Onde alterar o código e quais tecnologias/padrões usar (arquivos de referência, tabelas, dependências, design patterns do projeto).
6. **🧪 Cenários de Testes Necessários**: Testes automatizados (unitários, integração, e2e) a serem escritos ou validados, discriminando casos de sucesso e casos de erro.
7. **📤 Definição de Pronto (Definition of Done - DoD)**: Checklist final para considerar a tarefa concluída com sucesso (documentação, cobertura de testes, linter 100% limpo).

### 2.1 Refinamento de Negócio (`Em Refinamento` - Responsável: `po`)
- **Entrada:** Card em `Backlog` é movido para `Em Refinamento`.
- O agente `po` executa a skill `brainstorming` com o stakeholder e consolida o problema em `docs/prds/PRD-NNN-<slug>.md`.
- **Transição:** Quando o PRD estiver com status `pronto`, o `po` transiciona o card para `Em Arquitetura`.

### 2.2 Modelagem Técnica (`Em Arquitetura` - Responsável: `architect`)
- **Entrada:** PRD aprovado.
- O agente `architect` sincroniza as diretrizes técnicas em `docs/trd.md`, registra decisões em `docs/decisions/` (ADRs) e avalia limites de segurança.
- **Transição:** Finalizada a modelagem, transiciona o card para `Em Planejamento`.

### 2.3 Especificação e Planejamento (`Em Planejamento` - Responsável: `planner`)
- **Entrada:** PRD e TRD aprovados.
- O agente `planner` cria a especificação executável OpenSPEC em `docs/specs/<jira>-<slug>.md`, decompõe a história em tarefas atômicas e critérios de aceite Given-When-Then.
- **Transição:** Com o OpenSPEC concluído e validado, o card é movido para `A Fazer`.

### 2.4 Fila de Espera (`A Fazer`)
- O card aguarda disponibilidade de alocação técnica. Nenhum agente edita o card neste status.

### 2.5 Implementação Técnica (`Em Desenvolvimento` - Responsável: `developer`)
- **Entrada:** Ao assumir a tarefa, o `developer` move o card para `Em Desenvolvimento`.
- Cria a branch de trabalho, implementa a lógica em `src/`, escreve testes unitários em `tests/` e garante que linter e tipagem passem localmente.
- **Transição:** Com os testes unitários passando, move o card para `Em Review`.

### 2.6 Revisão de Código (`Em Review` - Responsável: `reviewer`)
- **Entrada:** O card chega em `Em Review`.
- O agente `reviewer` inspeciona o diff em relação à `main` e valida aderência aos padrões de código (`coding-standards.md`) e ao OpenSPEC.
- **Desfecho:**
  - **Com apontamentos impeditivos:** Registra comentários pontuais no card e devolve para **`Em Desenvolvimento`**.
  - **Aprovado 100%:** Transiciona o card para **`Em Segurança`**. Sugestões não bloqueantes geram novos cards em `Backlog`.

### 2.7 Auditoria de Segurança (`Em Segurança` - Responsável: `security`)
- **Entrada:** Código aprovado no Code Review.
- O agente `security` valida isolamento de credenciais, dependências vulneráveis e riscos de injeção.
- **Desfecho:**
  - **Com vulnerabilidades:** Registra comentários técnicos de correção e devolve para **`Em Desenvolvimento`**.
  - **Aprovado:** Transiciona o card para **`Em Testes`**.

### 2.8 Suíte de Testes e QA (`Em Testes` - Responsável: `tester`)
- **Entrada:** Código seguro e revisado.
- O agente `tester` executa a tríade hermética de qualidade da linguagem (lint, formatação, checagem estática de tipos e suíte completa de testes).
- **Desfecho:**
  - **Com falhas ou bugs:** Registra os erros com logs detalhados e devolve para **`Em Desenvolvimento`**.
  - **100% Verde:** Transiciona o card para **`Em Documentação`**.

### 2.9 Sincronização de Documentação (`Em Documentação` - Responsável: `documentation`)
- **Entrada:** Funcionalidade testada e validada.
- O agente `documentation` atualiza guias de uso, contratos de API, documentação técnica em `docs/` e o `README.md`.
- **Transição:** Documentação validada e sem links quebrados, move o card para **`Pronto para Release`**.

### 2.10 Empacotamento e Fechamento (`Pronto para Release` - Responsável: `release`)
- **Entrada:** Código, testes e documentação finalizados.
- O agente `release` compila o changelog, gera as release notes em `docs/execution/release-vX.Y.Z.md`, cria a tag de versão SemVer (`git tag -a vX.Y.Z`), efetua push de tags e cria a GitHub Release.
- **Descritivo Rico e Estruturado no GitHub (Obrigatório):** Ao publicar a release no GitHub (`gh release create`), o corpo deve conter obrigatoriamente:
  * **Visão Geral da Versão:** Propósito e impacto da release.
  * **Melhorias e Novas Funcionalidades:** Lista de novas capacidades com cards Jira.
  * **Correções Aplicadas (Bug Fixes):** Diagnóstico das falhas, causas corrigidas e impacto operacional.
  * **Segurança e Governança:** Blindagem de dados, isolamento Zero-Trust e compliance.
  * **Guia de Atualização:** Passos práticos para instalação/upgrade.
- **Comentário para Humanos Leigos (Obrigatório):** Antes de mover para `Concluído`, o agente deve gerar e publicar no card do Jira um resumo em linguagem não técnica voltado a humanos leigos (conforme `.agents/templates/layperson-summary-comment.md`), explicando o que mudou, os benefícios e as ações tomadas.
- **Validação em Runtime Obrigatória:** Antes de transicionar para `Concluído`, a entrega deve estar comprovadamente 100% operacional no ambiente de execução real.
- **Transição:** Move o card para **`Concluído`**.

---

## 4. Diretrizes de Comentários, Rejeições e Sugestões

1. **Comentários Pontuais por Falha:** Em caso de retorno para `Em Desenvolvimento` (seja por Review, Segurança ou Testes), cada problema deve ser registrado em comentário individual no Jira com arquivo, linha, motivo e ação recomendada.
2. **Retorno Direto:** Se houver rejeição no Review, Segurança ou Testes, o card **retorna diretamente para `Em Desenvolvimento`**, sem precisar reabrir todo o ciclo de planejamento a menos que haja mudança explícita de escopo.
3. **Desdobramento de Sugestões:** Melhorias que não sejam impeditivas para a entrega atual nunca devem bloquear o card; o agente deve registrá-las como novos cards no `Backlog` com link para o card original.
4. **Resumo Executivo para Humanos Leigos ao Fechar Cards:** Todo encerramento de card de tarefa (Feature ou Bug) exige obrigatoriamente um comentário final com resumo em linguagem leiga, acessível a stakeholders, diretores e usuários de negócio, detalhando o que foi feito, o ganho prático e os testes realizados.

---

## 5. Regras Adicionadas à Governança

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
1. **Proibição de Mascarar Entregas:** É terminantemente proibido mascarar a entrega ou avançar o card falsamente como concluído;
2. **Parada Imediata e Registro no Jira:** O agente deve parar a esteira imediatamente, registrar um comentário detalhado no Jira (`addCommentToJiraIssue`) documentando as evidências do bloqueio;
3. **Notificação Formal ao Humano:** Deve notificar formalmente o operador humano no chat, descrevendo com precisão técnica qual infraestrutura, credencial ou estrutura externa precisa ser providenciada para desbloquear a tarefa.

