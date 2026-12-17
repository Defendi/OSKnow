"""Parsers seguros para documentos Office (.docx e .doc) com proteção anti zip-bomb."""

from __future__ import annotations

import io
import re
import zipfile
from pathlib import Path

from docx import Document as DocxDocument

from src.models import ExtractedDocument, PermanentParseError

MAX_DECOMPRESSED_BYTES = 50 * 1024 * 1024
MAX_COMPRESSION_RATIO = 100
_PRINTABLE_ASCII_RE = re.compile(rb"[ -~\r\n\t]{4,}")


def validate_zip_limits(
    raw_bytes: bytes,
    max_decompressed_bytes: int = MAX_DECOMPRESSED_BYTES,
    max_ratio: int = MAX_COMPRESSION_RATIO,
) -> None:
    """Inspeciona o ZIP de um .docx contra zip-bombs antes da leitura."""
    try:
        with zipfile.ZipFile(io.BytesIO(raw_bytes)) as zf:
            total_uncompressed = 0
            for info in zf.infolist():
                if info.file_size < 0:
                    raise PermanentParseError("Entrada ZIP inválida no arquivo .docx")
                total_uncompressed += info.file_size
                if total_uncompressed > max_decompressed_bytes:
                    raise PermanentParseError(
                        "Arquivo .docx excede limite máximo de descompressão (zip-bomb bloqueado)"
                    )
                if (
                    info.compress_size > 0
                    and info.file_size > 1024 * 1024
                    and (info.file_size / info.compress_size) > max_ratio
                ):
                    raise PermanentParseError(
                        "Taxa de compressão suspeita no arquivo .docx (zip-bomb bloqueado)"
                    )
    except zipfile.BadZipFile as exc:
        raise PermanentParseError("Arquivo .docx corrompido ou ZIP inválido") from exc


def parse_docx(raw_bytes: bytes, filename: str) -> list[ExtractedDocument]:
    """Extrai parágrafos e tabelas de arquivo .docx sem executar macros."""
    if not raw_bytes:
        raise PermanentParseError("Arquivo .docx vazio")

    validate_zip_limits(raw_bytes)

    try:
        doc = DocxDocument(io.BytesIO(raw_bytes))
    except Exception as exc:
        raise PermanentParseError("Arquivo .docx inválido ou corrompido") from exc

    blocks: list[str] = []
    for paragraph in doc.paragraphs:
        text = paragraph.text.strip()
        if not text:
            continue
        style_name = (paragraph.style.name or "").lower() if paragraph.style else ""
        if style_name.startswith("heading"):
            suffix = style_name.replace("heading", "").strip()
            level = int(suffix) if suffix.isdigit() else 1
            level = min(max(level, 1), 6)
            blocks.append(f"{'#' * level} {text}")
        else:
            blocks.append(text)

    for table in doc.tables:
        rows_md: list[str] = []
        for idx, row in enumerate(table.rows):
            cells = [cell.text.strip().replace("\n", " ") for cell in row.cells]
            rows_md.append("| " + " | ".join(cells) + " |")
            if idx == 0:
                rows_md.append("| " + " | ".join("---" for _ in cells) + " |")
        if rows_md:
            blocks.append("\n".join(rows_md))

    title = Path(filename).stem or "Documento Word"
    return [
        ExtractedDocument(
            title=title,
            content="\n\n".join(blocks).strip(),
            content_format="markdown",
            origin="import:docx",
        )
    ]


def parse_doc(raw_bytes: bytes, filename: str) -> list[ExtractedDocument]:
    """Extrai texto legível de arquivo .doc legado de forma passiva (sem macros/binários)."""
    if not raw_bytes:
        raise PermanentParseError("Arquivo .doc vazio")

    chunks = [match.decode("latin-1").strip() for match in _PRINTABLE_ASCII_RE.findall(raw_bytes)]
    cleaned_lines = [line for line in chunks if len(line) >= 4]
    extracted = "\n\n".join(cleaned_lines).strip()
    if not extracted:
        raise PermanentParseError("Não foi possível extrair texto legível do arquivo .doc")

    title = Path(filename).stem or "Documento Word"
    return [
        ExtractedDocument(
            title=title,
            content=extracted,
            content_format="markdown",
            origin="import:doc",
        )
    ]
