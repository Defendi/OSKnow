# Regras de Governança do Jira

## 1. Rastreabilidade
- Todo código de produção, documentos de arquitetura, especificações e planos de teste devem ser rastreáveis a uma issue do Jira (`MCPS-xxx`).
- Branches, commits e pull requests devem conter o prefixo ou referenciar a chave da issue: `feat(MCPS-123): ...`.

## 2. Governança de Status
- As transições devem refletir estritamente o progresso real de acordo com `.agents/rules/jira-card-lifecycle.md`.
- Sem pular etapas: os cards devem passar por Review e Testing antes de chegar a Concluído.
- Comentários devem acompanhar cada transição de etapa, fornecendo links para artefatos e diffs.
- Critério Inegociável de Conclusão: a transição para `Concluído` exige entrega 100% implementada, integrada e comprovadamente operacional em runtime real.
- Em caso de bloqueio por infraestrutura ou dependências, acione imediatamente o Protocolo de Bloqueio e Escalação de Infraestrutura ao Humano.

## 3. Regras para Abertura de Cards e Hierarquia
- **Cards de História (Story)**: Destinados a contar a história do usuário. Somente podem ser abertos para agrupar épicos.
- **Cards de Épicos (Epic)**: Servem para agrupar as tarefas subdividindo por ação dentro da história.
- **Cards de Tarefas (Task)**: São os cards nos quais os agentes de execução vão se basear, podendo ser para Features ou Bugs.
- **Subtask**: Unidade atômica de execução técnica dentro de uma tarefa.

## 4. Preenchimento Obrigatório e Manutenção dos Cards (Nunca Deixar Vazio)
- **Proibição de Cards Vazios**: Nenhum card deve ser criado ou mantido com descrição em branco (`description: null` ou apenas o `summary`).
- **Manutenção Contínua**: O orquestrador e subagentes devem manter a descrição do card atualizada e refinada ao longo de todo o ciclo de vida.

## 5. Regras de Criação de Cards de Tarefas (Implementação ou Correção)

> **Atenção:** As regras abaixo aplicam-se **exclusivamente aos cards de tarefas de implementação técnica ou correção de bugs (`Task` / `Subtask`)**. **Não valem para cards de História (`Story`) ou Épicos (`Epic`)**, que possuem papel de agrupamento macro.

Ao criar ou detalhar um card de tarefa de implementação ou correção, deve-se obrigatoriamente preencher a seguinte estrutura com 7 seções:

### 1. 📌 Título da Tarefa (Resumo)
- **O que é:** Uma linha curta e direta no formato `Ação + Componente/Contexto`.
- **Exemplo:** `Implementar endpoint de paginação na API de listagem de produtos`.

### 2. 📖 Contexto e Objetivo (Background)
- **O que é:** Uma breve explicação do motivo pelo qual essa tarefa é necessária e qual valor ela agrega ao sistema.
- **Dica para IA:** Explique a dor atual ou a funcionalidade macro para situar o agente no fluxo do software.

### 3. 🎯 Critérios de Aceitação (User Stories / Requisitos)
- **O que é:** Uma lista em tópicos (bullet points) do comportamento esperado do software após a implementação. É a parte mais importante para a IA.
- **Dica para IA:** Use o formato funcional ou de comportamento (ex: `Dado que... Quando... Então...`).
- **Exemplo:**
  - O endpoint deve aceitar os parâmetros `page` e `limit`.
  - Se `limit` não for informado, o padrão deve ser 20.

### 4. 🛠️ Regras de Negócio e Restrições
- **O que é:** Os limites do que pode e não pode ser feito. Validações de segurança, permissões e regras específicas.
- **Dica para IA:** IAs tendem a "alucinar" se não houver restrições. Diga explicitamente o que **não** fazer.
- **Exemplo:** Usuários sem a role `'admin'` devem receber erro 403. Não deve ser permitido valores negativos no parâmetro `'page'`.

### 5. 💻 Especificações Técnicas (Arquitetura)
- **O que é:** Onde o código deve ser alterado e quais tecnologias/padrões usar.
- **Dica para IA:** Liste arquivos de referência, tabelas do banco de dados envolvidas, novos pacotes que devem ou não ser instalados e padrões de design da sua base de código.
- **Exemplo:** Alterar o controlador `ProductController.ts`. Utilizar o ORM Prisma para a consulta. Seguir o padrão de Repository já existente no projeto.

### 6. 🧪 Cenários de Testes Necessários
- **O que é:** Quais testes automatizados (unitários, de integração ou e2e) o agente deve escrever ou validar.
- **Dica para IA:** Agentes de IA são excelentes escrevendo testes se você disser exatamente quais caminhos testar.
- **Exemplo:**
  - *Caso de Sucesso:* Retornar status 200 com a lista paginada correta.
  - *Caso de Erro:* Retornar 400 se o parâmetro `page` for uma string.

### 7. 📤 Definição de Pronto (Definition of Done - DoD)
- **O que é:** O checklist final para o agente considerar a tarefa concluída com sucesso.
- **Exemplo:**
  - Código documentado seguindo o padrão JSDoc.
  - Cobertura de testes acima de 80% no arquivo modificado.
  - Nenhum aviso (warning) de Linter pendente.

## 6. Resumo para Humanos Leigos ao Finalizar Cards (Obrigatório)
Ao finalizar qualquer card de tarefa (Task de Feature ou Bug) e transicioná-lo para `Concluído`, o agente responsável deve **obrigatoriamente publicar um comentário de encerramento em linguagem clara e acessível para humanos leigos** (seguindo `.agents/templates/layperson-summary-comment.md`), contendo:
- **O que foi feito:** Explicação direta e sem jargões técnicos sobre a funcionalidade ou correção.
- **Benefício Prático:** O que muda na experiência do usuário, na operação ou no negócio.
- **Ações Realizadas (Bastidores):** Resumo amigável das alterações e validações de qualidade executadas.
- **Como Validar:** Roteiro simples de verificação visual ou funcional.

## 7. Regras Adicionadas à Governança

### Critério Inegociável de Conclusão (100% Operacional em Runtime)
Uma tarefa ou bug somente pode ser considerada executada e transicionada para Concluído quando a entrega estiver 100% implementada, integrada e comprovadamente operacional em seu ambiente de execução real (runtime ativa, serviço carregado, integrado e funcionando na prática de ponta a ponta, e não apenas como código estático commitado em repositório ou testes teóricos/mockados). A validação em execução real no sistema alvo é obrigatória antes de encerrar o ciclo.

### Protocolo de Bloqueio e Escalação de Infraestrutura ao Humano
Caso o agente encontre qualquer impossibilidade de implementar, configurar ou disponibilizar a tarefa em estado 100% operacional por ausência de infraestrutura, falta de acessos/credenciais, dependências externas não provisionadas ou restrições de ambiente:
1. **Proibição de Mascarar Entregas:** É terminantemente proibido mascarar a entrega ou avançar o card falsamente como concluído;
2. **Parada Imediata e Registro no Jira:** O agente deve parar a esteira imediatamente, registrar um comentário detalhado no Jira (`addCommentToJiraIssue`) documentando as evidências do bloqueio;
3. **Notificação Formal ao Humano:** Deve notificar formalmente o operador humano no chat, descrevendo com precisão técnica qual infraestrutura, credencial ou estrutura externa precisa ser providenciada para desbloquear a tarefa.



