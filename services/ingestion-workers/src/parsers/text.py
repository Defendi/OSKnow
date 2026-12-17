"""Parsers seguros para arquivos textuais (.md, .txt, .html)."""

from __future__ import annotations

import re
from pathlib import Path

from bs4 import BeautifulSoup

from src.models import ExtractedDocument, PermanentParseError
from src.parsers.html_utils import html_to_clean_markdown

_MD_HEADING_RE = re.compile(r"^#\s+(.+)$", re.MULTILINE)


def _decode_text(raw_bytes: bytes) -> str:
    if not raw_bytes:
        raise PermanentParseError("Arquivo textual vazio")
    try:
        return raw_bytes.decode("utf-8")
    except UnicodeDecodeError:
        return raw_bytes.decode("latin-1", errors="replace")


def parse_markdown(raw_bytes: bytes, filename: str) -> list[ExtractedDocument]:
    """Lê arquivo Markdown extraindo título do primeiro heading ou nome do arquivo."""
    text = _decode_text(raw_bytes).strip()
    match = _MD_HEADING_RE.search(text)
    title = match.group(1).strip() if match else (Path(filename).stem or "Documento Markdown")
    return [
        ExtractedDocument(
            title=title,
            content=text,
            content_format="markdown",
            origin="import:md",
        )
    ]


def parse_txt(raw_bytes: bytes, filename: str) -> list[ExtractedDocument]:
    """Lê arquivo texto simples preservando conteúdo em Markdown."""
    text = _decode_text(raw_bytes).strip()
    title = Path(filename).stem or "Documento Texto"
    return [
        ExtractedDocument(
            title=title,
            content=text,
            content_format="markdown",
            origin="import:txt",
        )
    ]


def parse_html(raw_bytes: bytes, filename: str) -> list[ExtractedDocument]:
    """Sanitiza HTML removendo scripts/eventos e converte para Markdown limpo."""
    raw_html = _decode_text(raw_bytes)
    soup = BeautifulSoup(raw_html, "html.parser")
    title_el = soup.find("title")
    title = (
        title_el.get_text(strip=True)
        if title_el is not None and title_el.get_text(strip=True)
        else (Path(filename).stem or "Documento HTML")
    )
    markdown_content = html_to_clean_markdown(raw_html)
    return [
        ExtractedDocument(
            title=title,
            content=markdown_content,
            content_format="markdown",
            origin="import:html",
        )
    ]
