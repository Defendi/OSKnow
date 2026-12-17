"""Parser seguro para arquivos PDF com detecção explícita de criptografia e corrupção."""

from __future__ import annotations

import io
from pathlib import Path

from pypdf import PdfReader
from pypdf.errors import PdfReadError

from src.models import ExtractedDocument, PermanentParseError


def parse_pdf(raw_bytes: bytes, filename: str) -> list[ExtractedDocument]:
    """Extrai texto de arquivo PDF rejeitando arquivos criptografados ou corrompidos."""
    if not raw_bytes:
        raise PermanentParseError("Arquivo PDF vazio")

    try:
        reader = PdfReader(io.BytesIO(raw_bytes))
    except (PdfReadError, ValueError, OSError) as exc:
        raise PermanentParseError("Arquivo PDF corrompido ou inválido") from exc

    if reader.is_encrypted:
        raise PermanentParseError("PDF protegido por senha/criptografado não pode ser processado")

    pages_text: list[str] = []
    try:
        for page in reader.pages:
            text = (page.extract_text() or "").strip()
            if text:
                pages_text.append(text)
    except (PdfReadError, ValueError, KeyError, TypeError) as exc:
        raise PermanentParseError("Falha estrutural ao extrair texto do PDF corrompido") from exc

    extracted_text = "\n\n".join(pages_text).strip()
    meta_title = ""
    if reader.metadata and reader.metadata.title:
        meta_title = str(reader.metadata.title).strip()

    title = meta_title or Path(filename).stem or "Documento PDF"

    return [
        ExtractedDocument(
            title=title,
            content=extracted_text,
            content_format="markdown",
            origin="import:pdf",
        )
    ]
