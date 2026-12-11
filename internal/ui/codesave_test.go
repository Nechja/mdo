package ui

import (
	"testing"

	"mdoffice/internal/core/markdown"
)

func TestSaveAsAddsTheLanguageExtension(t *testing.T) {
	cases := []struct{ lang, typed, want string }{
		{"Go", "main", "main.go"},
		{"Go", "cmd/tool/main", "cmd/tool/main.go"},
		{"Bash", "deploy", "deploy.sh"},
		{"TypeScript", "index", "index.ts"},
		{"Go", "keep.txt", "keep.txt"},
		{markdown.LanguageMarkdown, "plan", "plan.md"},
		{markdown.LanguageMarkdownSource, "plan", "plan.md"},
		{markdown.LanguageText, "todo", "todo.txt"},
	}
	for _, c := range cases {
		if got := withExtension(c.typed, saveExtension(c.lang)); got != c.want {
			t.Errorf("%s %q: got %q, want %q", c.lang, c.typed, got, c.want)
		}
	}
	if sourceCode(markdown.LanguageMarkdownSource) || sourceCode(markdown.LanguageText) || !sourceCode("Python") {
		t.Fatal("only real languages take the untitled name")
	}
}
