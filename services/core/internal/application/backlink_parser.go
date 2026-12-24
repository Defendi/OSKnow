package application

import (
	"strings"
	"unicode/utf8"
)

// ExtractWikiLinks extrai alvos únicos de [[Título da Nota]] ou [[Título da Nota|Alias]]
// ignorando blocos de código cercados (``` ou ~~~) e trechos de código inline (`...`).
func ExtractWikiLinks(markdown string) []string {
	if strings.TrimSpace(markdown) == "" {
		return []string{}
	}

	cleaned := stripCodeFromMarkdown(markdown)
	seen := make(map[string]struct{})
	targets := make([]string, 0)

	i := 0
	for i < len(cleaned) {
		openIdx := strings.Index(cleaned[i:], "[[")
		if openIdx < 0 {
			break
		}
		start := i + openIdx + 2
		closeIdx := strings.Index(cleaned[start:], "]]")
		if closeIdx < 0 {
			break
		}
		rawInner := cleaned[start : start+closeIdx]
		i = start + closeIdx + 2

		// Ignora links com quebra de linha ou colchetes aninhados.
		if strings.ContainsAny(rawInner, "\r\n[]") {
			continue
		}

		// Suporta [[Título|Alias]] extraindo apenas o título alvo.
		if pipeIdx := strings.IndexByte(rawInner, '|'); pipeIdx >= 0 {
			rawInner = rawInner[:pipeIdx]
		}

		target := strings.TrimSpace(rawInner)
		if target == "" || utf8.RuneCountInString(target) > maxDocumentTitleLen {
			continue
		}

		key := strings.ToLower(target)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		targets = append(targets, target)
	}

	return targets
}

// BuildBacklinkSnippet gera um trecho contextual ao redor da referência [[rawTarget]] no conteúdo.
func BuildBacklinkSnippet(content, rawTarget string) string {
	trimmedContent := strings.TrimSpace(content)
	if trimmedContent == "" {
		return ""
	}

	flat := strings.Join(strings.Fields(trimmedContent), " ")
	lowerFlat := strings.ToLower(flat)
	needle := "[[" + strings.ToLower(strings.TrimSpace(rawTarget))
	idx := strings.Index(lowerFlat, needle)
	if idx < 0 {
		return truncateRunes(flat, 140)
	}

	runes := []rune(flat)
	runeIdx := utf8.RuneCountInString(flat[:idx])
	start := runeIdx - 45
	if start < 0 {
		start = 0
	}
	end := runeIdx + utf8.RuneCountInString(needle) + 65
	if end > len(runes) {
		end = len(runes)
	}

	snippet := strings.TrimSpace(string(runes[start:end]))
	if start > 0 {
		snippet = "..." + snippet
	}
	if end < len(runes) {
		snippet = snippet + "..."
	}
	return snippet
}

func truncateRunes(s string, maxLen int) string {
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return strings.TrimSpace(string(runes[:maxLen])) + "..."
}

func stripCodeFromMarkdown(markdown string) string {
	lines := strings.Split(markdown, "\n")
	var out strings.Builder
	inFence := false
	fenceChar := byte(0)

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			ch := trimmed[0]
			if !inFence {
				inFence = true
				fenceChar = ch
			} else if ch == fenceChar {
				inFence = false
				fenceChar = 0
			}
			out.WriteByte('\n')
			continue
		}
		if inFence {
			out.WriteByte('\n')
			continue
		}
		out.WriteString(stripInlineCode(line))
		out.WriteByte('\n')
	}
	return out.String()
}

func stripInlineCode(line string) string {
	if !strings.ContainsRune(line, '`') {
		return line
	}
	var b strings.Builder
	b.Grow(len(line))
	inCode := false
	for i := 0; i < len(line); i++ {
		if line[i] == '`' {
			inCode = !inCode
			b.WriteByte(' ')
			continue
		}
		if !inCode {
			b.WriteByte(line[i])
		} else {
			b.WriteByte(' ')
		}
	}
	return b.String()
}
