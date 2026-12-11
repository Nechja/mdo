package buffer

import "testing"

func TestUJIndentWidthFollowsTheFile(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       string
	}{
		{"yaml", "services:\n  web:\n    image: nginx\n    ports:\n      - 80\n", "  "},
		{"python", "def f():\n    if x:\n        return 1\n    return 2\n", "    "},
		{"wide", "begin\n        step one\n        step two\nend\n", "        "},
		{"markdown list", "- a\n  - b\n    - c\n", "  "},
	} {
		b := NewFromBytes([]byte(tc.text), Options{TabWidth: 4, IndentWidth: 4})
		b.SetOptions(Options{TabWidth: 8, IndentWidth: 4})
		b.SetSelection(Selection{Anchor: Pos{Line: 0}, Head: Pos{Line: 0}})
		b.Indent()
		if got := b.Line(0)[:len(tc.want)]; got != tc.want || len(b.Line(0)) != len(tc.want)+len(firstLine(tc.text)) {
			t.Errorf("%s: indented first line to %q", tc.name, b.Line(0))
		}
		if b.Options().IndentWidth != len(tc.want) {
			t.Errorf("%s: indent width %d", tc.name, b.Options().IndentWidth)
		}
	}
	b := NewFromBytes([]byte("one\n\n  two\nthree"), Options{IndentWidth: 4})
	if b.Options().IndentWidth != 4 {
		t.Errorf("a single indented line changed the width to %d", b.Options().IndentWidth)
	}
}

func firstLine(text string) string {
	for i := range len(text) {
		if text[i] == '\n' {
			return text[:i]
		}
	}
	return text
}
