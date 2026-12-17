"""Parser seguro para arquivos Evernote .enex com proteção anti-XXE."""

from __future__ import annotations

import base64
import binascii
import mimetypes
from datetime import UTC, datetime
from pathlib import Path
from xml.etree.ElementTree import Element, ParseError

from defusedxml import ElementTree as DefusedET
from defusedxml.common import DefusedXmlException

from src.models import ExtractedAttachment, ExtractedDocument, PermanentParseError
from src.parsers.html_utils import html_to_clean_markdown

MAX_ATTACHMENT_BYTES = 25 * 1024 * 1024
MAX_TOTAL_ATTACHMENTS_BYTES = 50 * 1024 * 1024


def _parse_evernote_timestamp(raw_value: str | None) -> datetime | None:
    if not raw_value:
        return None
    cleaned = raw_value.strip()
    if not cleaned:
        return None
    for fmt in ("%Y%m%dT%H%M%SZ", "%Y-%m-%dT%H:%M:%SZ"):
        try:
            return datetime.strptime(cleaned, fmt).replace(tzinfo=UTC)
        except ValueError:
            continue
    return None


def _sanitize_attachment_filename(raw_name: str, mime_type: str, index: int) -> str:
    base_name = Path(raw_name.strip()).name if raw_name.strip() else ""
    if not base_name or base_name in (".", ".."):
        ext = mimetypes.guess_extension(mime_type.split(";")[0].strip()) or ".bin"
        return f"attachment_{index}{ext}"
    return base_name.replace("/", "_").replace("\\", "_")


def _extract_note_content(raw_content: str) -> str:
    text = raw_content.strip()
    if not text:
        return ""
    if "<en-note" in text or text.startswith("<?xml"):
        try:
            enml_root = DefusedET.fromstring(text.encode("utf-8"))
            inner_html = DefusedET.tostring(enml_root, encoding="unicode")
            return html_to_clean_markdown(inner_html)
        except DefusedXmlException as exc:
            raise PermanentParseError("Conteúdo ENML inseguro bloqueado (anti-XXE)") from exc
        except ParseError:
            return html_to_clean_markdown(text)
    return html_to_clean_markdown(text)


def _extract_resources(
    note_el: Element,
    total_bytes_acc: int,
) -> tuple[list[ExtractedAttachment], int]:
    attachments: list[ExtractedAttachment] = []
    for idx, res_el in enumerate(note_el.findall("resource"), start=1):
        data_el = res_el.find("data")
        if data_el is None or not (data_el.text and data_el.text.strip()):
            continue

        encoding = (data_el.get("encoding") or "base64").strip().lower()
        if encoding != "base64":
            continue

        try:
            decoded = base64.b64decode(data_el.text.strip(), validate=True)
        except (binascii.Error, ValueError) as exc:
            raise PermanentParseError("Anexo base64 inválido em arquivo .enex") from exc

        if len(decoded) > MAX_ATTACHMENT_BYTES:
            raise PermanentParseError("Anexo em .enex excede o limite de tamanho permitido")
        total_bytes_acc += len(decoded)
        if total_bytes_acc > MAX_TOTAL_ATTACHMENTS_BYTES:
            raise PermanentParseError("Total de anexos em .enex excede o limite permitido")

        mime_el = res_el.find("mime")
        mime_type = (
            mime_el.text.strip()
            if mime_el is not None and mime_el.text
            else "application/octet-stream"
        )

        attrs_el = res_el.find("resource-attributes")
        fname_el = attrs_el.find("file-name") if attrs_el is not None else None
        raw_fname = fname_el.text if fname_el is not None and fname_el.text else ""
        safe_name = _sanitize_attachment_filename(raw_fname, mime_type, idx)

        attachments.append(
            ExtractedAttachment(filename=safe_name, mime_type=mime_type, data=decoded)
        )
    return attachments, total_bytes_acc


def parse_enex(raw_bytes: bytes, filename: str) -> list[ExtractedDocument]:
    """Faz parse seguro de arquivo .enex extraindo múltiplas notas, tags, datas e anexos."""
    try:
        root = DefusedET.fromstring(raw_bytes)
    except DefusedXmlException as exc:
        raise PermanentParseError("XML inseguro bloqueado pela proteção anti-XXE") from exc
    except ParseError as exc:
        raise PermanentParseError("Arquivo .enex malformado ou inválido") from exc

    notes = root.findall("note")
    if not notes:
        raise PermanentParseError("Arquivo .enex não contém nenhuma nota")

    fallback_stem = Path(filename).stem or "Nota importada"
    documents: list[ExtractedDocument] = []
    total_attachments_bytes = 0

    for idx, note_el in enumerate(notes, start=1):
        title_el = note_el.find("title")
        title = (
            title_el.text.strip()
            if title_el is not None and title_el.text and title_el.text.strip()
            else f"{fallback_stem} ({idx})"
        )

        content_el = note_el.find("content")
        raw_content = content_el.text if content_el is not None and content_el.text else ""
        markdown_content = _extract_note_content(raw_content)

        tags: list[str] = []
        seen_tags: set[str] = set()
        for tag_el in note_el.findall("tag"):
            if tag_el.text:
                tag_name = tag_el.text.strip()
                if tag_name and tag_name.lower() not in seen_tags:
                    seen_tags.add(tag_name.lower())
                    tags.append(tag_name)

        created_el = note_el.find("created")
        updated_el = note_el.find("updated")
        created_at = _parse_evernote_timestamp(created_el.text if created_el is not None else None)
        updated_at = _parse_evernote_timestamp(updated_el.text if updated_el is not None else None)

        attachments, total_attachments_bytes = _extract_resources(note_el, total_attachments_bytes)

        documents.append(
            ExtractedDocument(
                title=title,
                content=markdown_content,
                content_format="markdown",
                origin="import:enex",
                tags=tags,
                created_at=created_at,
                updated_at=updated_at,
                attachments=attachments,
            )
        )

    return documents
