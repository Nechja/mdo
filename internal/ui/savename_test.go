package ui

import (
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
)

func TestSuggestedFileNameFollowsTheFirstHeadingOrLine(t *testing.T) {
	cases := map[string]string{
		"# Weekly plan\n\nbody":                "Weekly plan",
		"\n\n   hello world  \nmore":           "hello world",
		"---\ntitle: x\n---\n## Notes: a/b?\n": "Notes a b",
		"**Bold** _move_ `code`":               "Bold move code",
		"[[Linked Note]] and #tag":             "Linked Note and tag",
		"...hidden.":                           "hidden",
		"":                                     "Untitled-3",
		"###\n\n":                              "Untitled-3",
		"日本語のメモ":                               "日本語のメモ",
		"# CON\nAux plan":                      "Aux plan",
		strings.Repeat("word ", 30):            strings.TrimSpace(strings.Repeat("word ", 12)),
	}
	for text, want := range cases {
		buf := buffer.NewFromBytes([]byte(text), buffer.Options{TabWidth: 4})
		if got := suggestedFileName(buf, "Untitled-3"); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}
