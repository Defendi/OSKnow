# Plano de Implementação: [PROJ-XXX] — [Título da Demanda]

## 1. Metadados e Rastreabilidade
- **Jira Issue:** [PROJ-XXX](https://seu-dominio.atlassian.net/browse/PROJ-XXX)
- **OpenSPEC Relacionado:** `docs/specs/PROJ-XXX.md`
- **Arquitetura / ADRs:** `docs/architecture/PROJ-XXX.md` / `docs/decisions/`
- **Autor / Planner:** Planner Agent
- **Implementador Designado:** Developer Agent

---

## 2. Escopo da Implementação
- **Requisitos Funcionais Cobertos:** RF-001, RF-002, etc. (derivados do OpenSPEC)
- **Arquivos e Módulos Afetados:**
  - `src/domain/entities/...`
  - `src/services/...`
  - `tests/unit/...`
  - `tests/integration/...`

---

## 3. Definição de Contratos e Assinaturas Prévias (Obrigatório para TDD)
> **Regra Mandatória:** O agente desenvolvedor não deve inventar ou inferir contratos em tempo de codificação. Todas as interfaces, classes públicas, métodos, tipos de argumentos e schemas de retorno devem estar explicitados abaixo antes do início da implementação.

### 3.1 Interfaces e Assinaturas de Métodos
```python
# Exemplo de contrato de interface / classe de serviço:
class ExemploService:
    def processar_item(self, item_id: str, payload: ItemPayloadDTO) -> ProcessResultDTO:
        """Processa um item validado.
        
        Raises:
            ItemNotFoundError: se o item_id não existir.
            ValidationError: se o payload for inválido.
        """
        ...
```

### 3.2 DTOs / Schemas de Entrada e Saída
```python
# Schemas estritos para parâmetros e retornos
class ItemPayloadDTO(BaseModel):
    nome: str
    quantidade: int

class ProcessResultDTO(BaseModel):
    sucesso: bool
    transacao_id: str
```

---

## 4. Estratégia de Testes (TDD & Pirâmide de Testes)

### 4.1 Testes Unitários (Ciclo TDD Mandatório do Desenvolvedor)
- **Escopo:** Lógica de negócio pura, validações de entrada, formatações e tratamento de erros.
- **Isolamento:** Uso obrigatório de mocks/fakes para dependências externas (Zero I/O real).
- **Cenários a Cobrir:**
  - [ ] Cenário Feliz: `test_processar_item_com_sucesso`
  - [ ] Erro de Validação: `test_processar_item_payload_invalido_gera_erro`
  - [ ] Caso de Borda: `test_processar_item_limite_maximo`

### 4.2 Testes de Integração (Adaptadores e Infraestrutura)
- **Escopo:** Comunicação de adaptadores com interfaces reais de teste (banco em memória, filesystem temporário, wiremock).
- **Cenários a Cobrir:**
  - [ ] Persistência e recuperação de estado.
  - [ ] Comportamento do adaptador sob timeout ou falha de conexão simulada.

---

## 5. Passos de Implementação (Step-by-Step TDD)

| Passo | Tipo | Arquivo Alvo | Descrição da Ação |
| :--- | :--- | :--- | :--- |
| **Passo 1** | Teste (RED) | `tests/unit/test_exemplo_service.py` | Escrever testes unitários cobrindo o contrato 3.1 e cenários 4.1. |
| **Passo 2** | Validação RED | Terminal | Executar testes e confirmar falha determinística por ausência de implementação. |
| **Passo 3** | Código (GREEN) | `src/services/exemplo_service.py` | Implementar o código mínimo para fazer todos os testes unitários passarem. |
| **Passo 4** | Refatoração | `src/` | Aplicar tipagem estrita, linting e formatação sem quebrar os testes. |
| **Passo 5** | Integração | `tests/integration/` | Implementar testes de integração dos adaptadores conforme seção 4.2. |

---

## 6. Estratégia de Rollback e Migração
- **Migração:** Descrição de migrações de banco ou variáveis de ambiente necessárias.
- **Rollback:** Procedimento para reverter alterações caso o pipeline ou release falhem.

---

## 7. Critérios de Validação (Quality Gate)
- [ ] 100% dos testes unitários executados via ciclo TDD passando localmente.
- [ ] Zero violações de linter (`ruff check`) e tipagem estática (`mypy`).
- [ ] Handoff pronto para o Agente Reviewer e posterior validação independente pelo Agente Tester.
