---
name: jira-management
description: Manage Jira issue lifecycle, status transitions, itemized comments, and traceability links across project workflows. Use when updating Jira issue status, logging progress, adding comments, or managing work item transitions.
---

# Skill de Gerenciamento do Jira

## Objetivo
Gerenciar o ciclo de vida de issues do Jira, transições de status, comentários detalhados e links de rastreabilidade em todo o projeto `MCPS`.

## Entradas
- Chave da Issue do Jira (`MCPS-xxx`)
- ID de transição / status desejado
- Comentários de atualização de fase e artefatos

## Pré-condições
- Conexão ativa com o Atlassian MCP ou credenciais válidas da REST API.
- Conformidade com `.agents/rules/jira-card-lifecycle.md` e `.agents/rules/jira.md`.

## Regras para Abertura de Cards
- **Cards de História (Story)**: Destinados a contar a história do usuário. Somente podem ser abertos para agrupar épicos.
- **Cards de Épicos (Epic)**: Servem para agrupar as tarefas subdividindo por ação dentro da história.
- **Cards de Tarefas (Task)**: São os cards nos quais os agentes de execução vão se basear, podendo ser para Features ou Bugs.

### Regras de Criação de Cards de Tarefas (Implementação ou Correção)
> **Atenção:** As regras abaixo aplicam-se **exclusivamente aos cards de tarefas técnicas (`Task` / `Subtask`) de implementação ou correção de bugs**. **Não valem para cards de História (`Story`) ou Épicos (`Epic`)**.

Todo card de tarefa técnica deve ser preenchido estruturando obrigatoriamente as 7 seções:
1. **📌 Título da Tarefa (Resumo)**: Formato `Ação + Componente/Contexto` (Ex: `Implementar endpoint de paginação na API de listagem de produtos`).
2. **📖 Contexto e Objetivo (Background)**: Breve explicação da necessidade, dor atual ou funcionalidade macro para situar o agente.
3. **🎯 Critérios de Aceitação (User Stories / Requisitos)**: Lista em tópicos do comportamento esperado (preferencialmente formato comportamental `Dado que... Quando... Então...`).
4. **🛠️ Regras de Negócio e Restrições**: Limites de permissão, validações de segurança e explicitação do que **não** fazer para evitar alucinações.
5. **💻 Especificações Técnicas (Arquitetura)**: Arquivos de referência a alterar, tecnologias/ORMs, tabelas de banco e design patterns existentes no projeto.
6. **🧪 Cenários de Testes Necessários**: Testes automatizados obrigatórios (unitários, integração ou e2e), especificando casos de sucesso e casos de erro.
7. **📤 Definição de Pronto (Definition of Done - DoD)**: Checklist de encerramento da tarefa (documentação JSDoc/docstrings, cobertura de testes > 80%, zero warnings de linter).


## Procedimento
1. Verificar o status atual do card.
2. Determinar o ID de transição necessário de acordo com a state machine oficial:
   - `Backlog` (`10012`, transição `20`)
   - `A Fazer` (`10057`, transição `30`)
   - `Em Andamento` (`3`, transição `40`)
   - `Pronto para Review` (`10099`, transição `50`)
   - `Review` (`10100`, transição `60`)
   - `Pronto Para Testar` (`10101`, transição `70`)
   - `Testando` (`10102`, transição `80`)
   - `Concluído` (`10011`, transição `90`)
3. Executar a transição utilizando a ferramenta Atlassian MCP (`transitionJiraIssue`) ou REST API.
4. Adicionar comentário formatado descrevendo o resultado da fase, artefatos anexados e links.
   - **Ao transicionar para `Concluído` (Fechamento de Task de Feature ou Bug):**
     * **Critério Inegociável de Conclusão (100% Operacional em Runtime):** Validar que a entrega está 100% implementada, integrada e comprovadamente operacional em seu ambiente de execução real no sistema alvo (runtime ativa, serviço carregado e funcionando na prática) antes de encerrar o ciclo.
     * Incluir obrigatoriamente o **Resumo para Humanos Leigos** formatado conforme `.agents/templates/layperson-summary-comment.md`, detalhando o que foi feito, o benefício e as ações realizadas de forma acessível a stakeholders.
5. Se sugestões não bloqueantes forem registradas, criar novas tasks no Jira em `Backlog`.
6. **Protocolo de Bloqueio e Escalação de Infraestrutura ao Humano:** Caso encontre impossibilidade de disponibilizar a tarefa em estado 100% operacional por ausência de infraestrutura, acessos/credenciais ou dependências externas:
   - É terminantemente proibido mascarar a entrega ou avançar o card falsamente como concluído;
   - Parar a esteira imediatamente e registrar comentário detalhado via `addCommentToJiraIssue` documentando evidências do bloqueio;
   - Notificar formalmente o operador humano no chat com os requisitos técnicos exatos para desbloqueio.

## Saídas
- Status do card atualizado no Jira.
- Comentários documentados e trilha de auditoria no card.

## Validação
- Transição bem-sucedida sem erros de API.
- Status refletido com precisão no board do Jira.

## Condições de Falha
- Salto de status não autorizado violando a state machine do ciclo de vida.
- Falha de autenticação ou API do Jira inacessível.
