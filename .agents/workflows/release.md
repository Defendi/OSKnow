# Workflow de Release

## Gatilho
Conclusão de milestone, lote de cards finalizados em `Concluído` ou gatilho explícito de release.

## Pré-condições
- Todos os cards associados do Jira em `Concluído`.
- Todos os quality gates satisfeitos na `main`.

## Passos
1. **Identificação do Card Superior na Ordem:** Identifique a raiz hierárquica da demanda no Jira (História > Épico > Tarefa). O escopo e consolidação do Build, Deploy e anotações dependem diretamente do card mais superior.
2. **Build (História, Épico ou Tarefa):**
   - Execute o build da aplicação/pacote correspondente ao nível da demanda (compilação, verificação de artefatos, empacotamento ou containerização).
3. **Deploy (História, Épico ou Tarefa):**
   - Execute o deploy/disponibilização no ambiente de execução/runtime alvo.
   - **Validação Operacional em Runtime (Critério Inegociável de Conclusão):** Assegure que a entrega está 100% implementada, integrada e comprovadamente operacional em runtime ativo no sistema alvo. Se houver impedimento por infraestrutura/credenciais, aplique o **Protocolo de Bloqueio e Escalação de Infraestrutura ao Humano** (parada imediata, comentário no Jira via `addCommentToJiraIssue` e notificação no chat).
4. **Anotação da Execução e Fechamento Integral dos Cards:**
   - **Registro das Anotações de Execução:** Para cada card (e de forma consolidada no card superior), registre no Jira o resumo técnico das execuções, evidências de testes e o comentário com o **Resumo para Humanos Leigos** utilizando `.agents/templates/layperson-summary-comment.md`.
   - **Fechamento em Cascata (Nenhum Card Aberto):** Feche formalmente todas as Tarefas subordinadas, todos os Épicos intermediários e a História mais superior, movendo-os todos para `Concluído`. **Nenhum card associado à entrega pode permanecer aberto.**
5. Determine a nova versão semântica (SemVer: Major.Minor.Patch).
6. Gere as release notes a partir dos cards concluídos do Jira e do commit log utilizando `.agents/templates/release-notes.md`.
7. Crie a release tag: `git tag -a vX.Y.Z -m "Release vX.Y.Z"`.
8. Faça push do commit e da tag para o remoto do GitHub (`git push origin main --tags`).
9. Publique a Release no GitHub com descritivo estruturado contendo Visão Geral, Melhorias, Correções (Bug Fixes), Segurança e Guia de Atualização: `gh release create vX.Y.Z -F docs/execution/release-vX.Y.Z.md -t "vX.Y.Z"`.
10. Notifique os stakeholders e feche a versão de release no Jira.

## Artefatos
- `docs/execution/release-vX.Y.Z.md`
- Release tag do Git `vX.Y.Z`
- Registro de GitHub Release

## Quality Gates
- Release Gate: todos os gates predecessores satisfeitos, working tree limpa, build verificado.

## Condições de Saída
- Release publicada, versão com tag criada, milestone do Jira fechado.

## Tratamento de Falhas
- Se o build de release falhar, não publique a tag. Reverta ou aplique patch em uma nova branch de release.
