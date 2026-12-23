"""Modelos Pydantic v2 de requisição e resposta do search-service."""

from __future__ import annotations

from datetime import datetime
from enum import StrEnum

from pydantic import BaseModel, Field


class SearchMode(StrEnum):
    """Modos de busca suportados pelo OSKnow Search."""

    HYBRID = "hybrid"
    TEXTUAL = "textual"
    SEMANTIC = "semantic"
    METADATA = "metadata"


class SearchRequest(BaseModel):
    """Parâmetros de busca combináveis com filtros de metadados."""

    query: str = Field(default="")
    mode: SearchMode = Field(default=SearchMode.HYBRID)
    collection_id: str | None = None
    notebook_id: str | None = None
    tag: str | None = None
    category: str | None = None
    origin: str | None = None
    date_from: datetime | None = None
    date_to: datetime | None = None
    limit: int = Field(default=20, ge=1, le=100)
    offset: int = Field(default=0, ge=0)


class SearchHit(BaseModel):
    """Item individual retornado na busca."""

    document_id: str
    workspace_id: str
    notebook_id: str
    title: str
    origin: str
    current_version: int
    score: float
    fts_rank: int | None = None
    semantic_rank: int | None = None
    snippet: str = ""
    tags: list[str] = Field(default_factory=list)
    updated_at: datetime


class SearchResponse(BaseModel):
    """Resposta paginada da busca híbrida."""

    mode: SearchMode
    query: str
    total: int
    took_ms: float
    items: list[SearchHit]
