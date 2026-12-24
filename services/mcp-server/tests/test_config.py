"""Testes unitários da configuração fail-closed do mcp-server."""

from __future__ import annotations

import pytest

from src.config import load_settings


def _valid_env() -> dict[str, str]:
    return {
        "AUTH_SERVICE_URL": "http://auth:8081",
        "CORE_SERVICE_URL": "http://core:8082",
        "SEARCH_SERVICE_URL": "http://search-service:8085",
    }


def test_load_settings_valid_defaults() -> None:
    settings = load_settings(_valid_env())
    assert settings.auth_service_url == "http://auth:8081"
    assert settings.core_service_url == "http://core:8082"
    assert settings.search_service_url == "http://search-service:8085"
    assert settings.port == 8086
    assert settings.app_env == "development"
    assert settings.mcp_rate_limit_rpm == 120
    assert "localhost:*" in settings.mcp_allowed_hosts
    assert "osknow-mcp-server:*" in settings.mcp_allowed_hosts
    assert "http://localhost:*" in settings.mcp_allowed_origins
    assert settings.mcp_forwarded_allow_ips != "*"
    assert "127.0.0.1" in settings.mcp_forwarded_allow_ips
    assert settings.metrics_auth_token == ""


def test_load_settings_custom_security_options() -> None:
    env = _valid_env()
    env.update(
        {
            "APP_ENV": "production",
            "MCP_RATE_LIMIT_RPM": "60",
            "MCP_ALLOWED_HOSTS": "mcp.example.com, mcp.example.com:*",
            "MCP_ALLOWED_ORIGINS": "https://app.example.com",
            "MCP_FORWARDED_ALLOW_IPS": "127.0.0.1,172.24.0.0/16",
            "METRICS_AUTH_TOKEN": "super-secret-metrics-token",
        }
    )
    settings = load_settings(env)
    assert settings.app_env == "production"
    assert settings.mcp_rate_limit_rpm == 60
    assert settings.mcp_allowed_hosts == ("mcp.example.com", "mcp.example.com:*")
    assert settings.mcp_allowed_origins == ("https://app.example.com",)
    assert settings.mcp_forwarded_allow_ips == "127.0.0.1,172.24.0.0/16"
    assert settings.metrics_auth_token == "super-secret-metrics-token"


@pytest.mark.parametrize(
    "missing_key",
    ["AUTH_SERVICE_URL", "CORE_SERVICE_URL", "SEARCH_SERVICE_URL"],
)
def test_load_settings_fail_closed_when_required_var_missing(missing_key: str) -> None:
    env = _valid_env()
    del env[missing_key]
    with pytest.raises(ValueError, match=missing_key):
        load_settings(env)


def test_load_settings_rejects_non_http_url() -> None:
    env = _valid_env()
    env["AUTH_SERVICE_URL"] = "ftp://auth:8081"
    with pytest.raises(ValueError, match="http://"):
        load_settings(env)
