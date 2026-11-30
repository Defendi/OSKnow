# Workflow de Implementação

## Gatilho
Coleta de um card em `A Fazer` pelo subagent desenvolvedor.

## Pré-condições
- Card em `A Fazer`.
- Plano de implementação aprovado.

## Etapas
1. Transicionar o card do Jira de `A Fazer` para `Em Andamento` (status ID `3`, transition `40`).
2. Adicionar comentário no Jira sinalizando o início do desenvolvimento.
3. Criar/fazer checkout da feature branch: `feature/<jira>-<short-description>`.
4. **Verificação de Contratos Prévios:** Confirmar que `docs/execution/<jira>-plan.md` define claramente as interfaces, métodos e DTOs. Caso haja contratos ausentes ou ambíguos, pausar e reportar ao Arquiteto/Planner (não inventar contratos).
5. **Ciclo TDD - Fase RED:** Escrever testes unitários herméticos em `tests/unit/` baseados nos contratos e critérios de aceitação. Executar `.venv/bin/pytest` e comprovar que falham deterministicamente.
6. **Ciclo TDD - Fase GREEN:** Implementar o código mínimo de produção em `src/` estritamente necessário para fazer os testes passarem.
7. **Ciclo TDD - Fase REFACTOR:** Refatorar o código, garantindo tipagem estrita (`mypy src/`), formatação (`ruff format`) e linting (`ruff check --fix`), sem quebrar os testes (garantindo status 100% verde).
8. **Testes de Integração de Adaptadores (se aplicável):** Implementar e executar testes em `tests/integration/` para validar adaptadores contra fixtures herméticas.
9. Assim que todos os testes unitários e de integração estiverem 100% verdes, transicionar o card para `Pronto para Review` (status ID `10099`, transition `50`).
10. Adicionar comentário no Jira com o resumo do diff, evidências do ciclo TDD e prontidão para review e auditoria de QA.

## Artefatos
- Código-fonte de produção (`src/`)
- Testes unitários (`tests/`)
- Logs de testes aprovados

## Quality Gates
- Implementation Gate: zero erros de compilação/sintaxe, 100% dos testes unitários passando, zero código de debug não commitado.

## Condições de Saída
- Card movido para `Pronto para Review`.

## Tratamento de Falhas
- Se a implementação encontrar ambiguidades arquiteturais bloqueantes, reportar o apontamento ao arquiteto e pausar o desenvolvimento.
