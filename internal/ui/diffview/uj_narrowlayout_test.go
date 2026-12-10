package diffview

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func codeView(side bool) *View {
	return New(Options{
		Title: "main.rs", Before: "HEAD", After: "Working copy", Language: "rust", SideBySide: side,
		Old: []string{"fn main() {", "    a();", "}"}, New: []string{"fn main() {", "    b();", "}"}, Line: -1,
	})
}

func TestUJTooNarrowForSideBySideSaysSo(t *testing.T) {
	for _, w := range []int{60, 80, 99} {
		v := codeView(false)
		headerBlock(v, w)
		v.HandleKey(plugin.KeyEvent{Key: "t"})
		if v.o.SideBySide {
			t.Fatalf("%d columns: t switched to a layout that cannot show", w)
		}
		if got := headerBlock(v, w); !strings.Contains(got, "too narrow for side by side") {
			t.Fatalf("%d columns: t says nothing:\n%s", w, got)
		}
		v.HandleKey(plugin.KeyEvent{Key: "n"})
		if got := headerBlock(v, w); strings.Contains(got, "too narrow") {
			t.Fatalf("%d columns: the notice stays after the next key:\n%s", w, got)
		}
	}
	v := codeView(false)
	headerBlock(v, 140)
	v.HandleKey(plugin.KeyEvent{Key: "t"})
	if !v.o.SideBySide {
		t.Fatal("wide enough: t switches to side by side")
	}
}

func TestUJWhitespaceHintStaysAtEightyColumns(t *testing.T) {
	for _, w := range []int{80, 100, 140} {
		if got := headerBlock(codeView(false), w); !strings.Contains(got, "w ignore") {
			t.Fatalf("%d columns lose the w hint:\n%s", w, got)
		}
	}
}
