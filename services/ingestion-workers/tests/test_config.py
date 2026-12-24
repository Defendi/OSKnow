"""Testes unitários da configuração fail-closed."""

from __future__ import annotations

import pytest

from src.config import (
    DEFAULT_MAX_RECAPTURE_BYTES,
    DEV_WEBHOOK_SECRET_ENCRYPTION_KEY,
    load_settings,
)


def _valid_env() -> dict[str, str]:
    return {
        "DATABASE_URL": "postgres://osknow:pass@postgres:5432/osknow?sslmode=disable",
        "RABBITMQ_URL": "amqp://osknow:pass@rabbitmq:5672/",
        "INGESTION_QUEUE_NAME": "osknow.ingestion.jobs",
        "STORAGE_ROOT": "/var/lib/osknow/library",
    }


def test_load_settings_valid_defaults() -> None:
    settings = load_settings(_valid_env())

    assert settings.ingestion_queue_name == "osknow.ingestion.jobs"
    assert settings.ingestion_dlx_name == "osknow.ingestion.dlx"
    assert settings.ingestion_dlq_name == "osknow.ingestion.dlq"
    assert settings.max_job_retries == 3
    assert settings.prefetch_count == 1
    assert settings.health_port == 8084
    assert settings.pdf_ocr_enabled is False
    assert settings.app_env == "development"
    assert settings.webhook_secret_encryption_key == DEV_WEBHOOK_SECRET_ENCRYPTION_KEY
    assert settings.max_recapture_bytes == DEFAULT_MAX_RECAPTURE_BYTES


def test_load_settings_custom_max_recapture_bytes() -> None:
    env = _valid_env()
    env["MAX_RECAPTURE_BYTES"] = "1048576"
    settings = load_settings(env)
    assert settings.max_recapture_bytes == 1048576


def test_load_settings_production_enforces_webhook_encryption_key_fail_closed() -> None:
    # 1. Ausente em produção
    env_missing = {**_valid_env(), "APP_ENV": "production"}
    with pytest.raises(ValueError, match="WEBHOOK_SECRET_ENCRYPTION_KEY"):
        load_settings(env_missing)

    # 2. Curta (< 32 chars)
    env_short = {
        **_valid_env(),
        "APP_ENV": "production",
        "WEBHOOK_SECRET_ENCRYPTION_KEY": "short-key-1234567890",
    }
    with pytest.raises(ValueError, match="32"):
        load_settings(env_short)

    # 3. Constante de desenvolvimento
    env_dev_const = {
        **_valid_env(),
        "APP_ENV": "production",
        "WEBHOOK_SECRET_ENCRYPTION_KEY": DEV_WEBHOOK_SECRET_ENCRYPTION_KEY,
    }
    with pytest.raises(ValueError, match="desenvolvimento"):
        load_settings(env_dev_const)

    # 4. Igual a SESSION_SECRET
    shared = "a" * 40
    env_same_session = {
        **_valid_env(),
        "APP_ENV": "production",
        "SESSION_SECRET": shared,
        "WEBHOOK_SECRET_ENCRYPTION_KEY": shared,
    }
    with pytest.raises(ValueError, match="SESSION_SECRET"):
        load_settings(env_same_session)

    # 5. Chave forte e distinta -> aceita
    strong_key = "prod-webhook-key-" + ("x" * 32)
    env_ok = {
        **_valid_env(),
        "APP_ENV": "production",
        "SESSION_SECRET": "prod-session-secret-" + ("y" * 32),
        "WEBHOOK_SECRET_ENCRYPTION_KEY": strong_key,
    }
    settings = load_settings(env_ok)
    assert settings.app_env == "production"
    assert settings.webhook_secret_encryption_key == strong_key


@pytest.mark.parametrize("env_name", ["development", "test"])
def test_load_settings_dev_and_test_keep_fallback_key(env_name: str) -> None:
    env = {**_valid_env(), "APP_ENV": env_name}
    settings = load_settings(env)
    assert settings.webhook_secret_encryption_key == DEV_WEBHOOK_SECRET_ENCRYPTION_KEY


@pytest.mark.parametrize(
    ("raw_value", "expected"),
    [
        ("true", True),
        ("TRUE", True),
        ("1", True),
        ("false", False),
        ("0", False),
        ("", False),
    ],
)
def test_load_settings_pdf_ocr_enabled_flag(raw_value: str, expected: bool) -> None:
    env = _valid_env()
    env["PDF_OCR_ENABLED"] = raw_value

    settings = load_settings(env)

    assert settings.pdf_ocr_enabled is expected


@pytest.mark.parametrize(
    "missing_key",
    ["DATABASE_URL", "RABBITMQ_URL", "INGESTION_QUEUE_NAME", "STORAGE_ROOT"],
)
def test_load_settings_fail_closed_when_required_var_missing(missing_key: str) -> None:
    env = _valid_env()
    del env[missing_key]

    with pytest.raises(ValueError, match=missing_key):
        load_settings(env)


@pytest.mark.parametrize(
    "blank_key",
    ["DATABASE_URL", "RABBITMQ_URL", "INGESTION_QUEUE_NAME", "STORAGE_ROOT"],
)
def test_load_settings_fail_closed_when_required_var_blank(blank_key: str) -> None:
    env = _valid_env()
    env[blank_key] = "   "

    with pytest.raises(ValueError, match=blank_key):
        load_settings(env)
