"""Configuração fail-closed dos workers de ingestão."""

from __future__ import annotations

import os
from collections.abc import Mapping

from pydantic import BaseModel, Field, field_validator


class Settings(BaseModel):
    """Configurações validadas do serviço de workers de ingestão."""

    model_config = {"frozen": True}

    database_url: str = Field(min_length=1)
    rabbitmq_url: str = Field(min_length=1)
    ingestion_queue_name: str = Field(min_length=1)
    storage_root: str = Field(min_length=1)
    ingestion_dlx_name: str = Field(default="osknow.ingestion.dlx", min_length=1)
    ingestion_dlq_name: str = Field(default="osknow.ingestion.dlq", min_length=1)
    max_job_retries: int = Field(default=3, ge=1)
    prefetch_count: int = Field(default=1, ge=1)
    health_port: int = Field(default=8084, ge=1, le=65535)
    log_level: str = Field(default="INFO")

    @field_validator(
        "database_url",
        "rabbitmq_url",
        "ingestion_queue_name",
        "storage_root",
        "ingestion_dlx_name",
        "ingestion_dlq_name",
    )
    @classmethod
    def _must_not_be_blank(cls, value: str) -> str:
        stripped = value.strip()
        if not stripped:
            raise ValueError("valor obrigatório não pode ser vazio")
        return stripped


def _require_env(env: Mapping[str, str], key: str) -> str:
    value = env.get(key, "").strip()
    if not value:
        raise ValueError(f"Variável de ambiente obrigatória ausente ou vazia: {key}")
    return value


def load_settings(env: Mapping[str, str] | None = None) -> Settings:
    """Carrega e valida as variáveis de ambiente em modo fail-closed."""
    source = os.environ if env is None else env
    return Settings(
        database_url=_require_env(source, "DATABASE_URL"),
        rabbitmq_url=_require_env(source, "RABBITMQ_URL"),
        ingestion_queue_name=_require_env(source, "INGESTION_QUEUE_NAME"),
        storage_root=_require_env(source, "STORAGE_ROOT"),
        ingestion_dlx_name=source.get("INGESTION_DLX_NAME", "osknow.ingestion.dlx").strip()
        or "osknow.ingestion.dlx",
        ingestion_dlq_name=source.get("INGESTION_DLQ_NAME", "osknow.ingestion.dlq").strip()
        or "osknow.ingestion.dlq",
        max_job_retries=int(source.get("MAX_JOB_RETRIES", "3")),
        prefetch_count=int(source.get("PREFETCH_COUNT", "1")),
        health_port=int(source.get("HEALTH_PORT", "8084")),
        log_level=source.get("LOG_LEVEL", "INFO").strip().upper() or "INFO",
    )
