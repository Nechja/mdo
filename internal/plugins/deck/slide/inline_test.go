package slide

import (
	"strings"
	"testing"
)

func TestLinkDestinationsLoseAngleBracketsAndEscapes(t *testing.T) {
	cases := map[string]string{
		"<my pic.png>":       "my pic.png",
		"plain.png":          "plain.png",
		`a\(1\).png`:         "a(1).png",
		"<a&amp;b.png>":      "a&b.png",
		`\&amp;.png`:         "&amp;.png",
		`dir\\name.png`:      `dir\name.png`,
		`keep\q.png`:         `keep\q.png`,
		"<>":                 "",
		"<half.png":          "<half.png",
		" <spaced name.png>": "spaced name.png",
	}
	for raw, want := range cases {
		if got := destination(raw); got != want {
			t.Errorf("destination(%q) = %q, want %q", raw, got, want)
		}
	}
	runs := inlineText("![c](<my pic.png>) [l](<other file.md>)")
	var urls []string
	for _, r := range runs {
		if r.URL != "" {
			urls = append(urls, r.URL)
		}
	}
	if len(urls) != 2 || urls[0] != "my pic.png" || urls[1] != "other file.md" {
		t.Fatalf("urls %q", urls)
	}
}

func TestAFenceInsideAQuoteDropsTheQuoteMarkers(t *testing.T) {
	_, page := render(t, "# Q\n\n> ```\n> let x = 1\n>     indented\n> ```\n", 0, 60, 16)
	text := page.Text(0)
	if strings.Contains(text, "> let") || !strings.Contains(text, "let x = 1") || !strings.Contains(text, "    indented") {
		t.Fatalf("quoted fence:\n%s", text)
	}
}
