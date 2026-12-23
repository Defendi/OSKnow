"""Configuração fail-closed do search-service."""

from __future__ import annotations

import os
from collections.abc import Mapping

from pydantic import BaseModel, Field, field_validator


class Settings(BaseModel):
    """Configurações validadas do serviço de busca híbrida."""

    model_config = {"frozen": True}

    database_url: str = Field(min_length=1)
    port: int = Field(default=8085, ge=1, le=65535)
    log_level: str = Field(default="INFO")
    embedding_provider: str = Field(default="deterministic", min_length=1)
    embedding_model_id: str = Field(default="osknow-hash-v1", min_length=1)
    embedding_dimensions: int = Field(default=384, ge=1)
    embedding_api_url: str = Field(default="")
    embedding_api_key: str = Field(default="")
    embedding_timeout_seconds: float = Field(default=5.0, gt=0.0)
    rrf_k: int = Field(default=60, ge=1)
    otel_exporter_otlp_endpoint: str = Field(default="")

    @field_validator("database_url", "embedding_provider", "embedding_model_id")
    @classmethod
    def _must_not_be_blank(cls, value: str) -> str:
        stripped = value.strip()
        if not stripped:
            raise ValueError("valor obrigatório não pode ser vazio")
        return stripped


def load_settings(env: Mapping[str, str] | None = None) -> Settings:
    """Carrega e valida variáveis de ambiente em modo fail-closed."""
    source = os.environ if env is None else env
    database_url = source.get("DATABASE_URL", "").strip()
    if not database_url:
        raise ValueError("Variável de ambiente obrigatória ausente ou vazia: DATABASE_URL")

    return Settings(
        database_url=database_url,
        port=int(source.get("PORT", "8085")),
        log_level=source.get("LOG_LEVEL", "INFO").strip().upper() or "INFO",
        embedding_provider=(
            source.get("OSKNOW_EMBEDDING_PROVIDER", "deterministic").strip().lower()
            or "deterministic"
        ),
        embedding_model_id=(
            source.get("OSKNOW_EMBEDDING_MODEL_ID", "osknow-hash-v1").strip() or "osknow-hash-v1"
        ),
        embedding_dimensions=int(source.get("OSKNOW_EMBEDDING_DIMENSIONS", "384")),
        embedding_api_url=source.get("OSKNOW_EMBEDDING_API_URL", "").strip(),
        embedding_api_key=source.get("OSKNOW_EMBEDDING_API_KEY", "").strip(),
        embedding_timeout_seconds=float(source.get("OSKNOW_EMBEDDING_TIMEOUT_SECONDS", "5.0")),
        rrf_k=int(source.get("OSKNOW_RRF_K", "60")),
        otel_exporter_otlp_endpoint=source.get("OTEL_EXPORTER_OTLP_ENDPOINT", "").strip(),
    )
