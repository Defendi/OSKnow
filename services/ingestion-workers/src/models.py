"""Modelos de domínio e contratos de mensagens dos workers de ingestão."""

from __future__ import annotations

from datetime import datetime
from typing import Protocol

from pydantic import BaseModel, Field

STATUS_PENDING = "pendente"
STATUS_PROCESSING = "processando"
STATUS_COMPLETED = "concluído"
STATUS_COMPLETED_WITH_ERRORS = "concluído_com_erros"
STATUS_ERROR = "erro"
STATUS_CANCELLED = "cancelado"


class PermanentParseError(Exception):
    """Erro permanente de parsing/segurança que não deve ser reprocessado."""


class ExtractedAttachment(BaseModel):
    """Anexo binário extraído de um arquivo importado (ex.: recursos de .enex)."""

    model_config = {"frozen": True}

    filename: str = Field(min_length=1)
    mime_type: str = Field(default="application/octet-stream")
    data: bytes


class ExtractedDocument(BaseModel):
    """Documento estruturado extraído pelo parser para persistência na Library e PostgreSQL."""

    model_config = {"frozen": True}

    title: str = Field(min_length=1)
    content: str = Field(default="")
    content_format: str = Field(default="markdown")
    origin: str = Field(min_length=1)
    tags: list[str] = Field(default_factory=list)
    created_at: datetime | None = None
    updated_at: datetime | None = None
    attachments: list[ExtractedAttachment] = Field(default_factory=list)


class IngestionJobMessage(BaseModel):
    """Contrato JSON da mensagem publicada na fila osknow.ingestion.jobs."""

    model_config = {"frozen": True}

    job_id: str = Field(min_length=1)
    batch_id: str = Field(min_length=1)
    workspace_id: str = Field(min_length=1)
    notebook_id: str = Field(min_length=1)
    user_id: str = Field(min_length=1)
    filename: str = Field(min_length=1)
    content_type: str = Field(default="application/octet-stream")
    extension: str = Field(min_length=1)
    size_bytes: int = Field(ge=0)
    sha256: str = Field(min_length=1)
    storage_key: str = Field(min_length=1)
    correlation_id: str = Field(default="")


class IndexingJobMessage(BaseModel):
    """Contrato JSON do evento publicado na fila osknow.indexing.jobs."""

    model_config = {"frozen": True}

    document_id: str = Field(min_length=1)
    workspace_id: str = Field(min_length=1)
    notebook_id: str = Field(default="")
    version_id: str | None = None
    version_number: int = Field(ge=1)
    title: str = Field(default="")
    content: str = Field(default="")
    correlation_id: str = Field(default="")


class JobProcessor(Protocol):
    """Interface plugável para processadores/parsers de jobs de ingestão."""

    def process(self, message: IngestionJobMessage) -> None:
        """Executa o processamento do arquivo associado ao job."""
        ...
