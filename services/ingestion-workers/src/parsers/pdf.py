"""Parser seguro para arquivos PDF com sanitização, avaliação de qualidade e fallback."""

from __future__ import annotations

import io
import re
import unicodedata
from dataclasses import dataclass
from pathlib import Path
from typing import Protocol

from pypdf import PdfReader
from pypdf.errors import PdfReadError

from src.models import ExtractedDocument, PermanentParseError

_CONTROL_CHAR_RE = re.compile(r"[\x00-\x08\x0b\x0c\x0e-\x1f\x7f]")
_ONLY_PUNCT_RE = re.compile(r"^[.\s\-_]+$")
_COMMON_PUNCTUATION = frozenset(".,;:!?()[]\"'-–—/ºª°\u2018\u2019\u201c\u201d\u2026«»")
_SHIFT_SYMBOLS = frozenset("!#$%^&*~`|\\<>{}")

_MAX_CONTROL_RATIO = 0.10
_MAX_GARBLED_RATIO = 0.15
_MIN_READABLE_RATIO = 0.55
_MIN_NON_SPACE_FOR_READABLE_CHECK = 40
_MIN_CHARS_FOR_SHIFT_CHECK = 60
_MIN_SPACE_RATIO = 0.03
_MAX_ADJACENT_SYMBOL_RATIO = 0.08
_MIN_RAW_FOR_SPARSE_CHECK = 50
_MIN_USEFUL_AFTER_SANITIZE = 15

_UNREADABLE_PDF_MESSAGE = (
    "Não foi possível extrair texto legível do PDF "
    "(possível arquivo escaneado ou gerado sem mapeamento Unicode/CMap de fontes)."
)


@dataclass(frozen=True)
class TextQualityReport:
    """Relatório estruturado da qualidade textual extraída de um PDF."""

    is_corrupted: bool
    reason: str
    total_chars: int
    control_ratio: float
    garbled_ratio: float
    readable_ratio: float


class PdfOcrProvider(Protocol):
    """Interface plugável para extração via OCR em PDFs vetorizados/escaneados."""

    def extract_text(self, raw_bytes: bytes, filename: str) -> str:
        """Extrai texto de um PDF a partir dos bytes brutos via OCR."""
        ...


def sanitize_pdf_text(text: str) -> str:
    """Normaliza para Unicode NFC, padroniza quebras de linha e remove chars de controle."""
    normalized_newlines = text.replace("\r\n", "\n").replace("\r", "\n")
    without_control = _CONTROL_CHAR_RE.sub("", normalized_newlines)
    return unicodedata.normalize("NFC", without_control)


def _is_control_char(ch: str) -> bool:
    code = ord(ch)
    return (0x00 <= code <= 0x08) or code in (0x0B, 0x0C) or (0x0E <= code <= 0x1F) or code == 0x7F


def _is_garbled_char(ch: str) -> bool:
    code = ord(ch)
    return ch == "\ufffd" or (0xE000 <= code <= 0xF8FF)


def _is_readable_char(ch: str) -> bool:
    category = unicodedata.category(ch)
    return category.startswith(("L", "N", "M")) or ch in _COMMON_PUNCTUATION


def _count_adjacent_shift_symbols(text: str) -> int:
    length = len(text)
    count = 0
    for idx, ch in enumerate(text):
        if ch not in _SHIFT_SYMBOLS:
            continue
        prev_is_alpha = idx > 0 and text[idx - 1].isalpha()
        next_is_alpha = idx + 1 < length and text[idx + 1].isalpha()
        if prev_is_alpha or next_is_alpha:
            count += 1
    return count


def assess_text_quality(raw_text: str) -> TextQualityReport:
    """Avalia se o texto bruto extraído apresenta sinais de corrupção/mojibake."""
    total_chars = len(raw_text)
    if total_chars == 0 or not raw_text.strip():
        control_count = sum(1 for ch in raw_text if _is_control_char(ch))
        return TextQualityReport(
            is_corrupted=True,
            reason="texto vazio",
            total_chars=total_chars,
            control_ratio=(control_count / total_chars) if total_chars else 0.0,
            garbled_ratio=0.0,
            readable_ratio=0.0,
        )

    control_count = sum(1 for ch in raw_text if _is_control_char(ch))
    garbled_count = sum(1 for ch in raw_text if _is_garbled_char(ch))
    control_ratio = control_count / total_chars
    garbled_ratio = garbled_count / total_chars

    sanitized = sanitize_pdf_text(raw_text)
    non_space_raw = sum(1 for ch in raw_text if not ch.isspace())
    sanitized_non_space = [ch for ch in sanitized if not ch.isspace()]
    if sanitized_non_space:
        readable_count = sum(1 for ch in sanitized_non_space if _is_readable_char(ch))
        readable_ratio = readable_count / len(sanitized_non_space)
    else:
        readable_ratio = 0.0

    if control_ratio > _MAX_CONTROL_RATIO:
        return TextQualityReport(
            is_corrupted=True,
            reason="alta proporção de caracteres de controle",
            total_chars=total_chars,
            control_ratio=control_ratio,
            garbled_ratio=garbled_ratio,
            readable_ratio=readable_ratio,
        )

    if garbled_ratio > _MAX_GARBLED_RATIO:
        return TextQualityReport(
            is_corrupted=True,
            reason="alta proporção de caracteres corrompidos ou PUA",
            total_chars=total_chars,
            control_ratio=control_ratio,
            garbled_ratio=garbled_ratio,
            readable_ratio=readable_ratio,
        )

    if total_chars >= _MIN_RAW_FOR_SPARSE_CHECK and (
        len(sanitized_non_space) < _MIN_USEFUL_AFTER_SANITIZE
    ):
        return TextQualityReport(
            is_corrupted=True,
            reason="poucos caracteres úteis após sanitização",
            total_chars=total_chars,
            control_ratio=control_ratio,
            garbled_ratio=garbled_ratio,
            readable_ratio=readable_ratio,
        )

    if non_space_raw >= _MIN_NON_SPACE_FOR_READABLE_CHECK and readable_ratio < _MIN_READABLE_RATIO:
        return TextQualityReport(
            is_corrupted=True,
            reason="baixa proporção de caracteres legíveis",
            total_chars=total_chars,
            control_ratio=control_ratio,
            garbled_ratio=garbled_ratio,
            readable_ratio=readable_ratio,
        )

    if len(sanitized) >= _MIN_CHARS_FOR_SHIFT_CHECK:
        space_ratio = sanitized.count(" ") / len(sanitized)
        adjacent_symbol_ratio = _count_adjacent_shift_symbols(sanitized) / len(sanitized)
        if space_ratio < _MIN_SPACE_RATIO or adjacent_symbol_ratio > _MAX_ADJACENT_SYMBOL_RATIO:
            return TextQualityReport(
                is_corrupted=True,
                reason="possível shift ASCII ou ausência anômala de espaços",
                total_chars=total_chars,
                control_ratio=control_ratio,
                garbled_ratio=garbled_ratio,
                readable_ratio=readable_ratio,
            )

    return TextQualityReport(
        is_corrupted=False,
        reason="ok",
        total_chars=total_chars,
        control_ratio=control_ratio,
        garbled_ratio=garbled_ratio,
        readable_ratio=readable_ratio,
    )


def _extract_text_with_pypdf(reader: PdfReader) -> str:
    pages_text: list[str] = []
    try:
        for page in reader.pages:
            text = (page.extract_text() or "").strip()
            if text:
                pages_text.append(text)
    except (PdfReadError, ValueError, KeyError, TypeError) as exc:
        raise PermanentParseError("Falha estrutural ao extrair texto do PDF corrompido") from exc
    return "\n\n".join(pages_text).strip()


def extract_text_with_pymupdf(raw_bytes: bytes) -> str:
    """Extrator de fallback estrutural baseado em PyMuPDF (fitz)."""
    import pymupdf

    pages_text: list[str] = []
    with pymupdf.open(stream=raw_bytes, filetype="pdf") as document:  # type: ignore[no-untyped-call]
        for page in document:
            text = str(page.get_text("text") or "").strip()
            if text:
                pages_text.append(text)
    return "\n\n".join(pages_text).strip()


def _extract_filename_stem(filename: str) -> str:
    name = Path(filename).name
    raw_stem = name[:-4] if name.lower().endswith(".pdf") else Path(filename).stem
    return sanitize_pdf_text(raw_stem).strip()


def _resolve_pdf_title(filename: str, raw_meta_title: str | None) -> str:
    file_stem = _extract_filename_stem(filename)
    if file_stem and file_stem not in {".", ".."} and not _ONLY_PUNCT_RE.fullmatch(file_stem):
        return file_stem

    if raw_meta_title:
        meta_quality = assess_text_quality(raw_meta_title)
        if not meta_quality.is_corrupted:
            meta_title = sanitize_pdf_text(raw_meta_title).strip()
            if meta_title:
                return meta_title

    return "Documento PDF"


def _accept_candidate_text(raw_text: str) -> str | None:
    if not raw_text or not raw_text.strip():
        return None
    report = assess_text_quality(raw_text)
    if report.is_corrupted:
        return None
    sanitized = sanitize_pdf_text(raw_text).strip()
    return sanitized or None


def parse_pdf(
    raw_bytes: bytes,
    filename: str,
    *,
    ocr_provider: PdfOcrProvider | None = None,
) -> list[ExtractedDocument]:
    """Extrai texto de PDF com prioridade de título por arquivo, sanitização e fallback."""
    if not raw_bytes:
        raise PermanentParseError("Arquivo PDF vazio")

    try:
        reader = PdfReader(io.BytesIO(raw_bytes))
    except (PdfReadError, ValueError, OSError) as exc:
        raise PermanentParseError("Arquivo PDF corrompido ou inválido") from exc

    if reader.is_encrypted:
        raise PermanentParseError("PDF protegido por senha/criptografado não pode ser processado")

    # Camada 1: extração primária via pypdf
    final_text = _accept_candidate_text(_extract_text_with_pypdf(reader))

    # Camada 2: fallback estrutural via PyMuPDF
    if final_text is None:
        try:
            fallback_raw = extract_text_with_pymupdf(raw_bytes)
        except Exception:
            fallback_raw = ""
        final_text = _accept_candidate_text(fallback_raw)

    # Camada 3: provedor OCR plugável opcional
    if final_text is None and ocr_provider is not None:
        try:
            ocr_raw = ocr_provider.extract_text(raw_bytes, filename)
        except Exception:
            ocr_raw = ""
        final_text = _accept_candidate_text(ocr_raw)

    if final_text is None:
        raise PermanentParseError(_UNREADABLE_PDF_MESSAGE)

    raw_meta_title: str | None = None
    if reader.metadata and reader.metadata.title:
        raw_meta_title = str(reader.metadata.title)

    title = _resolve_pdf_title(filename, raw_meta_title)

    return [
        ExtractedDocument(
            title=title,
            content=final_text,
            content_format="markdown",
            origin="import:pdf",
        )
    ]
