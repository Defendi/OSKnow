"""Configuração fail-closed do mcp-server (sem acesso direto ao banco de dados)."""

from __future__ import annotations

import os
from collections.abc import Mapping

from pydantic import BaseModel, Field, field_validator


class Settings(BaseModel):
    """Configurações validadas do servidor MCP."""

    model_config = {"frozen": True}

    auth_service_url: str = Field(min_length=1)
    core_service_url: str = Field(min_length=1)
    search_service_url: str = Field(min_length=1)
    port: int = Field(default=8086, ge=1, le=65535)
    log_level: str = Field(default="INFO")
    http_timeout_seconds: float = Field(default=10.0, gt=0.0)
    rabbitmq_url: str = Field(default="")
    audit_queue_name: str = Field(default="osknow.audit.events", min_length=1)
    otel_exporter_otlp_endpoint: str = Field(default="")

    @field_validator("auth_service_url", "core_service_url", "search_service_url")
    @classmethod
    def _validate_http_url(cls, value: str) -> str:
        stripped = value.strip().rstrip("/")
        if not stripped.startswith(("http://", "https://")):
            raise ValueError("URL de serviço interno deve iniciar com http:// ou https://")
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
        auth_service_url=_require_env(source, "AUTH_SERVICE_URL"),
        core_service_url=_require_env(source, "CORE_SERVICE_URL"),
        search_service_url=_require_env(source, "SEARCH_SERVICE_URL"),
        port=int(source.get("PORT", "8086")),
        log_level=source.get("LOG_LEVEL", "INFO").strip().upper() or "INFO",
        http_timeout_seconds=float(source.get("HTTP_TIMEOUT_SECONDS", "10.0")),
        rabbitmq_url=source.get("RABBITMQ_URL", "").strip(),
        audit_queue_name=source.get("AUDIT_QUEUE_NAME", "osknow.audit.events").strip()
        or "osknow.audit.events",
        otel_exporter_otlp_endpoint=source.get("OTEL_EXPORTER_OTLP_ENDPOINT", "").strip(),
    )
