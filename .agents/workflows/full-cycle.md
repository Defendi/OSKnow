# Workflow Full-Cycle

## Gatilho
Execução end-to-end de um item de trabalho de software desde a concepção inicial até o release concluído.

## Pré-condições
- Card do Jira criado em `Backlog`.
- Conexão do Atlassian MCP verificada.

## Sequência de Execução
```text
REFINAMENTO DE NEGÓCIO (Backlog → Em Refinamento - Agente PO via skill brainstorming e escrever-prd em docs/prds/)
   ↓
MODELAGEM TÉCNICA (Em Refinamento → Em Arquitetura - Agente Architect via skill escrever-trd e docs/decisions/)
   ↓
ESPECIFICAÇÃO & QUEBRA (Em Arquitetura → Em Planejamento - Agente Planner via OpenSPEC em docs/specs/)
   ↓
FILA DE ESPERA (Em Planejamento → A Fazer - Aguarda início do desenvolvimento)
   ↓
IMPLEMENTAÇÃO (A Fazer → Em Desenvolvimento - Agente Developer em src/ e testes unitários)
   ↓
CODE REVIEW (Em Desenvolvimento → Em Review - Agente Reviewer; volta para Em Desenvolvimento se reprovado)
   ↓
AUDITORIA DE SEGURANÇA (Em Review → Em Segurança - Agente Security; volta para Em Desenvolvimento se reprovado)
   ↓
TESTES HERMÉTICOS & QA (Em Segurança → Em Testes - Agente Tester; volta para Em Desenvolvimento se reprovado)
   ↓
DOCUMENTAÇÃO TÉCNICA (Em Testes → Em Documentação - Agente Documentation em docs/ e README)
   ↓
RELEASE & FECHAMENTO (Em Documentação → Pronto para Release → Concluído - Agente Release executando Build, Deploy, anotações de execução e fechamento hierárquico integral)
```

## Sequência de Quality Gates
1. **Brainstorming Gate**: Intenção, limites e restrições alinhados colaborativamente com o humano.
2. **PRD Gate**: Regras de negócio, personas e User Stories formalizadas pelo agente de P.O.
3. **TRD Gate**: Restrições técnicas globais, stack e NFRs consolidados em `docs/trd.md`.
4. **OpenSPEC Gate**: Somente após PRD e TRD aprovados; critérios de aceitação Given-When-Then 100% testáveis.
5. **Architecture Gate**: Modularidade verificada, ADRs registradas, Zero Trust em segredos.
6. **Implementation Gate**: Zero erros de sintaxe, tipagem estrita, testes unitários herméticos passando.
7. **Review Gate**: 100% aprovado pelo revisor; comentários pontuais abertos para ajustes.
8. **Testing Gate**: Tríade hermética 100% verde (`ruff check`, `ruff format`, `pytest` ou equivalente).
9. **Documentation Gate**: Documentação técnica sincronizada com o código real entregue.
10. **Release Gate**: Ciclo de entrega finalizado (Build, Deploy e validação operacional em runtime atendendo ao card superior na hierarquia História > Épico > Tarefa), anotações registradas e tag semântica enviada ao GitHub.

## Condições de Saída
- Ciclo de entrega executado com sucesso (Build e Deploy validados em runtime operacional).
- Todos os cards da árvore hierárquica (Tarefas, Épicos e História) fechados em `Concluído` com anotações de execução registradas (nenhum card permanece aberto).
- Branch mesclada na `main`, PRD marcado como `concluido` e documentação sincronizada.
