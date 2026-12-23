"""Chunker de texto ordenado com overlap configurável para indexação vetorial."""

from __future__ import annotations

import re

from pydantic import BaseModel

_MULTI_NEWLINES_RE = re.compile(r"\n{3,}")


class TextChunk(BaseModel):
    """Segmento ordenado de texto extraído de um documento."""

    model_config = {"frozen": True}

    chunk_index: int
    content: str


def chunk_text(
    text: str,
    max_chars: int = 1000,
    overlap_chars: int = 150,
) -> list[TextChunk]:
    """Divide texto longo em chunks ordenados preservando limites de palavras/parágrafos."""
    if max_chars <= 0:
        raise ValueError("max_chars deve ser positivo")
    if overlap_chars < 0 or overlap_chars >= max_chars:
        raise ValueError("overlap_chars deve estar entre 0 e max_chars - 1")

    normalized = _MULTI_NEWLINES_RE.sub("\n\n", text.strip())
    if not normalized:
        return []

    if len(normalized) <= max_chars:
        return [TextChunk(chunk_index=0, content=normalized)]

    chunks: list[TextChunk] = []
    start = 0
    total_len = len(normalized)
    chunk_index = 0

    while start < total_len:
        end = min(total_len, start + max_chars)
        if end < total_len:
            split_at = normalized.rfind("\n\n", start + max_chars // 2, end)
            if split_at == -1:
                split_at = normalized.rfind(" ", start + max_chars // 2, end)
            if split_at != -1 and split_at > start:
                end = split_at

        piece = normalized[start:end].strip()
        if piece:
            chunks.append(TextChunk(chunk_index=chunk_index, content=piece))
            chunk_index += 1

        if end >= total_len:
            break

        next_start = max(start + 1, end - overlap_chars)
        while next_start < total_len and normalized[next_start].isspace():
            next_start += 1
        start = next_start

    return chunks
