# Plano de Implementação: [OSK-61] — Priorizar Nome do Arquivo no Título e Corrigir Extração de Texto Corrompido em PDFs

## 1. Metadados e Rastreabilidade
- **Jira Issue:** `OSK-61`
- **OpenSPEC Relacionado:** [`docs/specs/OSK-61-pdf-title-and-text-extraction.md`](../specs/OSK-61-pdf-title-and-text-extraction.md)
- **Autor:** Arquiteto de Software
- **Serviço Alvo:** `services/ingestion-workers` (Python 3.12)

---

## 2. Escopo da Implementação
- **Requisitos Funcionais Cobertos:** RF-001 a RF-007.
- **Arquivos Afetados:**
  - `services/ingestion-workers/pyproject.toml`
  - `services/ingestion-workers/src/config.py`
  - `services/ingestion-workers/src/parsers/pdf.py`
  - `services/ingestion-workers/tests/test_parsers.py`
  - `services/ingestion-workers/Dockerfile` (verificação de build da imagem com wheel `pymupdf`)

---

## 3. Definição de Contratos e Assinaturas Prévias (TDD)

### 3.1 Interfaces e Assinaturas em `src/parsers/pdf.py`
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
    def extract_text(self, raw_bytes: bytes, filename: str) -> str: ...


def sanitize_pdf_text(text: str) -> str: ...
def assess_text_quality(raw_text: str) -> TextQualityReport: ...
def extract_text_with_pymupdf(raw_bytes: bytes) -> str: ...
def parse_pdf(
    raw_bytes: bytes,
    filename: str,
    *,
    ocr_provider: PdfOcrProvider | None = None,
) -> list[ExtractedDocument]: ...
```

### 3.2 Configuração em `src/config.py`
- Campo opcional `pdf_ocr_enabled: bool = False` na dataclass `Settings` (carregada por `load_settings` em `services/ingestion-workers/src/config.py:11,65`), populado via variável `PDF_OCR_ENABLED` (`"true"`/`"1"`).
- **Nota operacional:** PDFs puramente escaneados ou sem `ToUnicode` CMap/AGL onde nem `pypdf` nem `pymupdf` extraem texto legível serão rejeitados com `PermanentParseError` e mensagem diagnóstica clara em português até que um provedor OCR concreto seja conectado ao hook `PdfOcrProvider`.

---

## 4. Estratégia de Testes (TDD & Pirâmide de Testes)

### 4.1 Testes Unitários (`services/ingestion-workers/tests/test_parsers.py`)
- [ ] `test_parse_pdf_prioritizes_filename_stem_over_metadata_title`: PDF com `/Title (Metadata Interno)` e `filename="Contrato_Final.pdf"` → `title == "Contrato_Final"`.
- [ ] `test_parse_pdf_falls_back_to_metadata_when_filename_stem_empty`: `filename=".pdf"` com `/Title (Titulo Metadado)` → `title == "Titulo Metadado"`; sem metadado → `"Documento PDF"`.
- [ ] `test_sanitize_pdf_text_removes_control_chars_and_normalizes_nfc`: valida remoção de `\x00`–`\x1f` não-whitespace e `\x7f`, preservação de `\n` e `\t`, e normalização NFD → NFC.
- [ ] `test_assess_text_quality_detects_corrupted_cmap_output`: valida detecção de alta taxa de controle (`>10%`), alta taxa de `\ufffd`/PUA (`>15%`), texto com baixa legibilidade (`<55%`), texto com shift +1 ASCII / ausência anômala de espaços (`>= 60` chars com proporção de espaços `< 0.03` ou alta proporção de pontuação/símbolos colados a letras) e aprovação de texto português acentuado normal.
- [ ] `test_parse_pdf_falls_back_to_pymupdf_when_pypdf_returns_garbled_text`: monkeypatch no extrator `pypdf` retornando mojibake + `pymupdf` retornando texto válido → documento gerado com texto do fallback.
- [ ] `test_parse_pdf_raises_diagnostic_error_when_all_extractors_fail`: `pypdf` e `pymupdf` retornando texto corrompido/vazio sem OCR → `PermanentParseError` com mensagem diagnóstica clara.
- [ ] `test_parse_pdf_uses_ocr_provider_when_supplied`: `pypdf` e `pymupdf` vazios + `ocr_provider` fake → documento gerado com texto do OCR.
- [ ] Regressão dos testes existentes: PDF válido simples, PDF criptografado, PDF estruturalmente corrompido.

### 4.2 Validação em Runtime / Container
- [ ] Build da imagem Docker `ingestion-workers` (`docker compose build ingestion-workers`) verificando instalação limpa de `pymupdf`.
- [ ] Teste de fumaça no container importando `fitz` e executando `parse_pdf` em PDF de teste.

---

## 5. Passos de Implementação (Step-by-Step TDD)

| Passo | Tipo | Arquivo Alvo | Descrição da Ação |
| :--- | :--- | :--- | :--- |
| **Passo 1** | Dependência | `services/ingestion-workers/pyproject.toml` | Adicionar `pymupdf>=1.25.0,<2.0.0` e override de `mypy` para `fitz.*` se necessário; atualizar ambiente virtual de desenvolvimento. |
| **Passo 2** | Teste (RED) | `services/ingestion-workers/tests/test_parsers.py` | Escrever os 7 novos casos de teste unitário cobrindo prioridade de título, sanitização NFC, `assess_text_quality`, fallback `pymupdf`, OCR plugável e erro diagnóstico. |
| **Passo 3** | Validação RED | Terminal | Executar `pytest tests/test_parsers.py` e confirmar falha determinística. |
| **Passo 4** | Código (GREEN) | `services/ingestion-workers/src/parsers/pdf.py` e `src/config.py` | Implementar `sanitize_pdf_text`, `assess_text_quality`, `extract_text_with_pymupdf`, `PdfOcrProvider`, inversão da prioridade de título e cascata de extração. |
| **Passo 5** | Qualidade Estática | Terminal | Executar `pytest`, `ruff check src tests` e `mypy src tests`. |
| **Passo 6** | Build & Runtime | `docker-compose.yml` | Rebuild e subida do container `ingestion-workers`, verificando `/health` e extração real de PDF. |

---

## 6. Estratégia de Rollback e Migração
- **Migração:** Nenhuma alteração de schema PostgreSQL. Variável opcional `PDF_OCR_ENABLED` assume `false` por padrão.
- **Rollback:** Reverter commit em `services/ingestion-workers` e reconstruir a imagem do serviço.

---

## 7. Critérios de Validação (Quality Gate)
- [ ] 100% dos testes unitários de `services/ingestion-workers` passando (`pytest`).
- [ ] Zero erros de `ruff check` e `mypy --strict`.
- [ ] Imagem Docker `ingestion-workers` construída e saudável em runtime.
