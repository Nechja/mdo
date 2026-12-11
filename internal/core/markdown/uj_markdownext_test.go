package markdown

import "testing"

func TestUJMarkdownExtensionsOpenAsMarkdown(t *testing.T) {
	for _, name := range []string{"docs/intro.mdx", "README.markdown", "notes/Plan.MDOWN", "a/b/c.mkd", "Guide.MDX"} {
		if got := DetectLanguage(name, "---"); got != LanguageMarkdown {
			t.Errorf("%s opened as %q", name, LanguageLabel(got))
		}
	}
	for _, name := range []string{"app.tsx", "main.go", "notes.txt"} {
		if got := DetectLanguage(name, ""); got == LanguageMarkdown {
			t.Errorf("%s opened as Markdown", name)
		}
	}
}
