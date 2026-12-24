package infrastructure

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
)

const (
	pdfPageWidth   = 595.0 // A4 portrait (pt)
	pdfPageHeight  = 842.0
	pdfMarginLeft  = 50.0
	pdfMarginRight = 50.0
	pdfMarginTop   = 56.0
	pdfMarginBot   = 54.0
)

type pdfPageBuilder struct {
	pages   []bytes.Buffer
	current *bytes.Buffer
	y       float64
}

func newPDFPageBuilder() *pdfPageBuilder {
	pb := &pdfPageBuilder{}
	pb.newPage()
	return pb
}

func (pb *pdfPageBuilder) newPage() {
	pb.pages = append(pb.pages, bytes.Buffer{})
	pb.current = &pb.pages[len(pb.pages)-1]
	pb.y = pdfPageHeight - pdfMarginTop
}

func (pb *pdfPageBuilder) ensureSpace(needed float64) {
	if pb.y-needed < pdfMarginBot {
		pb.newPage()
	}
}

func (pb *pdfPageBuilder) writeLine(font string, size float64, indent float64, text string, leading float64) {
	pb.ensureSpace(leading)
	x := pdfMarginLeft + indent
	pb.y -= size
	fmt.Fprintf(pb.current, "BT /%s %.1f Tf %.1f %.1f Td (%s) Tj ET\n", font, size, x, pb.y, pdfEscapeText(text))
	pb.y -= (leading - size)
}

func (pb *pdfPageBuilder) writeRule() {
	pb.ensureSpace(14)
	pb.y -= 6
	fmt.Fprintf(pb.current, "0.82 0.84 0.87 RG 0.6 w %.1f %.1f m %.1f %.1f l S 0 0 0 RG\n",
		pdfMarginLeft, pb.y, pdfPageWidth-pdfMarginRight, pb.y)
	pb.y -= 8
}

func (pb *pdfPageBuilder) writeWrapped(font string, size float64, indent float64, text string, leading float64) {
	usableWidth := (pdfPageWidth - pdfMarginLeft - pdfMarginRight) - indent
	// Estimativa conservadora de largura média por caractere para Helvetica/Courier
	charWidth := size * 0.52
	if font == "F3" {
		charWidth = size * 0.60
	}
	maxChars := int(usableWidth / charWidth)
	if maxChars < 20 {
		maxChars = 20
	}
	for _, line := range wrapPlainText(text, maxChars) {
		pb.writeLine(font, size, indent, line, leading)
	}
}

// BuildPDFExport gera um documento PDF 1.4 editorial limpo em Go puro.
func BuildPDFExport(bundle *domain.ExportDocumentBundle) (*domain.ExportResult, error) {
	if bundle == nil || len(bundle.Items) == 0 {
		return nil, fmt.Errorf("%w: nenhum documento para exportar", domain.ErrValidation)
	}

	pb := newPDFPageBuilder()

	// Sumário automático quando há múltiplas notas
	if len(bundle.Items) > 1 {
		headerTitle := "OSKnow — Exportação de Conhecimento"
		if strings.TrimSpace(bundle.WorkspaceName) != "" {
			headerTitle = bundle.WorkspaceName + " — Exportação"
		}
		pb.writeWrapped("F2", 18, 0, headerTitle, 24)
		if !bundle.GeneratedAt.IsZero() {
			pb.writeLine("F1", 9, 0, "Gerado em: "+bundle.GeneratedAt.UTC().Format("2006-01-02 15:04 UTC"), 14)
		}
		pb.writeRule()
		pb.writeLine("F2", 13, 0, "Sumário", 20)
		for idx, item := range bundle.Items {
			entry := fmt.Sprintf("%d. %s", idx+1, item.Document.Title)
			if strings.TrimSpace(item.NotebookName) != "" {
				entry += " (" + item.NotebookName + ")"
			}
			pb.writeWrapped("F1", 10.5, 10, entry, 15)
		}
		pb.newPage()
	}

	for idx, item := range bundle.Items {
		if idx > 0 {
			pb.newPage()
		}
		pb.writeWrapped("F2", 17, 0, item.Document.Title, 22)

		metaParts := make([]string, 0, 4)
		if strings.TrimSpace(item.CollectionName) != "" {
			metaParts = append(metaParts, "Coleção: "+item.CollectionName)
		}
		if strings.TrimSpace(item.NotebookName) != "" {
			metaParts = append(metaParts, "Caderno: "+item.NotebookName)
		}
		if len(item.Document.Tags) > 0 {
			metaParts = append(metaParts, "Tags: "+strings.Join(item.Document.Tags, ", "))
		}
		if !item.Document.UpdatedAt.IsZero() {
			metaParts = append(metaParts, "Atualizado: "+item.Document.UpdatedAt.UTC().Format("2006-01-02 15:04 UTC"))
		}
		if len(metaParts) > 0 {
			pb.writeWrapped("F1", 9, 0, strings.Join(metaParts, " | "), 13)
		}
		pb.writeRule()

		renderMarkdownToPDF(pb, item.Document.Content)
	}

	pdfBytes := assemblePDFDocument(pb.pages)
	var filename string
	if len(bundle.Items) == 1 {
		filename = SanitizeExportPathSegment(bundle.Items[0].Document.Title, "nota") + ".pdf"
	} else {
		filename = exportArchiveBaseName(bundle, "pdf") + ".pdf"
	}

	return &domain.ExportResult{
		Filename:    filename,
		ContentType: "application/pdf",
		Data:        pdfBytes,
	}, nil
}

func renderMarkdownToPDF(pb *pdfPageBuilder, markdown string) {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	inCode := false

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trimmed, "```") {
			inCode = !inCode
			pb.y -= 4
			continue
		}
		if inCode {
			pb.writeWrapped("F3", 9, 14, rawLine, 12.5)
			continue
		}
		if trimmed == "" {
			pb.y -= 6
			continue
		}
		if trimmed == "---" || trimmed == "***" {
			pb.writeRule()
			continue
		}
		switch {
		case strings.HasPrefix(trimmed, "### "):
			pb.y -= 4
			pb.writeWrapped("F2", 12, 0, stripInlineMarkdown(strings.TrimPrefix(trimmed, "### ")), 16)
		case strings.HasPrefix(trimmed, "## "):
			pb.y -= 6
			pb.writeWrapped("F2", 13.5, 0, stripInlineMarkdown(strings.TrimPrefix(trimmed, "## ")), 18)
		case strings.HasPrefix(trimmed, "# "):
			pb.y -= 8
			pb.writeWrapped("F2", 15, 0, stripInlineMarkdown(strings.TrimPrefix(trimmed, "# ")), 20)
		case strings.HasPrefix(trimmed, "> "):
			pb.writeWrapped("F1", 10, 18, "| "+stripInlineMarkdown(strings.TrimPrefix(trimmed, "> ")), 14)
		case strings.HasPrefix(trimmed, "- [x] "), strings.HasPrefix(trimmed, "- [X] "):
			pb.writeWrapped("F1", 10.5, 12, "[x] "+stripInlineMarkdown(trimmed[6:]), 14.5)
		case strings.HasPrefix(trimmed, "- [ ] "):
			pb.writeWrapped("F1", 10.5, 12, "[ ] "+stripInlineMarkdown(trimmed[6:]), 14.5)
		case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "):
			pb.writeWrapped("F1", 10.5, 12, "* "+stripInlineMarkdown(trimmed[2:]), 14.5)
		case strings.HasPrefix(trimmed, "|") && strings.HasSuffix(trimmed, "|"):
			// Tabela Markdown em formato monoespaçado alinhado
			if isMarkdownTableSeparator(trimmed) {
				continue
			}
			pb.writeWrapped("F3", 9, 6, stripInlineMarkdown(trimmed), 13)
		default:
			pb.writeWrapped("F1", 10.5, 0, stripInlineMarkdown(trimmed), 14.5)
		}
	}
}

func isMarkdownTableSeparator(line string) bool {
	cleaned := strings.ReplaceAll(line, "|", "")
	cleaned = strings.ReplaceAll(cleaned, "-", "")
	cleaned = strings.ReplaceAll(cleaned, ":", "")
	cleaned = strings.TrimSpace(cleaned)
	return cleaned == ""
}

func stripInlineMarkdown(s string) string {
	s = reMDImage.ReplaceAllString(s, "[Imagem: $1]")
	s = reMDLink.ReplaceAllString(s, "$1 ($2)")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	return s
}

func wrapPlainText(text string, maxChars int) []string {
	if text == "" {
		return []string{""}
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	lines := make([]string, 0, 2)
	current := ""
	for _, w := range words {
		if len([]rune(w)) > maxChars {
			if current != "" {
				lines = append(lines, current)
				current = ""
			}
			runes := []rune(w)
			for i := 0; i < len(runes); i += maxChars {
				end := i + maxChars
				if end > len(runes) {
					end = len(runes)
				}
				lines = append(lines, string(runes[i:end]))
			}
			continue
		}
		if current == "" {
			current = w
		} else if len([]rune(current))+1+len([]rune(w)) <= maxChars {
			current += " " + w
		} else {
			lines = append(lines, current)
			current = w
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}

// pdfEscapeText converte UTF-8 para WinAnsiEncoding (Latin-1) e escapa parênteses e barras do PDF.
func pdfEscapeText(s string) string {
	var b bytes.Buffer
	for _, r := range s {
		var ch byte
		switch {
		case r >= 0x20 && r <= 0x7E:
			ch = byte(r)
		case r >= 0xA0 && r <= 0xFF:
			ch = byte(r)
		case r == '–' || r == '—':
			ch = '-'
		case r == '“' || r == '”':
			ch = '"'
		case r == '‘' || r == '’':
			ch = '\''
		case r == '•':
			ch = '*'
		default:
			ch = '?'
		}
		switch ch {
		case '(', ')', '\\':
			b.WriteByte('\\')
			b.WriteByte(ch)
		default:
			if ch >= 0x80 {
				fmt.Fprintf(&b, "\\%03o", ch)
			} else {
				b.WriteByte(ch)
			}
		}
	}
	return b.String()
}

func assemblePDFDocument(pages []bytes.Buffer) []byte {
	// Objetos:
	// 1: Catalog
	// 2: Pages
	// 3: Font F1 (Helvetica / WinAnsiEncoding)
	// 4: Font F2 (Helvetica-Bold / WinAnsiEncoding)
	// 5: Font F3 (Courier / WinAnsiEncoding)
	// 6 + 2*i: Page i
	// 7 + 2*i: Content stream i
	totalPages := len(pages)
	totalObjects := 5 + totalPages*2
	offsets := make([]int, totalObjects+1)

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")

	writeObj := func(id int, body string) {
		offsets[id] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", id, body)
	}

	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")

	kids := make([]string, totalPages)
	for i := 0; i < totalPages; i++ {
		kids[i] = fmt.Sprintf("%d 0 R", 6+2*i)
	}
	writeObj(2, fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), totalPages))
	writeObj(3, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>")
	writeObj(4, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold /Encoding /WinAnsiEncoding >>")
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding >>")

	for i := 0; i < totalPages; i++ {
		pageObjID := 6 + 2*i
		contentObjID := 7 + 2*i

		var stream bytes.Buffer
		stream.Write(pages[i].Bytes())
		footer := fmt.Sprintf("Página %d de %d", i+1, totalPages)
		fmt.Fprintf(&stream, "BT /F1 8.5 Tf %.1f 28.0 Td (%s) Tj ET\n", pdfPageWidth-pdfMarginRight-70, pdfEscapeText(footer))

		writeObj(pageObjID, fmt.Sprintf(
			"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.0f %.0f] /Resources << /Font << /F1 3 0 R /F2 4 0 R /F3 5 0 R >> >> /Contents %d 0 R >>",
			pdfPageWidth, pdfPageHeight, contentObjID,
		))
		writeObj(contentObjID, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", stream.Len(), stream.String()))
	}

	xrefOffset := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", totalObjects+1)
	out.WriteString("0000000000 65535 f \n")
	for id := 1; id <= totalObjects; id++ {
		fmt.Fprintf(&out, "%010d 00000 n \n", offsets[id])
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", totalObjects+1, xrefOffset)
	return out.Bytes()
}
