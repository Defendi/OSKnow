package application

import (
	"reflect"
	"strings"
	"testing"
)

func TestExtractWikiLinks_IgnoresCodeAndDeduplicates(t *testing.T) {
	md := strings.Join([]string{
		"Consulte [[Nota B]] e [[Nota A|Alias Legal]].",
		"Ignorar inline `[[Nota C]]` e também `texto [[Nota D]] fim`.",
		"Repetição case-insensitive: [[nota b]] e [[  NOTA A  ]].",
		"```markdown",
		"[[Nota Bloco Cercado]]",
		"```",
		"~~~",
		"[[Nota Til]]",
		"~~~",
		"Links inválidos: [[]], [[   ]], [[quebra",
		"linha]].",
		"Outro link válido: [[Runbook Deploy]].",
	}, "\n")

	got := ExtractWikiLinks(md)
	want := []string{"Nota B", "Nota A", "Runbook Deploy"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractWikiLinks() = %#v, want %#v", got, want)
	}
}

func TestBuildBacklinkSnippet(t *testing.T) {
	content := "Introdução longa do documento.\nConforme detalhado em [[Arquitetura OSKnow]] na seção 2, o isolamento é garantido."
	snippet := BuildBacklinkSnippet(content, "Arquitetura OSKnow")
	if !strings.Contains(snippet, "[[Arquitetura OSKnow]]") {
		t.Fatalf("expected snippet to contain wikilink, got %q", snippet)
	}
}
