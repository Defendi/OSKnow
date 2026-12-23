"""Testes unitários da configuração fail-closed do search-service."""

from __future__ import annotations

import pytest

from src.config import load_settings


def test_load_settings_valid_defaults() -> None:
    settings = load_settings(
        {"DATABASE_URL": "postgres://osknow:pass@postgres:5432/osknow?sslmode=disable"}
    )
    assert settings.port == 8085
    assert settings.embedding_provider == "deterministic"
    assert settings.embedding_dimensions == 384
    assert settings.rrf_k == 60


def test_load_settings_fail_closed_without_database_url() -> None:
    with pytest.raises(ValueError, match="DATABASE_URL"):
        load_settings({})

    with pytest.raises(ValueError, match="DATABASE_URL"):
        load_settings({"DATABASE_URL": "   "})
