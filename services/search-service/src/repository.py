"""Repositório PostgreSQL + pgvector com Zero Leakage estrito por workspace e cadernos."""

from __future__ import annotations

from datetime import datetime
from typing import Any, Protocol

import psycopg

from src.embeddings import EmbeddingProvider
from src.models import SearchHit, SearchMode, SearchRequest
from src.rrf import RankedCandidate, compute_rrf_scores
from src.sanitizer import is_valid_uuid, sanitize_fts_query


class WorkspaceAccessDeniedError(Exception):
    """Usuário não pertence ao workspace solicitado."""


class InvalidFilterError(ValueError):
    """Identificador ou filtro inválido informado na busca."""


class SearchRepository(Protocol):
    """Contrato de execução de busca autorizada."""

    def search(
        self,
        workspace_id: str,
        user_id: str,
        request: SearchRequest,
    ) -> tuple[list[SearchHit], int]: ...

    def ping(self) -> bool: ...


def _truncate_snippet(text: str, max_len: int = 240) -> str:
    cleaned = " ".join(text.split())
    if len(cleaned) <= max_len:
        return cleaned
    return cleaned[: max_len - 3].rstrip() + "..."


class PostgresSearchRepository:
    """Executa busca FTS, metadados, semântica (pgvector) e híbrida (RRF) com Zero Leakage."""

    def __init__(
        self,
        database_url: str,
        embedding_provider: EmbeddingProvider,
        rrf_k: int = 60,
    ) -> None:
        self._database_url = database_url
        self._embedding_provider = embedding_provider
        self._rrf_k = rrf_k

    def _connect(self) -> psycopg.Connection[tuple[Any, ...]]:
        return psycopg.connect(self._database_url, connect_timeout=5)

    def ping(self) -> bool:
        try:
            with (
                psycopg.connect(self._database_url, connect_timeout=2) as conn,
                conn.cursor() as cur,
            ):
                cur.execute("SELECT 1")
                cur.fetchone()
            return True
        except psycopg.Error:
            return False

    def search(
        self,
        workspace_id: str,
        user_id: str,
        request: SearchRequest,
    ) -> tuple[list[SearchHit], int]:
        if not is_valid_uuid(workspace_id) or not is_valid_uuid(user_id):
            raise InvalidFilterError("workspace_id ou user_id inválido")

        if request.collection_id and not is_valid_uuid(request.collection_id):
            raise InvalidFilterError("collection_id inválido")
        if request.notebook_id and not is_valid_uuid(request.notebook_id):
            raise InvalidFilterError("notebook_id inválido")

        sanitized_query = sanitize_fts_query(request.query)
        effective_mode = request.mode
        if not sanitized_query and effective_mode != SearchMode.METADATA:
            effective_mode = SearchMode.METADATA

        with self._connect() as conn, conn.cursor() as cur:
            if not self._is_workspace_member(cur, workspace_id, user_id):
                raise WorkspaceAccessDeniedError("Usuário não é membro do workspace")

            authorized_notebooks = self._resolve_authorized_notebooks(
                cur,
                workspace_id=workspace_id,
                collection_id=request.collection_id,
                notebook_id=request.notebook_id,
            )
            if not authorized_notebooks:
                return [], 0

            if effective_mode == SearchMode.METADATA:
                return self._search_metadata(cur, workspace_id, authorized_notebooks, request)
            if effective_mode == SearchMode.TEXTUAL:
                return self._search_textual(
                    cur, workspace_id, authorized_notebooks, sanitized_query, request
                )
            if effective_mode == SearchMode.SEMANTIC:
                return self._search_semantic(
                    cur, workspace_id, authorized_notebooks, sanitized_query, request
                )
            return self._search_hybrid_rrf(
                cur, workspace_id, authorized_notebooks, sanitized_query, request
            )

    @staticmethod
    def _is_workspace_member(
        cur: psycopg.Cursor[tuple[Any, ...]],
        workspace_id: str,
        user_id: str,
    ) -> bool:
        cur.execute(
            """
            SELECT 1
            FROM workspace_members
            WHERE workspace_id = %s::uuid AND user_id = %s::uuid
            """,
            (workspace_id, user_id),
        )
        return cur.fetchone() is not None

    @staticmethod
    def _resolve_authorized_notebooks(
        cur: psycopg.Cursor[tuple[Any, ...]],
        workspace_id: str,
        collection_id: str | None,
        notebook_id: str | None,
    ) -> list[str]:
        clauses = ["workspace_id = %s::uuid"]
        params: list[Any] = [workspace_id]
        if collection_id:
            clauses.append("collection_id = %s::uuid")
            params.append(collection_id)
        if notebook_id:
            clauses.append("id = %s::uuid")
            params.append(notebook_id)

        sql = f"SELECT id::text FROM notebooks WHERE {' AND '.join(clauses)}"
        cur.execute(sql, tuple(params))
        return [str(row[0]) for row in cur.fetchall()]

    @staticmethod
    def _build_metadata_filters(
        workspace_id: str,
        authorized_notebooks: list[str],
        request: SearchRequest,
    ) -> tuple[str, list[Any]]:
        clauses = [
            "d.workspace_id = %s::uuid",
            "d.notebook_id = ANY(%s::uuid[])",
            "d.deleted_at IS NULL",
        ]
        params: list[Any] = [workspace_id, authorized_notebooks]

        if request.origin and request.origin.strip():
            clauses.append("d.origin = %s")
            params.append(request.origin.strip())

        if request.category and request.category.strip():
            clauses.append("%s = ANY(d.categories)")
            params.append(request.category.strip())

        if request.tag and request.tag.strip():
            clauses.append(
                """
                EXISTS (
                    SELECT 1
                    FROM document_tags dt
                    JOIN tags t ON t.id = dt.tag_id AND t.workspace_id = dt.workspace_id
                    WHERE dt.workspace_id = d.workspace_id
                      AND dt.document_id = d.id
                      AND LOWER(t.name) = LOWER(%s)
                )
                """
            )
            params.append(request.tag.strip())

        if request.date_from is not None:
            clauses.append("d.updated_at >= %s")
            params.append(request.date_from)

        if request.date_to is not None:
            clauses.append("d.updated_at <= %s")
            params.append(request.date_to)

        return " AND ".join(clauses), params

    def _search_metadata(
        self,
        cur: psycopg.Cursor[tuple[Any, ...]],
        workspace_id: str,
        authorized_notebooks: list[str],
        request: SearchRequest,
    ) -> tuple[list[SearchHit], int]:
        where_sql, params = self._build_metadata_filters(
            workspace_id, authorized_notebooks, request
        )
        cur.execute(
            f"SELECT COUNT(*) FROM documents d WHERE {where_sql}",
            tuple(params),
        )
        count_row = cur.fetchone()
        total = int(count_row[0]) if count_row else 0
        if total == 0:
            return [], 0

        cur.execute(
            f"""
            SELECT
                d.id::text,
                d.workspace_id::text,
                d.notebook_id::text,
                d.title,
                d.origin,
                d.current_version,
                COALESCE(dv.content, ''),
                d.updated_at
            FROM documents d
            LEFT JOIN document_versions dv
              ON dv.document_id = d.id
             AND dv.workspace_id = d.workspace_id
             AND dv.version_number = d.current_version
            WHERE {where_sql}
            ORDER BY d.updated_at DESC, d.id ASC
            LIMIT %s OFFSET %s
            """,
            (*params, request.limit, request.offset),
        )
        rows = cur.fetchall()
        tags_map = self._fetch_tags_map(cur, workspace_id, [str(r[0]) for r in rows])

        hits = [
            SearchHit(
                document_id=str(row[0]),
                workspace_id=str(row[1]),
                notebook_id=str(row[2]),
                title=str(row[3]),
                origin=str(row[4]),
                current_version=int(row[5]),
                score=1.0,
                snippet=_truncate_snippet(str(row[6])),
                tags=tags_map.get(str(row[0]), []),
                updated_at=row[7] if isinstance(row[7], datetime) else datetime.now(),
            )
            for row in rows
        ]
        return hits, total

    def _search_textual(
        self,
        cur: psycopg.Cursor[tuple[Any, ...]],
        workspace_id: str,
        authorized_notebooks: list[str],
        sanitized_query: str,
        request: SearchRequest,
    ) -> tuple[list[SearchHit], int]:
        where_sql, params = self._build_metadata_filters(
            workspace_id, authorized_notebooks, request
        )
        tsvector_expr = (
            "COALESCE(d.search_vector, to_tsvector('portuguese', "
            "COALESCE(d.title, '') || ' ' || COALESCE(dv.content, '')))"
        )
        sql = f"""
            WITH q AS (SELECT websearch_to_tsquery('portuguese', %s) AS tsq)
            SELECT
                d.id::text,
                d.workspace_id::text,
                d.notebook_id::text,
                d.title,
                d.origin,
                d.current_version,
                ts_rank_cd({tsvector_expr}, q.tsq) AS rank_score,
                ts_headline(
                    'portuguese',
                    COALESCE(dv.content, d.title),
                    q.tsq,
                    'MaxWords=35, MinWords=10, ShortWord=3, HighlightAll=false'
                ) AS snippet,
                d.updated_at,
                COUNT(*) OVER() AS total_count
            FROM documents d
            LEFT JOIN document_versions dv
              ON dv.document_id = d.id
             AND dv.workspace_id = d.workspace_id
             AND dv.version_number = d.current_version
            CROSS JOIN q
            WHERE {where_sql}
              AND {tsvector_expr} @@ q.tsq
            ORDER BY rank_score DESC, d.updated_at DESC
            LIMIT %s OFFSET %s
        """
        cur.execute(sql, (sanitized_query, *params, request.limit, request.offset))
        rows = cur.fetchall()
        if not rows:
            return [], 0

        total = int(rows[0][9])
        tags_map = self._fetch_tags_map(cur, workspace_id, [str(r[0]) for r in rows])
        hits = [
            SearchHit(
                document_id=str(row[0]),
                workspace_id=str(row[1]),
                notebook_id=str(row[2]),
                title=str(row[3]),
                origin=str(row[4]),
                current_version=int(row[5]),
                score=float(row[6]),
                fts_rank=idx,
                snippet=_truncate_snippet(str(row[7])),
                tags=tags_map.get(str(row[0]), []),
                updated_at=row[8],
            )
            for idx, row in enumerate(rows, start=request.offset + 1)
        ]
        return hits, total

    def _search_semantic(
        self,
        cur: psycopg.Cursor[tuple[Any, ...]],
        workspace_id: str,
        authorized_notebooks: list[str],
        sanitized_query: str,
        request: SearchRequest,
    ) -> tuple[list[SearchHit], int]:
        query_vector = self._embedding_provider.embed([sanitized_query])[0]
        vec_literal = "[" + ",".join(f"{v:.8f}" for v in query_vector) + "]"

        where_sql, params = self._build_metadata_filters(
            workspace_id, authorized_notebooks, request
        )
        sql = f"""
            WITH best_chunks AS (
                SELECT DISTINCT ON (dc.document_id)
                    dc.document_id,
                    dc.content AS chunk_content,
                    (1.0 - (dc.embedding <=> %s::vector)) AS sim_score
                FROM document_chunks dc
                JOIN documents d
                  ON d.id = dc.document_id
                 AND d.workspace_id = dc.workspace_id
                WHERE {where_sql}
                  AND dc.version_number = d.current_version
                  AND (1.0 - (dc.embedding <=> %s::vector)) > 0.01
                ORDER BY dc.document_id, (dc.embedding <=> %s::vector) ASC
            )
            SELECT
                d.id::text,
                d.workspace_id::text,
                d.notebook_id::text,
                d.title,
                d.origin,
                d.current_version,
                bc.sim_score,
                bc.chunk_content,
                d.updated_at,
                COUNT(*) OVER() AS total_count
            FROM best_chunks bc
            JOIN documents d
              ON d.id = bc.document_id
             AND d.workspace_id = %s::uuid
            ORDER BY bc.sim_score DESC, d.updated_at DESC
            LIMIT %s OFFSET %s
        """
        cur.execute(
            sql,
            (
                vec_literal,
                *params,
                vec_literal,
                vec_literal,
                workspace_id,
                request.limit,
                request.offset,
            ),
        )
        rows = cur.fetchall()
        if not rows:
            return [], 0

        total = int(rows[0][9])
        tags_map = self._fetch_tags_map(cur, workspace_id, [str(r[0]) for r in rows])
        hits = [
            SearchHit(
                document_id=str(row[0]),
                workspace_id=str(row[1]),
                notebook_id=str(row[2]),
                title=str(row[3]),
                origin=str(row[4]),
                current_version=int(row[5]),
                score=float(row[6]),
                semantic_rank=idx,
                snippet=_truncate_snippet(str(row[7])),
                tags=tags_map.get(str(row[0]), []),
                updated_at=row[8],
            )
            for idx, row in enumerate(rows, start=request.offset + 1)
        ]
        return hits, total

    def _search_hybrid_rrf(
        self,
        cur: psycopg.Cursor[tuple[Any, ...]],
        workspace_id: str,
        authorized_notebooks: list[str],
        sanitized_query: str,
        request: SearchRequest,
    ) -> tuple[list[SearchHit], int]:
        branch_limit = max(50, request.offset + request.limit)
        branch_req = request.model_copy(update={"limit": branch_limit, "offset": 0})

        fts_hits, _ = self._search_textual(
            cur, workspace_id, authorized_notebooks, sanitized_query, branch_req
        )
        semantic_hits, _ = self._search_semantic(
            cur, workspace_id, authorized_notebooks, sanitized_query, branch_req
        )

        fts_candidates = [
            RankedCandidate(document_id=hit.document_id, rank=idx)
            for idx, hit in enumerate(fts_hits, start=1)
        ]
        semantic_candidates = [
            RankedCandidate(document_id=hit.document_id, rank=idx)
            for idx, hit in enumerate(semantic_hits, start=1)
        ]

        fused = compute_rrf_scores(fts_candidates, semantic_candidates, k=self._rrf_k)
        total = len(fused)
        if total == 0:
            return [], 0

        hit_by_id: dict[str, SearchHit] = {hit.document_id: hit for hit in semantic_hits}
        for hit in fts_hits:
            hit_by_id[hit.document_id] = hit

        sliced = fused[request.offset : request.offset + request.limit]
        results: list[SearchHit] = []
        for entry in sliced:
            base = hit_by_id[entry.document_id]
            results.append(
                base.model_copy(
                    update={
                        "score": round(entry.score, 6),
                        "fts_rank": entry.fts_rank,
                        "semantic_rank": entry.semantic_rank,
                    }
                )
            )
        return results, total

    @staticmethod
    def _fetch_tags_map(
        cur: psycopg.Cursor[tuple[Any, ...]],
        workspace_id: str,
        document_ids: list[str],
    ) -> dict[str, list[str]]:
        if not document_ids:
            return {}
        cur.execute(
            """
            SELECT dt.document_id::text, t.name
            FROM document_tags dt
            JOIN tags t ON t.id = dt.tag_id AND t.workspace_id = dt.workspace_id
            WHERE dt.workspace_id = %s::uuid
              AND dt.document_id = ANY(%s::uuid[])
            ORDER BY t.name ASC
            """,
            (workspace_id, document_ids),
        )
        mapping: dict[str, list[str]] = {}
        for doc_id, tag_name in cur.fetchall():
            mapping.setdefault(str(doc_id), []).append(str(tag_name))
        return mapping
