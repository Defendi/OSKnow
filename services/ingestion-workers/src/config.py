"""Configuração fail-closed dos workers de ingestão."""

from __future__ import annotations

import os
from collections.abc import Mapping

from pydantic import BaseModel, Field, field_validator

DEV_WEBHOOK_SECRET_ENCRYPTION_KEY = "osknow-dev-webhook-encryption-key"
MIN_WEBHOOK_ENCRYPTION_KEY_LEN = 32
DEFAULT_MAX_RECAPTURE_BYTES = 5 * 1024 * 1024


class Settings(BaseModel):
    """Configurações validadas do serviço de workers de ingestão."""

    model_config = {"frozen": True}

    app_env: str = Field(default="development")
    database_url: str = Field(min_length=1)
    rabbitmq_url: str = Field(min_length=1)
    ingestion_queue_name: str = Field(min_length=1)
    storage_root: str = Field(min_length=1)
    ingestion_dlx_name: str = Field(default="osknow.ingestion.dlx", min_length=1)
    ingestion_dlq_name: str = Field(default="osknow.ingestion.dlq", min_length=1)
    indexing_queue_name: str = Field(default="osknow.indexing.jobs", min_length=1)
    indexing_dlq_name: str = Field(default="osknow.indexing.dlq", min_length=1)
    webhook_queue_name: str = Field(default="osknow.webhooks.dispatch", min_length=1)
    webhook_secret_encryption_key: str = Field(default=DEV_WEBHOOK_SECRET_ENCRYPTION_KEY)
    ssrf_allowlist: str = Field(default="")
    url_recapture_poll_seconds: float = Field(default=60.0, gt=0.0)
    max_recapture_bytes: int = Field(default=DEFAULT_MAX_RECAPTURE_BYTES, ge=1)
    embedding_provider: str = Field(default="deterministic", min_length=1)
    embedding_model_id: str = Field(default="osknow-hash-v1", min_length=1)
    embedding_dimensions: int = Field(default=384, ge=1)
    embedding_api_url: str = Field(default="")
    embedding_api_key: str = Field(default="")
    embedding_timeout_seconds: float = Field(default=15.0, gt=0.0)
    chunk_size_chars: int = Field(default=1000, ge=100)
    chunk_overlap_chars: int = Field(default=150, ge=0)
    max_job_retries: int = Field(default=3, ge=1)
    prefetch_count: int = Field(default=1, ge=1)
    health_port: int = Field(default=8084, ge=1, le=65535)
    log_level: str = Field(default="INFO")
    otel_exporter_otlp_endpoint: str = Field(default="")
    pdf_ocr_enabled: bool = Field(default=False)

    @field_validator(
        "database_url",
        "rabbitmq_url",
        "ingestion_queue_name",
        "storage_root",
        "ingestion_dlx_name",
        "ingestion_dlq_name",
        "indexing_queue_name",
        "indexing_dlq_name",
        "embedding_provider",
        "embedding_model_id",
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


def _resolve_webhook_encryption_key(source: Mapping[str, str], app_env: str) -> str:
    explicit_key = source.get("WEBHOOK_SECRET_ENCRYPTION_KEY", "").strip()
    session_secret = source.get("SESSION_SECRET", "").strip()

    if app_env == "production":
        if not explicit_key:
            raise ValueError(
                "Variável de ambiente obrigatória em produção ausente ou vazia: "
                "WEBHOOK_SECRET_ENCRYPTION_KEY"
            )
        if len(explicit_key) < MIN_WEBHOOK_ENCRYPTION_KEY_LEN:
            raise ValueError(
                "WEBHOOK_SECRET_ENCRYPTION_KEY em produção deve ter no mínimo "
                f"{MIN_WEBHOOK_ENCRYPTION_KEY_LEN} caracteres"
            )
        if explicit_key == DEV_WEBHOOK_SECRET_ENCRYPTION_KEY:
            raise ValueError(
                "WEBHOOK_SECRET_ENCRYPTION_KEY em produção não pode utilizar "
                "a chave padrão de desenvolvimento"
            )
        if session_secret and explicit_key == session_secret:
            raise ValueError(
                "WEBHOOK_SECRET_ENCRYPTION_KEY em produção deve ser distinta de SESSION_SECRET"
            )
        return explicit_key

    return (
        explicit_key
        or source.get("WEBHOOK_SECRET_KEY", "").strip()
        or session_secret
        or DEV_WEBHOOK_SECRET_ENCRYPTION_KEY
    )


def load_settings(env: Mapping[str, str] | None = None) -> Settings:
    """Carrega e valida as variáveis de ambiente em modo fail-closed."""
    source = os.environ if env is None else env
    app_env = source.get("APP_ENV", "development").strip().lower() or "development"
    webhook_key = _resolve_webhook_encryption_key(source, app_env)
    return Settings(
        app_env=app_env,
        database_url=_require_env(source, "DATABASE_URL"),
        rabbitmq_url=_require_env(source, "RABBITMQ_URL"),
        ingestion_queue_name=_require_env(source, "INGESTION_QUEUE_NAME"),
        storage_root=_require_env(source, "STORAGE_ROOT"),
        ingestion_dlx_name=source.get("INGESTION_DLX_NAME", "osknow.ingestion.dlx").strip()
        or "osknow.ingestion.dlx",
        ingestion_dlq_name=source.get("INGESTION_DLQ_NAME", "osknow.ingestion.dlq").strip()
        or "osknow.ingestion.dlq",
        indexing_queue_name=source.get("INDEXING_QUEUE_NAME", "osknow.indexing.jobs").strip()
        or "osknow.indexing.jobs",
        indexing_dlq_name=source.get("INDEXING_DLQ_NAME", "osknow.indexing.dlq").strip()
        or "osknow.indexing.dlq",
        webhook_queue_name=source.get("WEBHOOK_QUEUE_NAME", "osknow.webhooks.dispatch").strip()
        or "osknow.webhooks.dispatch",
        webhook_secret_encryption_key=webhook_key,
        ssrf_allowlist=",".join(
            p
            for p in (
                source.get("SSRF_ALLOWLIST", "").strip(),
                source.get("WEBHOOK_ALLOWED_INTERNAL_HOSTS", "").strip(),
            )
            if p
        ),
        url_recapture_poll_seconds=float(source.get("URL_RECAPTURE_POLL_SECONDS", "60")),
        max_recapture_bytes=int(
            source.get("MAX_RECAPTURE_BYTES", str(DEFAULT_MAX_RECAPTURE_BYTES))
        ),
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
        embedding_timeout_seconds=float(source.get("OSKNOW_EMBEDDING_TIMEOUT_SECONDS", "15.0")),
        chunk_size_chars=int(source.get("OSKNOW_CHUNK_SIZE_CHARS", "1000")),
        chunk_overlap_chars=int(source.get("OSKNOW_CHUNK_OVERLAP_CHARS", "150")),
        max_job_retries=int(source.get("MAX_JOB_RETRIES", "3")),
        prefetch_count=int(source.get("PREFETCH_COUNT", "1")),
        health_port=int(source.get("HEALTH_PORT", "8084")),
        log_level=source.get("LOG_LEVEL", "INFO").strip().upper() or "INFO",
        otel_exporter_otlp_endpoint=source.get("OTEL_EXPORTER_OTLP_ENDPOINT", "").strip(),
        pdf_ocr_enabled=source.get("PDF_OCR_ENABLED", "").strip().lower() in {"true", "1"},
    )
