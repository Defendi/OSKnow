"""Testes unitários dos parsers seguros (.enex, .pdf, .docx, .doc, .md, .txt, .html)."""

from __future__ import annotations

import base64
import io
import zipfile

import pytest
from docx import Document as DocxDocument
from pypdf import PdfWriter

from src.models import PermanentParseError
from src.parsers import parse_document


def _build_minimal_pdf(text: str) -> bytes:
    """Gera um PDF válido mínimo com texto legível sem dependências externas."""
    stream_content = f"BT /F1 12 Tf 72 720 Td ({text}) Tj ET".encode("latin-1")
    objects = [
        b"1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n",
        b"2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n",
        (
            b"3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] "
            b"/Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>\nendobj\n"
        ),
        (
            f"4 0 obj\n<< /Length {len(stream_content)} >>\nstream\n".encode("latin-1")
            + stream_content
            + b"\nendstream\nendobj\n"
        ),
        b"5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n",
    ]
    buf = io.BytesIO()
    buf.write(b"%PDF-1.4\n")
    offsets: list[int] = []
    for obj in objects:
        offsets.append(buf.tell())
        buf.write(obj)
    xref_pos = buf.tell()
    buf.write(f"xref\n0 {len(objects) + 1}\n0000000000 65535 f \n".encode("latin-1"))
    for offset in offsets:
        buf.write(f"{offset:010d} 00000 n \n".encode("latin-1"))
    buf.write(
        (
            f"trailer\n<< /Size {len(objects) + 1} /Root 1 0 R >>\nstartxref\n{xref_pos}\n%%EOF\n"
        ).encode("latin-1")
    )
    return buf.getvalue()


def test_parse_enex_multi_note_with_tags_dates_and_attachment() -> None:
    png_b64 = base64.b64encode(b"\x89PNG\r\n\x1a\nfakeimage").decode("ascii")
    enex_xml = f"""<?xml version="1.0" encoding="UTF-8"?>
    <en-export>
      <note>
        <title>Nota Um</title>
        <content><![CDATA[<?xml version="1.0" encoding="UTF-8"?>
          <en-note>
            <h1>Titulo</h1><p>Conteudo <b>negrito</b></p>
            <en-todo checked="true"/>Feito
          </en-note>
        ]]></content>
        <created>20260110T120000Z</created>
        <updated>20260111T153000Z</updated>
        <tag>arquitetura</tag>
        <tag>osknow</tag>
        <resource>
          <data encoding="base64">{png_b64}</data>
          <mime>image/png</mime>
          <resource-attributes><file-name>diagrama.png</file-name></resource-attributes>
        </resource>
      </note>
      <note>
        <title>Nota Dois</title>
        <content><![CDATA[<en-note><p>Segunda nota</p></en-note>]]></content>
        <tag>notas</tag>
      </note>
    </en-export>
    """.encode()

    docs = parse_document(enex_xml, "export.enex", ".enex")

    assert len(docs) == 2
    assert docs[0].title == "Nota Um"
    assert docs[0].origin == "import:enex"
    assert docs[0].tags == ["arquitetura", "osknow"]
    assert docs[0].created_at is not None
    assert docs[0].created_at.year == 2026
    assert "Titulo" in docs[0].content
    assert "[x] Feito" in docs[0].content
    assert len(docs[0].attachments) == 1
    assert docs[0].attachments[0].filename == "diagrama.png"
    assert docs[0].attachments[0].data.startswith(b"\x89PNG")

    assert docs[1].title == "Nota Dois"
    assert "Segunda nota" in docs[1].content
    assert docs[1].tags == ["notas"]


def test_parse_enex_blocks_xxe_payload() -> None:
    xxe_payload = b"""<?xml version="1.0" encoding="UTF-8"?>
    <!DOCTYPE foo [
      <!ELEMENT foo ANY >
      <!ENTITY xxe SYSTEM "file:///etc/passwd" >
    ]>
    <en-export><note><title>&xxe;</title><content></content></note></en-export>
    """

    with pytest.raises(PermanentParseError, match="anti-XXE"):
        parse_document(xxe_payload, "evil.enex", ".enex")


def test_parse_pdf_valid_encrypted_and_corrupted() -> None:
    valid_pdf = _build_minimal_pdf("OSKnow Knowledge Base")
    docs = parse_document(valid_pdf, "manual.pdf", ".pdf")

    assert len(docs) == 1
    assert docs[0].title == "manual"
    assert docs[0].origin == "import:pdf"
    assert "OSKnow Knowledge Base" in docs[0].content

    writer = PdfWriter()
    writer.add_blank_page(width=200, height=200)
    writer.encrypt("senha-secreta")
    enc_buf = io.BytesIO()
    writer.write(enc_buf)

    with pytest.raises(PermanentParseError, match="criptografado"):
        parse_document(enc_buf.getvalue(), "locked.pdf", ".pdf")

    with pytest.raises(PermanentParseError, match="corrompido"):
        parse_document(b"%PDF-1.4\ncorrupted-bytes", "broken.pdf", ".pdf")


def test_parse_docx_valid_and_blocks_zip_bomb() -> None:
    doc = DocxDocument()
    doc.add_heading("Secao Principal", level=1)
    doc.add_paragraph("Texto do documento Word.")
    table = doc.add_table(rows=2, cols=2)
    table.cell(0, 0).text = "Col A"
    table.cell(0, 1).text = "Col B"
    table.cell(1, 0).text = "Val 1"
    table.cell(1, 1).text = "Val 2"

    buf = io.BytesIO()
    doc.save(buf)

    docs = parse_document(buf.getvalue(), "especificacao.docx", ".docx")
    assert len(docs) == 1
    assert docs[0].origin == "import:docx"
    assert "# Secao Principal" in docs[0].content
    assert "Texto do documento Word." in docs[0].content
    assert "| Col A | Col B |" in docs[0].content

    # Simula zip-bomb (55 MiB de zeros altamente comprimidos)
    bomb_buf = io.BytesIO()
    with zipfile.ZipFile(bomb_buf, mode="w", compression=zipfile.ZIP_DEFLATED) as zf:
        zf.writestr("word/document.xml", b"\x00" * (55 * 1024 * 1024))

    with pytest.raises(PermanentParseError, match="zip-bomb"):
        parse_document(bomb_buf.getvalue(), "bomb.docx", ".docx")


def test_parse_markdown_txt_and_sanitized_html() -> None:
    md_docs = parse_document(b"# Guia OSKnow\n\nConteudo em markdown.", "guia.md", ".md")
    assert md_docs[0].title == "Guia OSKnow"
    assert md_docs[0].origin == "import:md"

    txt_docs = parse_document(b"Anotacao simples", "notas.txt", ".txt")
    assert txt_docs[0].title == "notas"
    assert txt_docs[0].content == "Anotacao simples"

    html_bytes = (
        b"<html><head><title>Pagina Segura</title>"
        b"<script>alert('xss')</script><style>body{color:red}</style></head>"
        b"<body onload='evil()'><h1>Ola</h1>"
        b"<a href='javascript:alert(1)'>Link</a></body></html>"
    )
    html_docs = parse_document(html_bytes, "page.html", ".html")
    assert html_docs[0].title == "Pagina Segura"
    assert html_docs[0].origin == "import:html"
    assert "alert" not in html_docs[0].content
    assert "javascript:" not in html_docs[0].content
    assert "Ola" in html_docs[0].content
