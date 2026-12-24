"""Configuração fail-closed do mcp-server (sem acesso direto ao banco de dados)."""

from __future__ import annotations

import os
from collections.abc import Mapping

from pydantic import BaseModel, Field, field_validator

DEFAULT_MCP_RATE_LIMIT_RPM = 120
DEFAULT_MCP_FORWARDED_ALLOW_IPS = "127.0.0.1,172.16.0.0/12,10.0.0.0/8,192.168.0.0/16"

DEFAULT_MCP_ALLOWED_HOSTS: tuple[str, ...] = (
    "localhost",
    "localhost:*",
    "127.0.0.1",
    "127.0.0.1:*",
    "[::1]",
    "[::1]:*",
    "osknow-mcp-server",
    "osknow-mcp-server:*",
    "mcp-server",
    "mcp-server:*",
)

DEFAULT_MCP_ALLOWED_ORIGINS: tuple[str, ...] = (
    "http://localhost",
    "http://localhost:*",
    "https://localhost",
    "https://localhost:*",
    "http://127.0.0.1",
    "http://127.0.0.1:*",
    "https://127.0.0.1",
    "https://127.0.0.1:*",
    "http://[::1]",
    "http://[::1]:*",
)


def _parse_csv_tuple(raw: str, default: tuple[str, ...]) -> tuple[str, ...]:
    items = tuple(part.strip() for part in raw.split(",") if part.strip())
    return items if items else default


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
    app_env: str = Field(default="development")
    mcp_rate_limit_rpm: int = Field(default=DEFAULT_MCP_RATE_LIMIT_RPM, ge=0)
    mcp_allowed_hosts: tuple[str, ...] = Field(default=DEFAULT_MCP_ALLOWED_HOSTS)
    mcp_allowed_origins: tuple[str, ...] = Field(default=DEFAULT_MCP_ALLOWED_ORIGINS)
    mcp_forwarded_allow_ips: str = Field(default=DEFAULT_MCP_FORWARDED_ALLOW_IPS, min_length=1)
    metrics_auth_token: str = Field(default="")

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
        app_env=source.get("APP_ENV", "development").strip().lower() or "development",
        mcp_rate_limit_rpm=int(
            source.get("MCP_RATE_LIMIT_RPM", str(DEFAULT_MCP_RATE_LIMIT_RPM))
        ),
        mcp_allowed_hosts=_parse_csv_tuple(
            source.get("MCP_ALLOWED_HOSTS", ""),
            DEFAULT_MCP_ALLOWED_HOSTS,
        ),
        mcp_allowed_origins=_parse_csv_tuple(
            source.get("MCP_ALLOWED_ORIGINS", ""),
            DEFAULT_MCP_ALLOWED_ORIGINS,
        ),
        mcp_forwarded_allow_ips=(
            source.get("MCP_FORWARDED_ALLOW_IPS", "").strip()
            or DEFAULT_MCP_FORWARDED_ALLOW_IPS
        ),
        metrics_auth_token=source.get("METRICS_AUTH_TOKEN", "").strip(),
    )
