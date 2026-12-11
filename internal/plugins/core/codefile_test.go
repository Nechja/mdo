package core

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/markdown"
)

func languageNames(ranked []rankedLanguage) []string {
	out := make([]string, len(ranked))
	for i, r := range ranked {
		out[i] = r.name
	}
	return out
}

func TestCodeLanguagesPutTheFolderFirstThenGoAndShell(t *testing.T) {
	all := markdown.Languages()
	cases := []struct {
		name   string
		folder map[string]int
		front  []string
	}{
		{"notes folder", nil, []string{"Go", "Bash"}},
		{"go repo", map[string]int{"Go": 12, "Bash": 2}, []string{"Go", "Bash"}},
		{"typescript repo", map[string]int{"TypeScript": 40, "JavaScript": 3}, []string{"TypeScript", "JavaScript", "Go", "Bash"}},
		{"rust repo", map[string]int{"Rust": 9}, []string{"Rust", "Go", "Bash"}},
		{"mixed repo", map[string]int{"Python": 4, "C": 4, "Bash": 7}, []string{"Bash", "C", "Python", "Go"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := languageNames(codeLanguages(all, c.folder))
			if !slices.Equal(got[:len(c.front)], c.front) {
				t.Fatalf("front %v, want %v", got[:len(c.front)], c.front)
			}
			if len(got) != len(all)+1 || !slices.Contains(got, "Python") || !slices.Contains(got, markdown.LanguageText) {
				t.Fatalf("every language stays listed once: %d of %d", len(got), len(all)+1)
			}
			rest := got[len(c.front):]
			if !slices.IsSortedFunc(rest, compareLabels) {
				t.Fatalf("the rest is not alphabetical: %v", rest[:10])
			}
			seen := map[string]bool{}
			for _, lang := range got {
				if seen[lang] {
					t.Fatalf("%s listed twice", lang)
				}
				seen[lang] = true
			}
		})
	}
}

func compareLabels(a, b string) int {
	return strings.Compare(strings.ToLower(markdown.LanguageLabel(a)), strings.ToLower(markdown.LanguageLabel(b)))
}
