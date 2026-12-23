"""Serviço de indexação FTS (tsvector) + vetorial (pgvector) de documentos."""

from __future__ import annotations

import logging

from src.indexing.chunker import chunk_text
from src.indexing.embeddings import EmbeddingProvider
from src.repository import ImportJobRepository

logger = logging.getLogger(__name__)


class IndexingService:
    """Orquestra chunking, geração de embeddings e persistência no PostgreSQL."""

    def __init__(
        self,
        repository: ImportJobRepository,
        embedding_provider: EmbeddingProvider,
        chunk_size_chars: int = 1000,
        chunk_overlap_chars: int = 150,
    ) -> None:
        self._repository = repository
        self._embedding_provider = embedding_provider
        self._chunk_size_chars = chunk_size_chars
        self._chunk_overlap_chars = chunk_overlap_chars

    def index_document(
        self,
        workspace_id: str,
        document_id: str,
        version_number: int | None = None,
        title: str = "",
        content: str = "",
        version_id: str | None = None,
    ) -> bool:
        """Indexa uma versão de documento atualizando search_vector e document_chunks."""
        resolved = self._repository.get_document_version_for_indexing(
            workspace_id=workspace_id,
            document_id=document_id,
            version_number=version_number,
            version_id=version_id,
        )
        if resolved is None:
            logger.info(
                "indexing_skipped_version_not_found",
                extra={
                    "workspace_id": workspace_id,
                    "document_id": document_id,
                    "version_number": version_number,
                },
            )
            return False

        resolved_version_id, resolved_version_number, db_title, db_content = resolved
        effective_title = title.strip() or db_title
        effective_content = content if content.strip() else db_content

        combined_text = f"{effective_title}\n\n{effective_content}".strip()
        chunks = chunk_text(
            combined_text,
            max_chars=self._chunk_size_chars,
            overlap_chars=self._chunk_overlap_chars,
        )

        vectors: list[list[float]] = []
        if chunks:
            vectors = self._embedding_provider.embed([chunk.content for chunk in chunks])

        chunks_with_vectors = [
            (chunk.chunk_index, chunk.content, vector)
            for chunk, vector in zip(chunks, vectors, strict=True)
        ]

        self._repository.save_document_index(
            workspace_id=workspace_id,
            document_id=document_id,
            version_id=resolved_version_id,
            version_number=resolved_version_number,
            title=effective_title,
            content=effective_content,
            model_id=self._embedding_provider.model_id,
            dimensions=self._embedding_provider.dimensions,
            chunks_with_vectors=chunks_with_vectors,
        )

        logger.info(
            "document_indexed",
            extra={
                "workspace_id": workspace_id,
                "document_id": document_id,
                "version_id": resolved_version_id,
                "version_number": resolved_version_number,
                "model_id": self._embedding_provider.model_id,
                "chunks_count": len(chunks_with_vectors),
            },
        )
        return True
