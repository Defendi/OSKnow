"""Processador de ingestão que lê originais, executa parsers e grava na Library."""

from __future__ import annotations

import logging
import re
from pathlib import Path

from src.indexing.embeddings import EmbeddingTransientError
from src.indexing.service import IndexingService
from src.models import ExtractedDocument, IngestionJobMessage, PermanentParseError
from src.parsers import parse_document
from src.repository import ImportJobRepository, sanitize_error_message

logger = logging.getLogger(__name__)
_SLUG_RE = re.compile(r"[^a-zA-Z0-9_-]+")


def _safe_slug(text: str, fallback: str) -> str:
    slug = _SLUG_RE.sub("_", text.strip()).strip("_")
    return slug[:80] if slug else fallback


def _resolve_within(root: Path, relative_path: str) -> Path:
    candidate = (root / relative_path).resolve()
    if not candidate.is_relative_to(root):
        raise PermanentParseError("Caminho de arquivo inválido fora do STORAGE_ROOT")
    return candidate


class DocumentIngestionProcessor:
    """Orquestra leitura segura da Library, parsing por formato e persistência."""

    def __init__(
        self,
        storage_root: str,
        repository: ImportJobRepository,
        indexing_service: IndexingService | None = None,
    ) -> None:
        self._storage_root = Path(storage_root).resolve()
        self._repository = repository
        self._indexing_service = indexing_service

    def process(self, message: IngestionJobMessage) -> None:
        """Processa um job de importação preservando o original e gravando em processed/."""
        source_path = _resolve_within(self._storage_root, message.storage_key)
        if not source_path.is_file():
            raise PermanentParseError("Arquivo original não encontrado na Library")

        raw_bytes = source_path.read_bytes()
        extracted_docs = parse_document(raw_bytes, message.filename, message.extension)

        processed_dir = _resolve_within(
            self._storage_root,
            f"{message.workspace_id}/processed/{message.job_id}",
        )
        processed_dir.mkdir(parents=True, exist_ok=True)
        self._write_processed_artifacts(processed_dir, extracted_docs)

        doc_ids = self._repository.persist_extracted_documents(message, extracted_docs)
        logger.info(
            "documents_persisted_from_job",
            extra={
                "job_id": message.job_id,
                "batch_id": message.batch_id,
                "extracted_count": len(extracted_docs),
                "document_ids": doc_ids,
            },
        )

        if self._indexing_service is not None:
            for doc_id, doc in zip(doc_ids, extracted_docs, strict=False):
                try:
                    self._indexing_service.index_document(
                        workspace_id=message.workspace_id,
                        document_id=doc_id,
                        version_number=None,
                        title=doc.title,
                        content=doc.content,
                    )
                except EmbeddingTransientError as exc:
                    logger.warning(
                        "post_ingestion_indexing_deferred",
                        extra={
                            "job_id": message.job_id,
                            "document_id": doc_id,
                            "error": sanitize_error_message(str(exc)),
                        },
                    )

    @staticmethod
    def _write_processed_artifacts(
        processed_dir: Path,
        extracted_docs: list[ExtractedDocument],
    ) -> None:
        attachments_dir = processed_dir / "attachments"
        for idx, doc in enumerate(extracted_docs, start=1):
            slug = _safe_slug(doc.title, f"document_{idx}")
            md_path = _resolve_within(processed_dir, f"{idx:03d}_{slug}.md")
            md_path.write_text(doc.content, encoding="utf-8")

            if doc.attachments:
                attachments_dir.mkdir(parents=True, exist_ok=True)
                for att_idx, attachment in enumerate(doc.attachments, start=1):
                    safe_name = Path(attachment.filename).name
                    if not safe_name or safe_name in (".", ".."):
                        safe_name = f"attachment_{idx}_{att_idx}.bin"
                    att_path = _resolve_within(
                        attachments_dir, f"{idx:03d}_{att_idx:02d}_{safe_name}"
                    )
                    att_path.write_bytes(attachment.data)
