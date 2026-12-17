"""Utilitários seguros de sanitização HTML/ENML e conversão para Markdown."""

from __future__ import annotations

import re

from bs4 import BeautifulSoup
from markdownify import markdownify as md

_DANGEROUS_TAGS = ("script", "style", "iframe", "object", "embed", "svg", "form", "noscript")
_MULTI_BLANK_LINES_RE = re.compile(r"\n{3,}")


def html_to_clean_markdown(html_content: str) -> str:
    """Sanitiza HTML/ENML removendo scripts/eventos e converte para Markdown limpo."""
    soup = BeautifulSoup(html_content, "html.parser")

    for tag_name in _DANGEROUS_TAGS:
        for tag in soup.find_all(tag_name):
            tag.decompose()

    for tag in soup.find_all(True):
        attrs_to_remove = [
            attr
            for attr, val in list(tag.attrs.items())
            if attr.lower().startswith("on")
            or (
                attr.lower() in ("href", "src", "action")
                and isinstance(val, str)
                and val.strip().lower().startswith(("javascript:", "data:text/html"))
            )
        ]
        for attr in attrs_to_remove:
            del tag.attrs[attr]

    # Converte checkboxes ENML (<en-todo checked="true"/>)
    for todo in soup.find_all("en-todo"):
        checked = str(todo.get("checked", "")).lower() == "true"
        todo.replace_with("[x] " if checked else "[ ] ")

    # Converte referências <en-media> em placeholders legíveis
    for media in soup.find_all("en-media"):
        mime = str(media.get("type", "anexo"))
        media_hash = str(media.get("hash", ""))[:12]
        label = f"[Anexo: {mime} ({media_hash})]" if media_hash else f"[Anexo: {mime}]"
        media.replace_with(label)

    markdown_text: str = md(str(soup), heading_style="ATX", strip=["img"])
    cleaned = _MULTI_BLANK_LINES_RE.sub("\n\n", markdown_text).strip()
    return cleaned
