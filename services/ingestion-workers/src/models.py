"""Modelos de domínio e contratos de mensagens dos workers de ingestão."""

from __future__ import annotations

from typing import Protocol

from pydantic import BaseModel, Field

STATUS_PENDING = "pendente"
STATUS_PROCESSING = "processando"
STATUS_COMPLETED = "concluído"
STATUS_COMPLETED_WITH_ERRORS = "concluído_com_erros"
STATUS_ERROR = "erro"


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


class JobProcessor(Protocol):
    """Interface plugável para processadores/parsers de jobs de ingestão."""

    def process(self, message: IngestionJobMessage) -> None:
        """Executa o processamento do arquivo associado ao job."""
        ...
