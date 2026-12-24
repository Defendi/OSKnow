package infrastructure

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"fmt"
	"html"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/osknow/osknow/services/core/internal/domain"
)

type oneNoteIndexEntry struct {
	Collection string
	Notebook   string
	Title      string
	MHTPath    string
	HTMLPath   string
}

// BuildOneNoteExport gera um pacote .zip hierárquico compatível com Microsoft OneNote:
// <Caderno/Coleção>/<Seção/Caderno>/<Página>.mht (RFC 2557 com ProgId=OneNote.File e anexos base64),
// espelho .html editorial, pasta assets/ e index.html navegável na raiz.
func BuildOneNoteExport(bundle *domain.ExportDocumentBundle) (*domain.ExportResult, error) {
	if bundle == nil || len(bundle.Items) == 0 {
		return nil, fmt.Errorf("%w: nenhum documento para exportar", domain.ErrValidation)
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	usedPaths := make(map[string]int)
	entries := make([]oneNoteIndexEntry, 0, len(bundle.Items))

	for _, item := range bundle.Items {
		colDir := SanitizeExportPathSegment(item.CollectionName, "Geral")
		nbDir := SanitizeExportPathSegment(item.NotebookName, "Secao")
		pageBase := SanitizeExportPathSegment(item.Document.Title, "Pagina")

		htmlContent := item.Document.Content
		mhtContent := item.Document.Content

		type mhtPart struct {
			ContentLocation string
			ContentType     string
			Data            []byte
		}
		parts := make([]mhtPart, 0, len(item.Attachments))

		for _, att := range item.Attachments {
			attFile := uniqueAssetFilename(att.ID, att.Filename)
			relAsset := path.Join("assets", attFile)
			assetZipPath := path.Join(colDir, nbDir, relAsset)
			if err := writeZipEntry(zw, assetZipPath, att.Data, usedPaths); err != nil {
				_ = zw.Close()
				return nil, err
			}
			htmlContent = rewriteAttachmentLinks(htmlContent, item.Document.WorkspaceID, item.Document.ID, att.ID, relAsset)
			mhtContent = rewriteAttachmentLinks(mhtContent, item.Document.WorkspaceID, item.Document.ID, att.ID, relAsset)
			parts = append(parts, mhtPart{
				ContentLocation: relAsset,
				ContentType:     att.ContentType,
				Data:            att.Data,
			})
		}

		bodyHTML := renderSafeEditorialHTML(htmlContent)
		bodyMHTHTML := renderSafeEditorialHTML(mhtContent)

		standaloneHTML := wrapEditorialHTMLDocument(item, bodyHTML, false)
		oneNoteHTML := wrapEditorialHTMLDocument(item, bodyMHTHTML, true)

		var mhtBuf bytes.Buffer
		boundary := "----=_NextPart_OSKnow_OneNote_001"
		mhtBuf.WriteString("MIME-Version: 1.0\r\n")
		mhtBuf.WriteString("Content-Type: multipart/related; boundary=\"" + boundary + "\"; type=\"text/html\"\r\n")
		mhtBuf.WriteString("\r\n")
		mhtBuf.WriteString("--" + boundary + "\r\n")
		mhtBuf.WriteString("Content-Type: text/html; charset=\"utf-8\"\r\n")
		mhtBuf.WriteString("Content-Transfer-Encoding: 8bit\r\n")
		mhtBuf.WriteString("Content-Location: index.html\r\n")
		mhtBuf.WriteString("\r\n")
		mhtBuf.WriteString(oneNoteHTML)
		mhtBuf.WriteString("\r\n")

		for _, p := range parts {
			mhtBuf.WriteString("--" + boundary + "\r\n")
			mhtBuf.WriteString("Content-Type: " + p.ContentType + "\r\n")
			mhtBuf.WriteString("Content-Transfer-Encoding: base64\r\n")
			mhtBuf.WriteString("Content-Location: " + p.ContentLocation + "\r\n")
			mhtBuf.WriteString("\r\n")
			mhtBuf.WriteString(wrapBase64Lines(base64.StdEncoding.EncodeToString(p.Data)))
			mhtBuf.WriteString("\r\n")
		}
		mhtBuf.WriteString("--" + boundary + "--\r\n")

		mhtPath := allocateUniqueZipPath(path.Join(colDir, nbDir, pageBase+".mht"), usedPaths)
		htmlPath := allocateUniqueZipPath(path.Join(colDir, nbDir, pageBase+".html"), usedPaths)

		if err := writeZipEntryExact(zw, mhtPath, mhtBuf.Bytes()); err != nil {
			_ = zw.Close()
			return nil, err
		}
		if err := writeZipEntryExact(zw, htmlPath, []byte(standaloneHTML)); err != nil {
			_ = zw.Close()
			return nil, err
		}

		entries = append(entries, oneNoteIndexEntry{
			Collection: item.CollectionName,
			Notebook:   item.NotebookName,
			Title:      item.Document.Title,
			MHTPath:    mhtPath,
			HTMLPath:   htmlPath,
		})
	}

	indexHTML := buildOneNoteIndexHTML(bundle, entries)
	if err := writeZipEntryExact(zw, "index.html", []byte(indexHTML)); err != nil {
		_ = zw.Close()
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("erro ao finalizar pacote OneNote ZIP: %w", err)
	}

	baseName := exportArchiveBaseName(bundle, "onenote")
	return &domain.ExportResult{
		Filename:    baseName + ".zip",
		ContentType: "application/zip",
		Data:        buf.Bytes(),
	}, nil
}

func wrapBase64Lines(encoded string) string {
	const lineLen = 76
	if len(encoded) <= lineLen {
		return encoded
	}
	var b strings.Builder
	for i := 0; i < len(encoded); i += lineLen {
		end := i + lineLen
		if end > len(encoded) {
			end = len(encoded)
		}
		b.WriteString(encoded[i:end])
		if end < len(encoded) {
			b.WriteString("\r\n")
		}
	}
	return b.String()
}

func wrapEditorialHTMLDocument(item domain.ExportDocumentItem, bodyHTML string, includeOneNoteMeta bool) string {
	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"pt-BR\">\n<head>\n<meta charset=\"utf-8\" />\n")
	if includeOneNoteMeta {
		b.WriteString("<meta name=\"ProgId\" content=\"OneNote.File\" />\n")
		b.WriteString("<meta name=\"Generator\" content=\"OSKnow\" />\n")
	}
	b.WriteString("<title>" + html.EscapeString(item.Document.Title) + "</title>\n")
	b.WriteString(`<style>
body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; color: #1f2937; max-width: 840px; margin: 32px auto; padding: 0 24px; line-height: 1.6; }
header { border-bottom: 1px solid #e5e7eb; padding-bottom: 12px; margin-bottom: 24px; }
.meta { color: #6b7280; font-size: 0.9rem; }
pre { background: #f3f4f6; padding: 12px 16px; border-radius: 6px; overflow-x: auto; }
code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 0.92em; }
blockquote { border-left: 3px solid #9ca3af; margin: 12px 0; padding: 4px 16px; color: #4b5563; }
table { border-collapse: collapse; width: 100%; margin: 16px 0; }
th, td { border: 1px solid #d1d5db; padding: 8px 10px; text-align: left; }
th { background: #f9fafb; }
img { max-width: 100%; height: auto; border-radius: 6px; }
</style>
`)
	b.WriteString("</head>\n<body>\n<header>\n")
	b.WriteString("<h1>" + html.EscapeString(item.Document.Title) + "</h1>\n")
	metaParts := make([]string, 0, 3)
	if strings.TrimSpace(item.CollectionName) != "" {
		metaParts = append(metaParts, "Coleção: "+html.EscapeString(item.CollectionName))
	}
	if strings.TrimSpace(item.NotebookName) != "" {
		metaParts = append(metaParts, "Caderno: "+html.EscapeString(item.NotebookName))
	}
	if !item.Document.UpdatedAt.IsZero() {
		metaParts = append(metaParts, "Atualizado em: "+item.Document.UpdatedAt.UTC().Format("2006-01-02 15:04 UTC"))
	}
	if len(metaParts) > 0 {
		b.WriteString("<p class=\"meta\">" + strings.Join(metaParts, " · ") + "</p>\n")
	}
	b.WriteString("</header>\n<main>\n")
	b.WriteString(bodyHTML)
	b.WriteString("\n</main>\n</body>\n</html>\n")
	return b.String()
}

func buildOneNoteIndexHTML(bundle *domain.ExportDocumentBundle, entries []oneNoteIndexEntry) string {
	sorted := make([]oneNoteIndexEntry, len(entries))
	copy(sorted, entries)
	sort.Slice(sorted, func(i, j int) bool {
		if sorted[i].Collection != sorted[j].Collection {
			return sorted[i].Collection < sorted[j].Collection
		}
		if sorted[i].Notebook != sorted[j].Notebook {
			return sorted[i].Notebook < sorted[j].Notebook
		}
		return sorted[i].Title < sorted[j].Title
	})

	title := "Exportação OneNote"
	if strings.TrimSpace(bundle.WorkspaceName) != "" {
		title += " — " + bundle.WorkspaceName
	}

	var b strings.Builder
	b.WriteString("<!DOCTYPE html>\n<html lang=\"pt-BR\">\n<head>\n<meta charset=\"utf-8\" />\n")
	b.WriteString("<title>" + html.EscapeString(title) + "</title>\n")
	b.WriteString(`<style>
body { font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; color: #1f2937; max-width: 900px; margin: 32px auto; padding: 0 24px; line-height: 1.6; }
h1 { border-bottom: 1px solid #e5e7eb; padding-bottom: 12px; }
h2 { margin-top: 28px; color: #111827; }
h3 { margin-top: 16px; color: #374151; }
ul { list-style: none; padding-left: 0; }
li { padding: 6px 0; border-bottom: 1px solid #f3f4f6; display: flex; justify-content: space-between; gap: 12px; }
a { color: #2563eb; text-decoration: none; }
a:hover { text-decoration: underline; }
.links { display: flex; gap: 12px; font-size: 0.9rem; }
</style>
`)
	b.WriteString("</head>\n<body>\n")
	b.WriteString("<h1>" + html.EscapeString(title) + "</h1>\n")
	b.WriteString(fmt.Sprintf("<p>Total de notas exportadas: <strong>%d</strong></p>\n", len(sorted)))

	currentCol := "\x00"
	currentNb := "\x00"
	listOpen := false
	for _, e := range sorted {
		if e.Collection != currentCol {
			if listOpen {
				b.WriteString("</ul>\n")
				listOpen = false
			}
			currentCol = e.Collection
			currentNb = "\x00"
			colLabel := e.Collection
			if strings.TrimSpace(colLabel) == "" {
				colLabel = "Geral"
			}
			b.WriteString("<h2>" + html.EscapeString(colLabel) + "</h2>\n")
		}
		if e.Notebook != currentNb {
			if listOpen {
				b.WriteString("</ul>\n")
			}
			currentNb = e.Notebook
			nbLabel := e.Notebook
			if strings.TrimSpace(nbLabel) == "" {
				nbLabel = "Caderno"
			}
			b.WriteString("<h3>" + html.EscapeString(nbLabel) + "</h3>\n<ul>\n")
			listOpen = true
		}
		b.WriteString("<li><span>" + html.EscapeString(e.Title) + "</span><span class=\"links\">")
		b.WriteString("<a href=\"" + html.EscapeString(e.HTMLPath) + "\">HTML</a>")
		b.WriteString("<a href=\"" + html.EscapeString(e.MHTPath) + "\">OneNote (.mht)</a>")
		b.WriteString("</span></li>\n")
	}
	if listOpen {
		b.WriteString("</ul>\n")
	}
	b.WriteString("</body>\n</html>\n")
	return b.String()
}

var (
	reMDImage  = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]+)\)`)
	reMDLink   = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	reMDBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	reMDItalic = regexp.MustCompile(`\*([^*]+)\*`)
	reMDCode   = regexp.MustCompile("`([^`]+)`")
)

func renderSafeEditorialHTML(markdown string) string {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	var out strings.Builder
	inCode := false
	inList := false

	closeList := func() {
		if inList {
			out.WriteString("</ul>\n")
			inList = false
		}
	}

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if strings.HasPrefix(trimmed, "```") {
			closeList()
			if !inCode {
				inCode = true
				out.WriteString("<pre><code>")
			} else {
				inCode = false
				out.WriteString("</code></pre>\n")
			}
			continue
		}
		if inCode {
			out.WriteString(html.EscapeString(rawLine) + "\n")
			continue
		}
		if trimmed == "" {
			closeList()
			continue
		}
		if strings.HasPrefix(trimmed, "### ") {
			closeList()
			out.WriteString("<h3>" + renderInlineHTML(strings.TrimPrefix(trimmed, "### ")) + "</h3>\n")
			continue
		}
		if strings.HasPrefix(trimmed, "## ") {
			closeList()
			out.WriteString("<h2>" + renderInlineHTML(strings.TrimPrefix(trimmed, "## ")) + "</h2>\n")
			continue
		}
		if strings.HasPrefix(trimmed, "# ") {
			closeList()
			out.WriteString("<h1>" + renderInlineHTML(strings.TrimPrefix(trimmed, "# ")) + "</h1>\n")
			continue
		}
		if strings.HasPrefix(trimmed, "> ") {
			closeList()
			out.WriteString("<blockquote>" + renderInlineHTML(strings.TrimPrefix(trimmed, "> ")) + "</blockquote>\n")
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			if !inList {
				out.WriteString("<ul>\n")
				inList = true
			}
			itemText := strings.TrimSpace(trimmed[2:])
			if strings.HasPrefix(itemText, "[x] ") || strings.HasPrefix(itemText, "[X] ") {
				itemText = "☑ " + strings.TrimSpace(itemText[4:])
			} else if strings.HasPrefix(itemText, "[ ] ") {
				itemText = "☐ " + strings.TrimSpace(itemText[4:])
			}
			out.WriteString("<li>" + renderInlineHTML(itemText) + "</li>\n")
			continue
		}
		closeList()
		out.WriteString("<p>" + renderInlineHTML(trimmed) + "</p>\n")
	}

	closeList()
	if inCode {
		out.WriteString("</code></pre>\n")
	}
	return out.String()
}

func renderInlineHTML(raw string) string {
	escaped := html.EscapeString(raw)
	escaped = reMDImage.ReplaceAllStringFunc(escaped, func(m string) string {
		sub := reMDImage.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		if !isSafeExportHref(sub[2]) {
			return sub[1]
		}
		return `<img src="` + sub[2] + `" alt="` + sub[1] + `" />`
	})
	escaped = reMDLink.ReplaceAllStringFunc(escaped, func(m string) string {
		sub := reMDLink.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		if !isSafeExportHref(sub[2]) {
			return sub[1]
		}
		return `<a href="` + sub[2] + `">` + sub[1] + `</a>`
	})
	escaped = reMDCode.ReplaceAllString(escaped, `<code>$1</code>`)
	escaped = reMDBold.ReplaceAllString(escaped, `<strong>$1</strong>`)
	escaped = reMDItalic.ReplaceAllString(escaped, `<em>$1</em>`)
	return escaped
}

func isSafeExportHref(raw string) bool {
	lower := strings.ToLower(strings.TrimSpace(raw))
	if lower == "" || strings.HasPrefix(lower, "javascript:") || strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "vbscript:") {
		return false
	}
	return strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "assets/") ||
		strings.HasPrefix(lower, "/api/v1/")
}
