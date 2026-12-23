"""Sanitização segura de queries de busca e validação de identificadores."""

from __future__ import annotations

import re
import uuid

_CONTROL_CHARS_RE = re.compile(r"[\x00-\x1f\x7f]+")
_TSQUERY_UNSAFE_RE = re.compile(r"[&|!:*()'\"\\<>@#$%^~`{}\[\];,?=+]+")
_MULTI_SPACE_RE = re.compile(r"\s+")


def sanitize_fts_query(raw_query: str, max_length: int = 200) -> str:
    """Sanitiza a entrada do usuário para busca literal segura sem erros de tsquery."""
    cleaned = _CONTROL_CHARS_RE.sub(" ", raw_query)
    cleaned = _TSQUERY_UNSAFE_RE.sub(" ", cleaned)
    cleaned = _MULTI_SPACE_RE.sub(" ", cleaned).strip()
    if len(cleaned) > max_length:
        cleaned = cleaned[:max_length].rsplit(" ", 1)[0].strip() or cleaned[:max_length]
    return cleaned


def is_valid_uuid(value: str) -> bool:
    """Verifica se a string é um UUID válido."""
    try:
        uuid.UUID(value.strip())
        return True
    except (ValueError, AttributeError):
        return False
