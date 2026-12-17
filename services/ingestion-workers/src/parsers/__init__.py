"""Registro de parsers isolados por extensão de arquivo."""

from __future__ import annotations

from collections.abc import Callable

from src.models import ExtractedDocument, PermanentParseError
from src.parsers.enex import parse_enex
from src.parsers.office import parse_doc, parse_docx
from src.parsers.pdf import parse_pdf
from src.parsers.text import parse_html, parse_markdown, parse_txt

ParserFunc = Callable[[bytes, str], list[ExtractedDocument]]

_PARSERS: dict[str, ParserFunc] = {
    ".enex": parse_enex,
    ".pdf": parse_pdf,
    ".docx": parse_docx,
    ".doc": parse_doc,
    ".md": parse_markdown,
    ".txt": parse_txt,
    ".html": parse_html,
}


def parse_document(
    raw_bytes: bytes,
    filename: str,
    extension: str,
) -> list[ExtractedDocument]:
    """Seleciona e executa o parser seguro correspondente à extensão do arquivo."""
    normalized = extension.strip().lower()
    parser = _PARSERS.get(normalized)
    if parser is None:
        raise PermanentParseError(f"Extensão não suportada para parsing: {normalized}")
    return parser(raw_bytes, filename)
