package markdown

import "testing"

func TestExtensionSuggestsTheUsualSuffix(t *testing.T) {
	cases := map[string]string{
		"Go": ".go", "Bash": ".sh", "TypeScript": ".ts", "Python": ".py", "Rust": ".rs", "C": ".c",
		"JavaScript": ".js", "Ruby": ".rb", "YAML": ".yaml", "Lua": ".lua", "Zig": ".zig",
		LanguageMarkdown: ".md", LanguageMarkdownSource: ".md", LanguageText: ".txt", "No Such Language": "",
	}
	for lang, want := range cases {
		if got := Extension(lang); got != want {
			t.Errorf("%s: got %q, want %q", lang, got, want)
		}
	}
}

func TestExtensionRoundTripsThroughDetection(t *testing.T) {
	suggested := 0
	for _, lang := range Languages() {
		ext := Extension(lang)
		if ext == "" {
			continue
		}
		suggested++
		if got := DetectLanguage("main"+ext, ""); got != lang {
			t.Errorf("%s suggests %s, which opens as %q", lang, ext, got)
		}
	}
	if suggested < len(Languages())/2 {
		t.Fatalf("only %d of %d languages suggest an extension", suggested, len(Languages()))
	}
}

func TestMarkdownSourceIsCodeNotDocument(t *testing.T) {
	c := NewCache(Lines{"# Title", "", "[link](https://example.com)"})
	c.SetLanguage(LanguageMarkdownSource)
	if c.IsMarkdown() || c.Language() != LanguageMarkdownSource || LanguageLabel(c.Language()) != "Markdown Source" {
		t.Fatalf("markdown source should read as code, got %q", c.Language())
	}
	c.SetLanguage(LanguageMarkdown)
	if !c.IsMarkdown() {
		t.Fatal("switching back should restore the document")
	}
}
