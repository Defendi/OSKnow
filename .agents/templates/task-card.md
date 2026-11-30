# Template de Card de Tarefa (Implementação ou Correção)

> **Escopo:** Este template destina-se **exclusivamente a cards de tarefas técnicas (`Task` / `Subtask`) de implementação de features ou correção de bugs**. **Não deve ser utilizado para cards de História (`Story`) ou Épicos (`Epic`)**.

---

## 1. 📌 Título da Tarefa (Resumo)

* **O que é:** Uma linha curta e direta no formato `Ação + Componente/Contexto`.
* **Exemplo:** `Implementar endpoint de paginação na API de listagem de produtos`
* **Título do Card:** `[Ação + Componente/Contexto]`

---

## 2. 📖 Contexto e Objetivo (Background)

* **O que é:** Uma breve explicação do motivo pelo qual essa tarefa é necessária e qual valor ela agrega ao sistema.
* **Dica para IA:** Explique a dor atual ou a funcionalidade macro para situar o agente no fluxo do software.
* **Descrição:**
  > [Descreva o contexto do sistema, a dor ou bug identificado e o valor gerado pela entrega.]

---

## 3. 🎯 Critérios de Aceitação (User Stories / Requisitos)

* **O que é:** Uma lista em tópicos (bullet points) do comportamento esperado do software após a implementação. É a parte mais importante para a IA.
* **Dica para IA:** Use o formato funcional ou de comportamento (ex: `Dado que... Quando... Então...`).
* **Critérios:**
  - [ ] **Dado que** [cenário inicial], **quando** [ação executada], **então** [resultado esperado].
  - [ ] O endpoint/módulo deve aceitar os parâmetros `...`.
  - [ ] Se [parâmetro opcional] não for informado, o comportamento padrão deve ser `...`.

---

## 4. 🛠️ Regras de Negócio e Restrições

* **O que é:** Os limites do que pode e não pode ser feito. Validações de segurança, permissões e regras específicas.
* **Dica para IA:** IAs tendem a "alucinar" se não houver restrições. Diga explicitamente o que **não** fazer.
* **Restrições e Regras:**
  - [ ] Validação de permissões: Usuários sem role/permissão `[role]` devem receber erro `403 Forbidden`.
  - [ ] Validação de entrada: Não permitir valores inválidos/negativos no parâmetro `[param]`.
  - [ ] O que **NÃO** fazer: [Explicitar dependências proibidas, acessos diretos não autorizados ou regras de contorno].

---

## 5. 💻 Especificações Técnicas (Arquitetura)

* **O que é:** Onde o código deve ser alterado e quais tecnologias/padrões usar.
* **Dica para IA:** Liste arquivos de referência, tabelas do banco de dados envolvidas, novos pacotes que devem ou não ser instalados e padrões de design da sua base de código.
* **Diretrizes Técnicas:**
  - **Arquivos a alterar/criar:**
    - `src/...`
    - `tests/...`
  - **Tabelas / Modelos de Dados:** `[Tabela/Entidade envolvida]`
  - **Tecnologias / ORM / Bibliotecas:** `[Tecnologia/ORM a utilizar]`
  - **Padrões de Design:** Seguir o padrão de Repository/Service já existente no projeto.
  - **Novos pacotes:** Proibido instalar pacotes adicionais sem aprovação prévia.

---

## 6. 🧪 Cenários de Testes Necessários

* **O que é:** Quais testes automatizados (unitários, de integração ou e2e) o agente deve escrever ou validar.
* **Dica para IA:** Agentes de IA são excelentes escrevendo testes se você disser exatamente quais caminhos testar.
* **Cenários de Teste:**
  - [ ] **Caso de Sucesso:** [Ex.: Retornar status 200 com a lista paginada correta.]
  - [ ] **Caso de Erro / Validação:** [Ex.: Retornar 400 se o parâmetro page for uma string ou negativo.]
  - [ ] **Caso de Permissão / Segurança:** [Ex.: Retornar 403 se o usuário não possuir autorização.]

---

## 7. 📤 Definição de Pronto (Definition of Done - DoD)

* **O que é:** O checklist final para o agente considerar a tarefa concluída com sucesso.
* **Checklist:**
  - [ ] Código implementado e documentado seguindo os padrões do projeto (ex.: JSDoc, Docstrings).
  - [ ] Cobertura de testes unitários/integrados acima de 80% nos arquivos modificados/criados.
  - [ ] 100% dos testes da suíte passando localmente.
  - [ ] Nenhum erro ou warning de linter/tipagem pendente.
  - [ ] Comentário de encerramento para humanos leigos publicado ao transicionar para `Concluído`.
