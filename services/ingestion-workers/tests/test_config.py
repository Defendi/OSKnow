"""Testes unitários da configuração fail-closed."""

from __future__ import annotations

import pytest

from src.config import load_settings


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
