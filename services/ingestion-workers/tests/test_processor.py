"""Testes do processador de documentos na Library (preservação de originais e processed/)."""

from __future__ import annotations

import base64
from pathlib import Path

import pytest

from src.models import ExtractedDocument, IngestionJobMessage, PermanentParseError
from src.processor import DocumentIngestionProcessor


class _CapturingRepo:
    def __init__(self) -> None:
        self.persisted: list[tuple[IngestionJobMessage, list[ExtractedDocument]]] = []

    def acquire_job_for_processing(self, job_id: str) -> tuple[bool, int]:
        return True, 1

    def mark_job_completed(self, job_id: str, batch_id: str) -> None:
        pass

    def mark_job_retry_pending(self, job_id: str, error_message: str) -> None:
        pass

    def mark_job_failed(self, job_id: str, batch_id: str, error_message: str) -> None:
        pass

    def persist_extracted_documents(
        self,
        message: IngestionJobMessage,
        documents: list[ExtractedDocument],
    ) -> list[str]:
        self.persisted.append((message, documents))
        return [f"doc-{i}" for i in range(1, len(documents) + 1)]

    def get_document_version_for_indexing(
        self,
        workspace_id: str,
        document_id: str,
        version_number: int | None = None,
        version_id: str | None = None,
    ) -> tuple[str, int, str, str] | None:
        return None

    def save_document_index(
        self,
        workspace_id: str,
        document_id: str,
        version_id: str,
        version_number: int,
        title: str,
        content: str,
        model_id: str,
        dimensions: int,
        chunks_with_vectors: list[tuple[int, str, list[float]]],
    ) -> None:
        pass

    def ping(self) -> bool:
        return True


def test_processor_preserves_original_and_writes_processed_artifacts(tmp_path: Path) -> None:
    storage_root = tmp_path / "library"
    originals_dir = storage_root / "ws-1" / "originals"
    originals_dir.mkdir(parents=True)

    img_b64 = base64.b64encode(b"img-bytes").decode("ascii")
    enex_bytes = f"""<?xml version="1.0" encoding="UTF-8"?>
    <en-export>
      <note>
        <title>Nota Processada</title>
        <content><![CDATA[<en-note><p>Corpo da nota</p></en-note>]]></content>
        <tag>etapa2</tag>
        <resource>
          <data encoding="base64">{img_b64}</data>
          <mime>image/png</mime>
          <resource-attributes><file-name>anexo.png</file-name></resource-attributes>
        </resource>
      </note>
    </en-export>
    """.encode()

    original_file = originals_dir / "abc123"
    original_file.write_bytes(enex_bytes)

    repo = _CapturingRepo()
    processor = DocumentIngestionProcessor(str(storage_root), repo)
    msg = IngestionJobMessage(
        job_id="job-99",
        batch_id="batch-1",
        workspace_id="ws-1",
        notebook_id="nb-1",
        user_id="usr-1",
        filename="caderno.enex",
        content_type="application/xml",
        extension=".enex",
        size_bytes=len(enex_bytes),
        sha256="a" * 64,
        storage_key="ws-1/originals/abc123",
        correlation_id="corr-1",
    )

    processor.process(msg)

    assert original_file.read_bytes() == enex_bytes
    processed_dir = storage_root / "ws-1" / "processed" / "job-99"
    md_files = list(processed_dir.glob("*.md"))
    assert len(md_files) == 1
    assert "Corpo da nota" in md_files[0].read_text(encoding="utf-8")

    att_files = list((processed_dir / "attachments").glob("*"))
    assert len(att_files) == 1
    assert att_files[0].read_bytes() == b"img-bytes"
    assert len(repo.persisted) == 1


def test_processor_rejects_path_traversal(tmp_path: Path) -> None:
    storage_root = tmp_path / "library"
    storage_root.mkdir(parents=True)
    repo = _CapturingRepo()
    processor = DocumentIngestionProcessor(str(storage_root), repo)

    msg = IngestionJobMessage(
        job_id="job-evil",
        batch_id="batch-1",
        workspace_id="ws-1",
        notebook_id="nb-1",
        user_id="usr-1",
        filename="passwd.txt",
        extension=".txt",
        size_bytes=10,
        sha256="a" * 64,
        storage_key="../../etc/passwd",
        correlation_id="corr-evil",
    )

    with pytest.raises(PermanentParseError, match="STORAGE_ROOT"):
        processor.process(msg)
