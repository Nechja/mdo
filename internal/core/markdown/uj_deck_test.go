package markdown

import (
	"strings"
	"testing"
)

func TestUJOneDeckRuleForEveryCaller(t *testing.T) {
	cases := []struct {
		name      string
		text      string
		presented bool
		want      bool
	}{
		{"one rule between two paragraphs", "# Notes\n\nIntro.\n\n---\n\n## Later\n\nMore.\n", false, false},
		{"two titled slides", "# One\n\n---\n\n## Two\n", false, false},
		{"three titled slides", "# One\n\n---\n\n## Two\n\n---\n\n## Three\n", false, true},
		{"three slides, one untitled", "# One\n\n---\n\nJust text.\n\n---\n\n## Three\n", false, false},
		{"front matter deck true", "---\ndeck: true\n---\n# One\n", false, true},
		{"front matter deck map", "---\ndeck:\n  theme: dark\n---\n# One\n", false, true},
		{"front matter marp", "---\nmarp: true\n---\n# One\n\n---\n\nText\n", false, true},
		{"front matter deck false", "---\ndeck: false\n---\n# One\n\n---\n\n## Two\n", false, false},
		{"front matter without deck", "---\ntitle: Notes\n---\n# One\n\n---\n\n## Two\n", false, false},
		{"presented before", "# One\n\n---\n\nText.\n", true, true},
		{"deck word in the body", "# One\n\ndeck: true\n", false, false},
	}
	for _, c := range cases {
		lines := strings.Split(strings.TrimSuffix(c.text, "\n"), "\n")
		if got := ClearlyDeck(lines, Slides(Lines(lines)), c.presented); got != c.want {
			t.Errorf("%s: ClearlyDeck = %v, want %v", c.name, got, c.want)
		}
	}
}
