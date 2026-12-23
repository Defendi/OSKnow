"""Testes de integração contra PostgreSQL + pgvector (Zero Leakage, RRF e latência)."""

from __future__ import annotations

import os
import time
import uuid

import psycopg
import pytest

from src.embeddings import DeterministicHashEmbeddingProvider
from src.models import SearchMode, SearchRequest
from src.repository import PostgresSearchRepository, WorkspaceAccessDeniedError

PG_TEST_URL = os.environ.get(
    "SEARCH_TEST_DATABASE_URL",
    "postgres://osknow:osknow_dev_password@localhost:5433/osknow?sslmode=disable",
)


def _postgres_available() -> bool:
    try:
        with psycopg.connect(PG_TEST_URL, connect_timeout=2) as conn, conn.cursor() as cur:
            cur.execute("SELECT 1")
            return True
    except psycopg.Error:
        return False


@pytest.mark.skipif(
    not _postgres_available(),
    reason="PostgreSQL local indisponível para teste de integração",
)
def test_postgres_hybrid_search_rrf_and_zero_leakage() -> None:
    provider = DeterministicHashEmbeddingProvider()
    repo = PostgresSearchRepository(PG_TEST_URL, provider, rrf_k=60)

    user_a = str(uuid.uuid4())
    user_b = str(uuid.uuid4())
    ws_a = str(uuid.uuid4())
    ws_b = str(uuid.uuid4())
    col_a = str(uuid.uuid4())
    col_b = str(uuid.uuid4())
    nb_a = str(uuid.uuid4())
    nb_b = str(uuid.uuid4())
    doc_a = str(uuid.uuid4())
    doc_b = str(uuid.uuid4())
    ver_a = str(uuid.uuid4())
    ver_b = str(uuid.uuid4())

    try:
        with psycopg.connect(PG_TEST_URL) as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute(
                "INSERT INTO users (id, email, name) VALUES (%s, %s, 'User A'), (%s, %s, 'User B')",
                (user_a, f"{user_a}@example.com", user_b, f"{user_b}@example.com"),
            )
            cur.execute(
                """
                INSERT INTO workspaces (id, name, slug, owner_user_id)
                VALUES (%s, 'WS A', %s, %s), (%s, 'WS B', %s, %s)
                """,
                (ws_a, f"ws-{ws_a[:8]}", user_a, ws_b, f"ws-{ws_b[:8]}", user_b),
            )
            cur.execute(
                """
                INSERT INTO workspace_members (workspace_id, user_id, role)
                VALUES (%s, %s, 'Administrador'), (%s, %s, 'Administrador')
                """,
                (ws_a, user_a, ws_b, user_b),
            )
            cur.execute(
                """
                INSERT INTO collections (id, workspace_id, name, created_by_user_id)
                VALUES (%s, %s, 'Col A', %s), (%s, %s, 'Col B', %s)
                """,
                (col_a, ws_a, user_a, col_b, ws_b, user_b),
            )
            cur.execute(
                """
                INSERT INTO notebooks (id, workspace_id, collection_id, name, created_by_user_id)
                VALUES (%s, %s, %s, 'NB A', %s), (%s, %s, %s, 'NB B', %s)
                """,
                (nb_a, ws_a, col_a, user_a, nb_b, ws_b, col_b, user_b),
            )
            cur.execute(
                """
                INSERT INTO documents (id, workspace_id, notebook_id, title, origin, author_user_id)
                VALUES
                    (%s, %s, %s, 'Manual Arquitetura Hibrida', 'manual', %s),
                    (%s, %s, %s, 'Segredo Confidencial Tenant B', 'manual', %s)
                """,
                (doc_a, ws_a, nb_a, user_a, doc_b, ws_b, nb_b, user_b),
            )
            content_a = "Motor de busca hibrida com PostgreSQL FTS e pgvector RRF."
            content_b = "Segredo Confidencial Tenant B com palavra chave exclusiva xyzsecret999."
            cur.execute(
                """
                INSERT INTO document_versions (
                    id, workspace_id, document_id, version_number, title, content, author_user_id
                )
                VALUES
                    (%s, %s, %s, 1, 'Manual Arquitetura Hibrida', %s, %s),
                    (%s, %s, %s, 1, 'Segredo Confidencial Tenant B', %s, %s)
                """,
                (ver_a, ws_a, doc_a, content_a, user_a, ver_b, ws_b, doc_b, content_b, user_b),
            )
            cur.execute(
                """
                UPDATE documents
                SET search_vector = to_tsvector('portuguese', title || ' ' || %s)
                WHERE id = %s
                """,
                (content_a, doc_a),
            )
            cur.execute(
                """
                UPDATE documents
                SET search_vector = to_tsvector('portuguese', title || ' ' || %s)
                WHERE id = %s
                """,
                (content_b, doc_b),
            )
            vec_a = "[" + ",".join(f"{v:.8f}" for v in provider.embed([content_a])[0]) + "]"
            vec_b = "[" + ",".join(f"{v:.8f}" for v in provider.embed([content_b])[0]) + "]"
            cur.execute(
                """
                INSERT INTO document_chunks (
                    workspace_id, document_id, version_id, version_number,
                    model_id, dimensions, chunk_index, content, embedding
                )
                VALUES
                    (%s, %s, %s, 1, 'osknow-hash-v1', 384, 0, %s, %s::vector),
                    (%s, %s, %s, 1, 'osknow-hash-v1', 384, 0, %s, %s::vector)
                """,
                (ws_a, doc_a, ver_a, content_a, vec_a, ws_b, doc_b, ver_b, content_b, vec_b),
            )

        started = time.perf_counter()
        hits, total = repo.search(
            ws_a,
            user_a,
            SearchRequest(query="busca hibrida pgvector", mode=SearchMode.HYBRID),
        )
        elapsed_ms = (time.perf_counter() - started) * 1000.0
        assert total == 1
        assert hits[0].document_id == doc_a
        assert hits[0].fts_rank == 1
        assert hits[0].semantic_rank == 1
        assert elapsed_ms < 1000.0

        # Zero Leakage 1: User A buscando termo exclusivo do Tenant B no WS A -> nenhum doc de B
        leak_hits, _leak_total = repo.search(
            ws_a,
            user_a,
            SearchRequest(query="xyzsecret999", mode=SearchMode.HYBRID),
        )
        assert all(hit.document_id != doc_b and hit.workspace_id == ws_a for hit in leak_hits)

        fts_leak_hits, fts_leak_total = repo.search(
            ws_a,
            user_a,
            SearchRequest(query="xyzsecret999", mode=SearchMode.TEXTUAL),
        )
        assert fts_leak_total == 0
        assert fts_leak_hits == []

        # Zero Leakage 2: User A tentando buscar diretamente no WS B -> WorkspaceAccessDeniedError
        with pytest.raises(WorkspaceAccessDeniedError):
            repo.search(
                ws_b,
                user_a,
                SearchRequest(query="xyzsecret999", mode=SearchMode.HYBRID),
            )

        # Zero Leakage 3: User A passando notebook_id do WS B como filtro no WS A -> 0 resultados
        cross_hits, cross_total = repo.search(
            ws_a,
            user_a,
            SearchRequest(query="", mode=SearchMode.METADATA, notebook_id=nb_b),
        )
        assert cross_total == 0
        assert cross_hits == []
    finally:
        with psycopg.connect(PG_TEST_URL) as conn, conn.transaction(), conn.cursor() as cur:
            cur.execute("DELETE FROM document_chunks WHERE workspace_id IN (%s, %s)", (ws_a, ws_b))
            cur.execute(
                "UPDATE documents SET deleted_at = now() WHERE workspace_id IN (%s, %s)",
                (ws_a, ws_b),
            )
