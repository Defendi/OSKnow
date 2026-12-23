"""Fusão de rankings por Reciprocal Rank Fusion (RRF)."""

from __future__ import annotations

from dataclasses import dataclass


@dataclass(frozen=True)
class RankedCandidate:
    """Candidato ranqueado retornado por um ramo de busca (FTS ou vetorial)."""

    document_id: str
    rank: int


@dataclass(frozen=True)
class FusedResult:
    """Resultado consolidado após fusão RRF."""

    document_id: str
    score: float
    fts_rank: int | None
    semantic_rank: int | None


def compute_rrf_scores(
    fts_candidates: list[RankedCandidate],
    semantic_candidates: list[RankedCandidate],
    k: int = 60,
) -> list[FusedResult]:
    """Combina rankings FTS e vetorial usando Reciprocal Rank Fusion: sum(1 / (k + rank))."""
    if k <= 0:
        raise ValueError("k deve ser positivo")

    fts_ranks: dict[str, int] = {c.document_id: c.rank for c in fts_candidates}
    semantic_ranks: dict[str, int] = {c.document_id: c.rank for c in semantic_candidates}

    all_doc_ids = set(fts_ranks) | set(semantic_ranks)
    fused: list[FusedResult] = []
    for doc_id in all_doc_ids:
        f_rank = fts_ranks.get(doc_id)
        s_rank = semantic_ranks.get(doc_id)
        score = 0.0
        if f_rank is not None:
            score += 1.0 / (k + f_rank)
        if s_rank is not None:
            score += 1.0 / (k + s_rank)
        fused.append(
            FusedResult(
                document_id=doc_id,
                score=score,
                fts_rank=f_rank,
                semantic_rank=s_rank,
            )
        )

    fused.sort(
        key=lambda item: (
            -item.score,
            item.fts_rank if item.fts_rank is not None else 10**9,
            item.semantic_rank if item.semantic_rank is not None else 10**9,
            item.document_id,
        )
    )
    return fused
