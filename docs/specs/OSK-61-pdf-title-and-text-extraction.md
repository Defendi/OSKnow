---
type: openspec
version: 1.0.0
id: SPEC-OSK-61-001
jira: "OSK-61"
prd_ref: "docs/prd.md"
trd_ref: "docs/trd.md"
status: approved
author: "Arquiteto de Software"
created: 2026-12-24
updated: 2026-12-24
tags:
  - ingestion-workers
  - pdf
  - parser
  - bugfix
  - python
---

# OpenSPEC: [OSK-61] — Priorizar Nome do Arquivo no Título e Corrigir Extração de Texto Corrompido em PDFs

> **Metodologia OpenSPEC**: Especificação técnica executável e hermética.  
> **Fontes de Verdade:** `docs/prd.md`, `docs/trd.md` e `services/ingestion-workers/src/parsers/office.py` (convenção de título).

---

## 1. Rastreabilidade & Fontes de Verdade

- **Issue do Jira:** `OSK-61`
- **PRD Global:** [`docs/prd.md`](../prd.md)
- **TRD Global:** [`docs/trd.md`](../trd.md)
- **Referência de Alinhamento:** [`services/ingestion-workers/src/parsers/office.py`](../../services/ingestion-workers/src/parsers/office.py)
- **Plano de Execução:** [`docs/execution/OSK-61-plan.md`](../execution/OSK-61-plan.md)

---

## 2. Visão Geral & Escopo

- **Problema de Negócio:**
  1. Ao importar arquivos `.pdf`, `parse_pdf` prioriza `reader.metadata.title` sobre o nome do arquivo (`Path(filename).stem`). Diversos PDFs comerciais ou exportados por ferramentas de design carregam metadados internos genéricos ou desatualizados (ex.: `"Microsoft Word - rascunho_v1"`, `"Untitled"`, `"Slide 1"`), fazendo com que o documento seja salvo na biblioteca com título divergente do arquivo enviado pelo usuário e em desacordo com o comportamento adotado em `office.py`.
  2. PDFs gerados com fontes customizadas sem tabela `ToUnicode CMap` (como arquivos exportados pelo Adobe Illustrator ou CorelDRAW) ou com streams mal codificados produzem texto repleto de caracteres de controle (`\x00`–`\x1f`, `\x7f`), caracteres de substituição (`\ufffd`) ou símbolos da Private Use Area (`\ue000`–`\uf8ff`) quando extraídos apenas com `pypdf`. Hoje esse lixo textual é persistido silenciosamente no PostgreSQL e indexado na busca.
- **Solução Técnica:**
  1. Inverter a precedência do título em `parse_pdf`: utilizar `Path(filename).stem` (sanitizado e normalizado em NFC) como fonte primária; recorrer a `reader.metadata.title` (sanitizado) apenas se o stem do arquivo for vazio; usar `"Documento PDF"` como último fallback.
  2. Introduzir sanitização textual determinística (`sanitize_pdf_text`) com normalização Unicode NFC, normalização de quebras de linha (`\r\n`/`\r` → `\n`) e remoção de caracteres de controle não-whitespace (`\x00`–`\x08`, `\x0b`, `\x0c`, `\x0e`–`\x1f`, `\x7f`).
  3. Introduzir avaliação de qualidade do texto extraído (`assess_text_quality`) para detectar saída corrompida/mojibake (alta taxa de caracteres de controle, caracteres de substituição/PUA, baixa taxa de caracteres legíveis, além de checagem para shift ASCII / ausência anômala de espaços característica de fontes sem tabela `ToUnicode` CMap).
  4. Implementar extração em cascata com fallback:
     - **Camada 1 (Primária):** `pypdf`.
     - **Camada 2 (Fallback Estrutural):** `pymupdf` (`fitz`), acionado automaticamente quando `pypdf` retornar texto vazio ou reprovado por `assess_text_quality`.
     - **Camada 3 (OCR Plugável Opcional / Diagnóstico Claro):** se `pymupdf` também produzir texto vazio ou corrompido, aciona um `PdfOcrProvider` configurável (quando `PDF_OCR_ENABLED=true` e provedor injetado); caso contrário, lança `PermanentParseError` com mensagem diagnóstica clara em português, impedindo a persistência de conteúdo corrompido. **Nota de limite operacional:** PDFs puramente escaneados (somente imagem) ou sem `ToUnicode` CMap/AGL onde nem `pypdf` nem `pymupdf` conseguem extrair texto legível serão rejeitados com `PermanentParseError` e mensagem clara em português até que um provedor OCR concreto seja conectado ao hook `PdfOcrProvider`.
- **Limites de Escopo:**
  - **Dentro:** `services/ingestion-workers/src/parsers/pdf.py`, `services/ingestion-workers/pyproject.toml`, `services/ingestion-workers/Dockerfile` (verificação de compatibilidade com wheel `pymupdf` sem compilação nativa pesada), `services/ingestion-workers/src/config.py` (flag `PDF_OCR_ENABLED` opcional) e testes unitários em `services/ingestion-workers/tests/`.
  - **Fora:** Instalação obrigatória de binários pesados de OCR (`tesseract-ocr`) na imagem padrão de produção; reprocessamento automático retroativo de documentos já persistidos no banco.

---

## 3. Requisitos Funcionais (RF)

- **RF-001:** Ao processar um PDF válido cujo `filename` possua stem não vazio (ex.: `"Relatorio_Anual_2026.pdf"`), o título do `ExtractedDocument` deve ser o stem sanitizado (`"Relatorio_Anual_2026"`), mesmo quando `reader.metadata.title` estiver preenchido com outro valor.
- **RF-002:** Quando `Path(filename).stem` for vazio ou composto apenas por caracteres de controle/espaços (ex.: `".pdf"` ou `"   .pdf"`), o parser deve utilizar `reader.metadata.title` sanitizado; se este também for vazio ou corrompido, deve usar `"Documento PDF"`.
- **RF-003:** Todo texto extraído (título e conteúdo) deve ser normalizado em Unicode `NFC`, ter quebras de linha normalizadas para `\n` e ter removidos caracteres de controle não-whitespace (`\x00`–`\x08`, `\x0b`, `\x0c`, `\x0e`–`\x1f`, `\x7f`), preservando `\n` e `\t`.
- **RF-004:** O parser deve avaliar a qualidade do texto bruto extraído antes da sanitização destrutiva, identificando texto corrompido/mojibake quando:
  - A proporção de caracteres de controle não-whitespace no texto bruto exceder `0.10` (10%); **ou**
  - A proporção de caracteres corrompidos (`\ufffd` ou Private Use Area `\ue000`–`\uf8ff`) exceder `0.15` (15%); **ou**
  - Para textos brutos com `>= 40` caracteres não-espaço, a proporção de caracteres legíveis (letras Unicode, dígitos e pontuação comum) após limpeza for inferior a `0.55`; **ou**
  - Para textos com `>= 60` caracteres (detecção de shift ASCII / ausência anômala de espaços típica de fontes sem `ToUnicode` CMap, como shift +1 ASCII onde espaço `0x20` vira `!` `0x21`), a proporção de espaços (`' '`) for inferior a `0.03` **ou** houver proporção anômala de pontuação/símbolos colados diretamente a letras (ex.: `!`, `#`, `$`, `%`, `^`, `&`, `*`, `~`, `` ` ``, `|`, `\`, `<`, `>`, `{`, `}` adjacentes a letras excedendo `0.08` dos caracteres); **ou**
  - O texto bruto tiver `>= 50` caracteres, mas após sanitização restarem `< 15` caracteres úteis.
- **RF-005:** Sempre que a extração primária (`pypdf`) retornar texto vazio ou classificado como corrompido pelo RF-004, o parser deve tentar automaticamente a extração de fallback via `pymupdf` (`fitz`) e reavaliar a qualidade do resultado.
- **RF-006:** Caso o fallback `pymupdf` também retorne texto vazio ou classificado como corrompido:
  - Se um `PdfOcrProvider` estiver configurado e habilitado (`PDF_OCR_ENABLED=true`), o parser deve invocá-lo e validar a qualidade do texto retornado;
  - Caso contrário (comportamento padrão), o parser deve lançar `PermanentParseError` com diagnóstico claro em português indicando impossibilidade de extrair texto legível (possível PDF escaneado ou sem mapeamento Unicode/CMap de fontes). PDFs puramente escaneados ou sem `ToUnicode` CMap/AGL (onde nem `pypdf` nem `pymupdf` extraem texto legível) permanecerão sendo rejeitados com `PermanentParseError` até que um provedor OCR concreto seja conectado ao hook `PdfOcrProvider`.
- **RF-007:** PDFs vazios, criptografados/protegidos por senha ou estruturalmente corrompidos devem continuar lançando `PermanentParseError` com mensagens explícitas e sem tentativa de retry infinito.

---

## 4. Arquivos a Criar e Editar

### Editar
- `services/ingestion-workers/pyproject.toml` — adicionar dependência `"pymupdf>=1.25.0,<2.0.0"` e adicionar `"fitz.*"` em `[tool.mypy.overrides]` (caso stubs parciais exijam).
- `services/ingestion-workers/src/config.py` — adicionar configuração opcional `pdf_ocr_enabled: bool = False` na dataclass `Settings` (carregada por `load_settings` em `src/config.py:11,65`), lida da variável `PDF_OCR_ENABLED` (default `false`).
- `services/ingestion-workers/src/parsers/pdf.py` — refatorar `parse_pdf` implementando prioridade de título por `filename`, sanitização NFC + remoção de caracteres de controle, heurística `assess_text_quality`, fallback via `pymupdf` e hook opcional `PdfOcrProvider`.
- `services/ingestion-workers/tests/test_parsers.py` — expandir testes cobrindo prioridade de título com metadata preenchido, fallback de título quando stem é vazio, sanitização NFC/controle, detecção de texto corrompido (Illustrator sem CMap), fallback bem-sucedido via `pymupdf` e erro `PermanentParseError` com diagnóstico claro quando todas as camadas falham.

### Verificar (sem alteração obrigatória, salvo ajuste de biblioteca de sistema)
- `services/ingestion-workers/Dockerfile` — confirmar que `pip install --no-cache-dir .` instala o wheel `pymupdf` em `python:3.12-slim` sem exigir toolchain C.

---

## 5. Contratos Técnicos & Schemas

### 5.1 Contratos de Funções e Tipos em `services/ingestion-workers/src/parsers/pdf.py`

```python
@dataclass(frozen=True)
class TextQualityReport:
    is_corrupted: bool
    reason: str
    total_chars: int
    control_ratio: float
    garbled_ratio: float
    readable_ratio: float


class PdfOcrProvider(Protocol):
    """Interface plugável para extração via OCR em PDFs vetorizados/escaneados."""

    def extract_text(self, raw_bytes: bytes, filename: str) -> str:
        ...


def sanitize_pdf_text(text: str) -> str:
    """Normaliza para Unicode NFC, padroniza quebras de linha e remove chars de controle."""
    ...


def assess_text_quality(raw_text: str) -> TextQualityReport:
    """Avalia se o texto bruto extraído apresenta sinais de corrupção/mojibake."""
    ...


def extract_text_with_pymupdf(raw_bytes: bytes) -> str:
    """Extrator de fallback estrutural baseado em PyMuPDF (fitz)."""
    ...


def parse_pdf(
    raw_bytes: bytes,
    filename: str,
    *,
    ocr_provider: PdfOcrProvider | None = None,
) -> list[ExtractedDocument]:
    """Extrai texto de PDF com prioridade de título por arquivo, sanitização e fallback."""
    ...
```

### 5.2 Regra de Resolução de Título

1. `file_stem = sanitize_pdf_text(Path(filename).stem).strip()`
2. Se `file_stem` não for vazio e não contiver apenas caracteres de pontuação isolada (`"."`, `".."`), `title = file_stem`.
3. Caso contrário, tenta `meta_title = sanitize_pdf_text(str(reader.metadata.title)).strip()` (somente se `not assess_text_quality(raw_meta_title).is_corrupted`).
4. Fallback final: `"Documento PDF"`.

### 5.3 Fluxo de Extração em Cascata

```mermaid
flowchart TD
    A["raw_bytes + filename"] --> B{"Vazio ou inválido?"}
    B -- Sim --> ERR1["PermanentParseError"]
    B -- Não --> C{"Criptografado?"}
    C -- Sim --> ERR2["PermanentParseError (criptografado)"]
    C -- Não --> D["Camada 1: pypdf.extract_text()"]
    D --> E{"Texto não vazio e qualidade OK?"}
    E -- Sim --> OK["sanitize_pdf_text + ExtractedDocument"]
    E -- Não --> F["Camada 2: extract_text_with_pymupdf()"]
    F --> G{"Texto não vazio e qualidade OK?"}
    G -- Sim --> OK
    G -- Não --> H{"ocr_provider configurado?"}
    H -- Sim --> I["Camada 3: ocr_provider.extract_text()"]
    I --> J{"Texto não vazio e qualidade OK?"}
    J -- Sim --> OK
    J -- Não --> ERR3["PermanentParseError (diagnóstico CMap/OCR)"]
    H -- Não --> ERR3
```

---

## 6. Casos de Borda e Tratamento de Exceções

| Cenário de Exceção | Comportamento Esperado |
|:---|:---|
| PDF com `metadata.title = "Microsoft Word - Doc1"` e `filename = "Manual_Operacao.pdf"` | `title` resultante é `"Manual_Operacao"`. |
| PDF com `filename = ".pdf"` e `metadata.title = "Guia Técnico"` | `title` resultante é `"Guia Técnico"`. |
| PDF com `filename` contendo acentos em NFD (`"Relato\u0301rio.pdf"`) | `title` normalizado para NFC (`"Relatório"`). |
| PDF com texto contendo `\x00`, `\x07`, `\x1b` esparsos (`<= 10%`) | Caracteres de controle removidos; `\n` e `\t` preservados; documento extraído normalmente. |
| PDF do Adobe Illustrator sem ToUnicode CMap (alta taxa de `\x01`–`\x1f`, `\ufffd`/PUA ou texto com shift +1 ASCII e ausência anômala de espaços) | `pypdf` reprovado por `assess_text_quality`; fallback `pymupdf` acionado automaticamente. |
| PDF puramente escaneado (somente imagem) ou sem `ToUnicode` CMap/AGL onde nem `pypdf` nem `pymupdf` extraem texto legível e nenhum provedor OCR concreto está conectado ao hook `PdfOcrProvider` | Lança `PermanentParseError("Não foi possível extrair texto legível do PDF (possível arquivo escaneado ou gerado sem mapeamento Unicode/CMap de fontes).")`, impedindo persistência de texto corrompido até que um provedor OCR concreto seja acoplado. |
| PDF protegido por senha | Lança `PermanentParseError("PDF protegido por senha/criptografado não pode ser processado")`. |
| PDF truncado/inválido | Lança `PermanentParseError("Arquivo PDF corrompido ou inválido")`. |
| Exceção interna no `pymupdf` durante fallback | Capturada e tratada como falha do fallback, seguindo para Camada 3 ou `PermanentParseError` sem vazar stacktrace cru no `error_message`. |

---

## 7. Critérios de Aceitação & Cenários de Teste (Given-When-Then)

### Cenário 1: Nome do arquivo prevalece sobre metadado interno
- **Dado que** um PDF válido possui `reader.metadata.title = "Apresentacao_Sem_Titulo"` e `filename = "Politica_Seguranca_2026.pdf"`
- **Quando** `parse_pdf` processar o arquivo
- **Então** `docs[0].title` deve ser `"Politica_Seguranca_2026"` e `docs[0].origin` deve ser `"import:pdf"`.

### Cenário 2: Sanitização de caracteres de controle e normalização NFC
- **Dado que** um PDF contém caracteres de controle esparsos (`\x00`, `\x0b`, `\x1f`) e acentuação decomposta NFD (`"Aten\u00e7a\u0303o"`)
- **Quando** `parse_pdf` processar o arquivo
- **Então** o conteúdo retornado não deve conter nenhum caractere em `[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]`, deve preservar `\n` e `\t`, e deve estar em forma Unicode `NFC`.

### Cenário 3: Fallback automático para PyMuPDF quando `pypdf` retorna texto corrompido
- **Dado que** a extração via `pypdf` retorna texto com > 15% de caracteres `\ufffd`/controle (simulando PDF sem ToUnicode CMap) e o extrator `pymupdf` retorna texto legível
- **Quando** `parse_pdf` processar o arquivo
- **Então** o fallback `pymupdf` deve ser acionado e o documento retornado deve conter o texto legível sanitizado.

### Cenário 4: Rejeição limpa com diagnóstico quando nenhuma camada extrai texto legível
- **Dado que** tanto `pypdf` quanto `pymupdf` retornam texto vazio ou corrompido e nenhum `ocr_provider` está habilitado
- **Quando** `parse_pdf` processar o arquivo
- **Então** `PermanentParseError` deve ser lançada contendo diagnóstico claro sobre arquivo escaneado ou ausência de mapeamento Unicode/CMap.

### Cenário 5: Compatibilidade com OCR plugável
- **Dado que** `pypdf` e `pymupdf` retornam texto vazio e um `ocr_provider` fake retorna texto válido
- **Quando** `parse_pdf(raw_bytes, "scan.pdf", ocr_provider=fake_ocr)` for chamado
- **Então** o documento retornado deve conter o texto sanitizado obtido do `ocr_provider`.

---

## 8. Matriz de Verificação (Quality Gate OpenSPEC)

- [x] **Rastreabilidade:** 100% dos RFs vinculados ao card `OSK-61` e alinhados a `office.py`.
- [x] **Conformidade Técnica:** Sem quebra de contrato de `parse_document(raw_bytes, filename, extension)` em `src/parsers/__init__.py`.
- [x] **Segurança & Secrets:** Nenhum dado sensível ou stacktrace bruto exposto em mensagens de erro.
- [x] **Hermetismo:** Todos os cenários testáveis via `pytest` sem I/O externo, além de validação de build Docker com `pymupdf`.
