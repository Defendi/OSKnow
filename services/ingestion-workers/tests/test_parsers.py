"""Testes unitários dos parsers seguros (.enex, .pdf, .docx, .doc, .md, .txt, .html)."""

from __future__ import annotations

import base64
import io
import unicodedata
import zipfile

import pytest
from docx import Document as DocxDocument
from pypdf import PdfWriter

from src.models import PermanentParseError
from src.parsers import parse_document
from src.parsers import pdf as pdf_parser
from src.parsers.pdf import (
    assess_text_quality,
    extract_text_with_pymupdf,
    parse_pdf,
    sanitize_pdf_text,
)


def _build_minimal_pdf(text: str, title: str | None = None) -> bytes:
    """Gera um PDF válido mínimo com texto legível e metadado de título opcional."""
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
    info_ref = ""
    if title is not None:
        escaped_title = title.replace("\\", "\\\\").replace("(", "\\(").replace(")", "\\)")
        objects.append(f"6 0 obj\n<< /Title ({escaped_title}) >>\nendobj\n".encode("latin-1"))
        info_ref = " /Info 6 0 R"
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
            f"trailer\n<< /Size {len(objects) + 1} /Root 1 0 R{info_ref} >>\n"
            f"startxref\n{xref_pos}\n%%EOF\n"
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


def test_parse_pdf_prioritizes_filename_stem_over_metadata_title() -> None:
    pdf_bytes = _build_minimal_pdf("Conteudo de contrato", title="Metadata Interno")

    docs = parse_pdf(pdf_bytes, "Contrato_Final.pdf")
    assert len(docs) == 1
    assert docs[0].title == "Contrato_Final"
    assert docs[0].origin == "import:pdf"
    assert "Conteudo de contrato" in docs[0].content

    nfd_filename = "Relato\u0301rio_2026.pdf"
    docs_nfd = parse_pdf(pdf_bytes, nfd_filename)
    assert docs_nfd[0].title == "Relatório_2026"
    assert unicodedata.is_normalized("NFC", docs_nfd[0].title)


def test_parse_pdf_falls_back_to_metadata_when_filename_stem_empty() -> None:
    pdf_with_meta = _build_minimal_pdf("Texto do guia", title="Titulo Metadado")
    docs_dot = parse_pdf(pdf_with_meta, ".pdf")
    assert docs_dot[0].title == "Titulo Metadado"

    docs_spaces = parse_pdf(pdf_with_meta, "   .pdf")
    assert docs_spaces[0].title == "Titulo Metadado"

    pdf_without_meta = _build_minimal_pdf("Texto sem metadado")
    docs_default = parse_pdf(pdf_without_meta, ".pdf")
    assert docs_default[0].title == "Documento PDF"

    pdf_corrupted_meta = _build_minimal_pdf("Texto valido", title="\x01\x02\x03\x04\x05")
    docs_corrupted = parse_pdf(pdf_corrupted_meta, ".pdf")
    assert docs_corrupted[0].title == "Documento PDF"


def test_sanitize_pdf_text_removes_control_chars_and_normalizes_nfc() -> None:
    raw = "Aten\u00e7a\u0303o\x00\x07\x0b\x0c\x1f\x7f:\r\n\tLinha 1\rLinha 2\nFim"
    cleaned = sanitize_pdf_text(raw)

    assert cleaned == "Atenção:\n\tLinha 1\nLinha 2\nFim"
    assert unicodedata.is_normalized("NFC", cleaned)
    for forbidden in ("\x00", "\x07", "\x0b", "\x0c", "\x1f", "\x7f", "\r"):
        assert forbidden not in cleaned
    assert "\n" in cleaned
    assert "\t" in cleaned


def test_assess_text_quality_detects_corrupted_cmap_output() -> None:
    # 1. Alta taxa de caracteres de controle (> 10%)
    control_heavy = "Texto" + ("\x01\x02\x03" * 20)
    control_report = assess_text_quality(control_heavy)
    assert control_report.is_corrupted is True
    assert control_report.control_ratio > 0.10

    # 2. Alta taxa de replacement / PUA (> 15%)
    garbled_heavy = "abcde" + ("\ufffd\ue001\uf002" * 10)
    garbled_report = assess_text_quality(garbled_heavy)
    assert garbled_report.is_corrupted is True
    assert garbled_report.garbled_ratio > 0.15

    # 3. Baixa legibilidade (>= 40 chars não-espaço e < 55% legíveis)
    low_readable = "Texto " + ("±§¶¤¥¦©®™†‡•◊♠♣♥♦" * 4)
    low_readable_report = assess_text_quality(low_readable)
    assert low_readable_report.is_corrupted is True
    assert low_readable_report.readable_ratio < 0.55

    # 4. Shift +1 ASCII / ausência anômala de espaços (>= 60 chars, espaços < 3%)
    shifted_ascii = (
        "P!sfmbupsjp!bovbm!ef!wfoebt!ep!qfsjpep!nptusb!dsftdjnfoUp!dpotjtufouf!ob!pqfsbdbp"
    )
    shift_report = assess_text_quality(shifted_ascii)
    assert shift_report.is_corrupted is True

    # 5. Alta proporção de símbolos colados a letras (> 8% mesmo com espaços)
    symbol_glued = (
        "a#b$c%d a!e^f&g h*i~j|k l\\m<n>o p{q}r#s t$u%v!w x^y&z*a b~c|d\\e f<g>h{i}j#k"
    )
    symbol_report = assess_text_quality(symbol_glued)
    assert symbol_report.is_corrupted is True

    # 6. Texto bruto >= 50 chars mas < 15 caracteres úteis após sanitização
    mostly_whitespace_and_ctrl = "OK" + ("\x00\x01 " * 25)
    sparse_report = assess_text_quality(mostly_whitespace_and_ctrl)
    assert sparse_report.is_corrupted is True

    # 7. Texto português acentuado normal com controle esparso (<= 10%) deve ser aprovado
    normal_pt = (
        "Relatório anual de operação (2026): atenção às metas, indicadores de qualidade,\n"
        "\tprocedimentos técnicos e conformidade regulatória da plataforma OSKnow.\x00"
    )
    normal_report = assess_text_quality(normal_pt)
    assert normal_report.is_corrupted is False
    assert normal_report.control_ratio <= 0.10


def test_parse_pdf_falls_back_to_pymupdf_when_pypdf_returns_garbled_text(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    pdf_bytes = _build_minimal_pdf("Texto recuperado pelo PyMuPDF com sucesso.")

    monkeypatch.setattr(
        pdf_parser,
        "_extract_text_with_pypdf",
        lambda _reader: "\ufffd\ue001\x01\x02" * 20,
    )

    docs = parse_pdf(pdf_bytes, "Relatorio_Illustrator.pdf")
    assert len(docs) == 1
    assert docs[0].title == "Relatorio_Illustrator"
    assert "Texto recuperado pelo PyMuPDF com sucesso." in docs[0].content

    direct_pymupdf = extract_text_with_pymupdf(pdf_bytes)
    assert "Texto recuperado pelo PyMuPDF com sucesso." in direct_pymupdf


def test_parse_pdf_raises_diagnostic_error_when_all_extractors_fail(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    pdf_bytes = _build_minimal_pdf("Placeholder")

    monkeypatch.setattr(
        pdf_parser,
        "_extract_text_with_pypdf",
        lambda _reader: "\ufffd\x01\x02\ue010" * 25,
    )
    monkeypatch.setattr(
        pdf_parser,
        "extract_text_with_pymupdf",
        lambda _raw: "",
    )

    with pytest.raises(PermanentParseError, match=r"escaneado.*Unicode/CMap"):
        parse_pdf(pdf_bytes, "scan_sem_ocr.pdf")

    def _boom(_raw: bytes) -> str:
        raise RuntimeError("erro interno sensivel do mupdf")

    monkeypatch.setattr(pdf_parser, "extract_text_with_pymupdf", _boom)
    with pytest.raises(PermanentParseError) as exc_info:
        parse_pdf(pdf_bytes, "scan_erro_fallback.pdf")
    assert "erro interno sensivel" not in str(exc_info.value)
    assert "Unicode/CMap" in str(exc_info.value)


def test_parse_pdf_uses_ocr_provider_when_supplied(
    monkeypatch: pytest.MonkeyPatch,
) -> None:
    pdf_bytes = _build_minimal_pdf("Placeholder")

    monkeypatch.setattr(pdf_parser, "_extract_text_with_pypdf", lambda _reader: "")
    monkeypatch.setattr(pdf_parser, "extract_text_with_pymupdf", lambda _raw: "")

    class _FakeOcrProvider:
        def extract_text(self, raw_bytes: bytes, filename: str) -> str:
            assert raw_bytes == pdf_bytes
            assert filename == "scan.pdf"
            return "Conte\u00fado extra\u00eddo via OCR\x00\r\nSegunda linha."

    docs = parse_pdf(pdf_bytes, "scan.pdf", ocr_provider=_FakeOcrProvider())
    assert len(docs) == 1
    assert docs[0].title == "scan"
    assert docs[0].content == "Conteúdo extraído via OCR\nSegunda linha."

    class _CorruptedOcrProvider:
        def extract_text(self, raw_bytes: bytes, filename: str) -> str:
            return "\ufffd" * 30

    with pytest.raises(PermanentParseError, match="Unicode/CMap"):
        parse_pdf(pdf_bytes, "scan.pdf", ocr_provider=_CorruptedOcrProvider())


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
