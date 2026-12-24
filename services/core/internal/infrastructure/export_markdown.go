package infrastructure

import (
	"archive/zip"
	"bytes"
	"fmt"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/osknow/osknow/services/core/internal/domain"
)

// DefaultExportRenderer implementa domain.ExportRenderer usando os empacotadores nativos em Go puro.
type DefaultExportRenderer struct{}

// NewExportRenderer instancia o renderizador padrão de exportação multi-formato.
func NewExportRenderer() *DefaultExportRenderer {
	return &DefaultExportRenderer{}
}

func (r *DefaultExportRenderer) RenderMarkdown(bundle *domain.ExportDocumentBundle, forceZip bool) (*domain.ExportResult, error) {
	return BuildMarkdownExport(bundle, forceZip)
}

func (r *DefaultExportRenderer) RenderPDF(bundle *domain.ExportDocumentBundle) (*domain.ExportResult, error) {
	return BuildPDFExport(bundle)
}

func (r *DefaultExportRenderer) RenderOneNote(bundle *domain.ExportDocumentBundle) (*domain.ExportResult, error) {
	return BuildOneNoteExport(bundle)
}

// SanitizeExportPathSegment sanitiza nomes de coleções, cadernos, notas e anexos para evitar
// Path Traversal / Zip Slip e caracteres inválidos em sistemas de arquivos.
func SanitizeExportPathSegment(raw, fallback string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return fallback
	}

	var b strings.Builder
	b.Grow(len(s))
	lastHyphen := false
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			if !lastHyphen {
				b.WriteByte('-')
				lastHyphen = true
			}
		default:
			if unicode.IsControl(r) {
				continue
			}
			b.WriteRune(r)
			lastHyphen = false
		}
	}

	cleaned := strings.TrimSpace(b.String())
	for strings.Contains(cleaned, "..") {
		cleaned = strings.ReplaceAll(cleaned, "..", "-")
	}
	cleaned = strings.Trim(cleaned, ". -_")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return fallback
	}

	return truncateUTF8(cleaned, 80)
}

// ValidateZipEntryPath garante que o caminho de entrada no ZIP não possui traversal nem raiz absoluta.
func ValidateZipEntryPath(entry string) error {
	if entry == "" {
		return fmt.Errorf("caminho de entrada ZIP vazio")
	}
	if strings.HasPrefix(entry, "/") || strings.Contains(entry, `\`) {
		return fmt.Errorf("caminho de entrada ZIP inseguro: %q", entry)
	}
	cleaned := path.Clean(entry)
	if cleaned != entry || cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.Contains(cleaned, "/../") {
		return fmt.Errorf("path traversal detectado em entrada ZIP: %q", entry)
	}
	return nil
}

func truncateUTF8(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= maxRunes {
			break
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimRight(b.String(), ". -_")
}

// BuildMarkdownExport gera um arquivo .md (nota única sem anexos quando forceZip=false)
// ou um pacote .zip estruturado com frontmatter YAML, pastas por coleção/caderno e anexos.
func BuildMarkdownExport(bundle *domain.ExportDocumentBundle, forceZip bool) (*domain.ExportResult, error) {
	if bundle == nil || len(bundle.Items) == 0 {
		return nil, fmt.Errorf("%w: nenhum documento para exportar", domain.ErrValidation)
	}

	if !forceZip && len(bundle.Items) == 1 && len(bundle.Items[0].Attachments) == 0 {
		item := bundle.Items[0]
		md := formatMarkdownWithFrontmatter(item, item.Document.Content)
		filename := SanitizeExportPathSegment(item.Document.Title, "nota") + ".md"
		return &domain.ExportResult{
			Filename:    filename,
			ContentType: "text/markdown; charset=utf-8",
			Data:        []byte(md),
		}, nil
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	usedPaths := make(map[string]int)

	for _, item := range bundle.Items {
		colDir := SanitizeExportPathSegment(item.CollectionName, "Geral")
		nbDir := SanitizeExportPathSegment(item.NotebookName, "Caderno")
		docBase := SanitizeExportPathSegment(item.Document.Title, "nota")

		content := item.Document.Content
		for _, att := range item.Attachments {
			attFile := uniqueAssetFilename(att.ID, att.Filename)
			relAsset := path.Join("assets", attFile)
			assetZipPath := path.Join(colDir, nbDir, relAsset)
			if err := writeZipEntry(zw, assetZipPath, att.Data, usedPaths); err != nil {
				_ = zw.Close()
				return nil, err
			}
			content = rewriteAttachmentLinks(content, item.Document.WorkspaceID, item.Document.ID, att.ID, relAsset)
		}

		md := formatMarkdownWithFrontmatter(item, content)
		mdPath := allocateUniqueZipPath(path.Join(colDir, nbDir, docBase+".md"), usedPaths)
		if err := writeZipEntryExact(zw, mdPath, []byte(md)); err != nil {
			_ = zw.Close()
			return nil, err
		}
	}

	if err := zw.Close(); err != nil {
		return nil, fmt.Errorf("erro ao finalizar arquivo ZIP: %w", err)
	}

	baseName := exportArchiveBaseName(bundle, "markdown")
	return &domain.ExportResult{
		Filename:    baseName + ".zip",
		ContentType: "application/zip",
		Data:        buf.Bytes(),
	}, nil
}

func formatMarkdownWithFrontmatter(item domain.ExportDocumentItem, body string) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + yamlQuote(item.Document.Title) + "\n")
	if strings.TrimSpace(item.CollectionName) != "" {
		b.WriteString("collection: " + yamlQuote(item.CollectionName) + "\n")
	}
	if strings.TrimSpace(item.NotebookName) != "" {
		b.WriteString("notebook: " + yamlQuote(item.NotebookName) + "\n")
	}
	b.WriteString(fmt.Sprintf("version: %d\n", item.Document.CurrentVersion))
	if !item.Document.UpdatedAt.IsZero() {
		b.WriteString("updated_at: " + yamlQuote(item.Document.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z")) + "\n")
	}
	if len(item.Document.Tags) > 0 {
		b.WriteString("tags:\n")
		for _, tag := range item.Document.Tags {
			if strings.TrimSpace(tag) != "" {
				b.WriteString("  - " + yamlQuote(tag) + "\n")
			}
		}
	}
	if len(item.Document.Categories) > 0 {
		b.WriteString("categories:\n")
		for _, cat := range item.Document.Categories {
			if strings.TrimSpace(cat) != "" {
				b.WriteString("  - " + yamlQuote(cat) + "\n")
			}
		}
	}
	b.WriteString("---\n\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}

func yamlQuote(s string) string {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	escaped = strings.ReplaceAll(escaped, "\r", "")
	escaped = strings.ReplaceAll(escaped, "\n", `\n`)
	return `"` + escaped + `"`
}

func uniqueAssetFilename(attID, rawFilename string) string {
	ext := path.Ext(rawFilename)
	nameOnly := strings.TrimSuffix(rawFilename, ext)
	safeName := SanitizeExportPathSegment(nameOnly, "anexo")
	safeExt := SanitizeExportPathSegment(strings.TrimPrefix(ext, "."), "")
	prefix := SanitizeExportPathSegment(attID, "")
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	if prefix != "" {
		safeName = prefix + "-" + safeName
	}
	if safeExt != "" {
		return safeName + "." + strings.ToLower(safeExt)
	}
	return safeName
}

func rewriteAttachmentLinks(content, workspaceID, documentID, attachmentID, replacement string) string {
	candidates := []string{
		fmt.Sprintf("/api/v1/workspaces/%s/documents/%s/attachments/%s/content", workspaceID, documentID, attachmentID),
		fmt.Sprintf("/api/v1/workspaces/%s/documents/%s/attachments/%s", workspaceID, documentID, attachmentID),
	}
	out := content
	for _, c := range candidates {
		out = strings.ReplaceAll(out, c, replacement)
	}
	return out
}

func allocateUniqueZipPath(desired string, used map[string]int) string {
	lower := strings.ToLower(desired)
	count := used[lower]
	if count == 0 {
		used[lower] = 1
		return desired
	}
	ext := path.Ext(desired)
	base := strings.TrimSuffix(desired, ext)
	for {
		count++
		candidate := fmt.Sprintf("%s-%d%s", base, count, ext)
		candLower := strings.ToLower(candidate)
		if used[candLower] == 0 {
			used[lower] = count
			used[candLower] = 1
			return candidate
		}
	}
}

func writeZipEntry(zw *zip.Writer, entryPath string, data []byte, used map[string]int) error {
	lower := strings.ToLower(entryPath)
	if used[lower] > 0 {
		return nil
	}
	used[lower] = 1
	return writeZipEntryExact(zw, entryPath, data)
}

func writeZipEntryExact(zw *zip.Writer, entryPath string, data []byte) error {
	if err := ValidateZipEntryPath(entryPath); err != nil {
		return err
	}
	w, err := zw.Create(entryPath)
	if err != nil {
		return fmt.Errorf("erro ao criar entrada ZIP %q: %w", entryPath, err)
	}
	if _, err := w.Write(data); err != nil {
		return fmt.Errorf("erro ao escrever entrada ZIP %q: %w", entryPath, err)
	}
	return nil
}

func exportArchiveBaseName(bundle *domain.ExportDocumentBundle, suffix string) string {
	if len(bundle.Items) == 1 {
		return SanitizeExportPathSegment(bundle.Items[0].Document.Title, "nota") + "-" + suffix
	}
	if bundle.Scope == domain.ExportScopeNotebook && len(bundle.Items) > 0 {
		return SanitizeExportPathSegment(bundle.Items[0].NotebookName, "caderno") + "-" + suffix
	}
	if strings.TrimSpace(bundle.WorkspaceName) != "" {
		return SanitizeExportPathSegment(bundle.WorkspaceName, "workspace") + "-" + suffix
	}
	return "osknow-" + suffix
}
