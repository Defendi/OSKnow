"""Testes unitários de sanitização de queries e cálculo RRF."""

from __future__ import annotations

import math

from src.rrf import RankedCandidate, compute_rrf_scores
from src.sanitizer import is_valid_uuid, sanitize_fts_query


def test_sanitize_fts_query_strips_unsafe_operators_and_control_chars() -> None:
    raw = "  arquitetura & pgvector | !DROP TABLE; ('teste')* \x00\n  "
    sanitized = sanitize_fts_query(raw)
    assert "&" not in sanitized
    assert "|" not in sanitized
    assert "!" not in sanitized
    assert ";" not in sanitized
    assert "'" not in sanitized
    assert sanitized == "arquitetura pgvector DROP TABLE teste"


def test_is_valid_uuid() -> None:
    assert is_valid_uuid("11111111-1111-1111-1111-111111111111")
    assert not is_valid_uuid("not-a-uuid")
    assert not is_valid_uuid("")


def test_compute_rrf_scores_ranks_intersection_highest() -> None:
    fts = [
        RankedCandidate(document_id="doc-a", rank=1),
        RankedCandidate(document_id="doc-b", rank=2),
    ]
    semantic = [
        RankedCandidate(document_id="doc-b", rank=1),
        RankedCandidate(document_id="doc-c", rank=2),
    ]

    fused = compute_rrf_scores(fts, semantic, k=60)
    assert [item.document_id for item in fused] == ["doc-b", "doc-a", "doc-c"]
    assert math.isclose(fused[0].score, (1.0 / 62) + (1.0 / 61), rel_tol=1e-9)
    assert fused[0].fts_rank == 2
    assert fused[0].semantic_rank == 1
