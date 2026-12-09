package diffview

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func header(v *View, w int) string {
	f := frameOf(w, 6)
	v.Draw(f.Canvas(), true)
	return strings.SplitN(f.PlainText(), "\n", 2)[0]
}

func TestUJProseAndCodeHeadersSpeakTheSameWay(t *testing.T) {
	for _, prose := range []bool{true, false} {
		v := New(Options{Title: "a.md", Before: "Last commit", After: "Working copy", Old: []string{"a", "b"}, New: []string{"a", "c"}, Line: -1, Prose: prose, OnOpenLine: func(int) {}})
		got := header(v, 160)
		for _, want := range []string{"a.md · Last commit → Working copy", "change 1 of 1 · n/p next/prev", "t side by side · g go to line", "Esc close"} {
			if !strings.Contains(got, want) {
				t.Fatalf("prose=%v header lacks %q:\n%s", prose, want, got)
			}
		}
		if strings.Contains(got, "  n/p") || strings.Contains(got, "side-by-side") {
			t.Fatalf("prose=%v header uses the old wording:\n%s", prose, got)
		}
	}
}

func TestUJNarrowHeaderKeepsWhitespaceAndGoToLineOverOpenAsTab(t *testing.T) {
	v := New(Options{Title: "src/very/deep/folder/structure/component.go", Old: []string{"x := 1", "keep"}, New: []string{"\tx := 1", "keep"}, Line: -1, OnOpenLine: func(int) {}, OnOpenTab: func() {}})
	got := header(v, 150)
	for _, want := range []string{"(whitespace only)", "w ignore whitespace", "g go to line", "t side by side"} {
		if !strings.Contains(got, want) {
			t.Fatalf("narrow header lacks %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "o open as tab") {
		t.Fatalf("o kept before the more useful keys:\n%s", got)
	}
	if !strings.Contains(got, "…") || !strings.Contains(got, "component.go") {
		t.Fatalf("long title was not shortened from the left:\n%s", got)
	}
}

func TestUJIgnoringWhitespaceThatHidesEverythingSaysSo(t *testing.T) {
	v := New(Options{Old: []string{"x := 1"}, New: []string{"\tx := 1"}, Line: -1})
	v.HandleKey(plugin.KeyEvent{Key: "w"})
	f := frameOf(140, 8)
	v.Draw(f.Canvas(), true)
	if got := f.PlainText(); strings.Count(got, "no changes except whitespace · w shows them") != 1 || !strings.Contains(got, "No changes except whitespace") {
		t.Fatalf("hidden whitespace is not explained:\n%s", got)
	}
	v.HandleKey(plugin.KeyEvent{Key: "w"})
	if v.ChangeCount() != 1 {
		t.Fatalf("w did not bring the change back")
	}
}

func TestUJF12OpensTheLineAndYCopiesTheLocation(t *testing.T) {
	old := lines(30, "l")
	cur := append([]string(nil), old...)
	cur[20] = "changed"
	opened, copied := -1, ""
	v := New(Options{Old: old, New: cur, Line: -1, Path: "docs/a.md", OnOpenLine: func(l int) { opened = l }, OnCopy: func(ref string) { copied = ref }})
	if got := header(v, 200); !strings.Contains(got, "y copy location") {
		t.Fatalf("no copy hint:\n%s", got)
	}
	v.HandleKey(plugin.KeyEvent{Key: "f12"})
	v.HandleKey(plugin.KeyEvent{Key: "y"})
	if opened != 20 || copied != "docs/a.md:21" {
		t.Fatalf("opened %d copied %q", opened, copied)
	}
}

type shelf map[string]any

func (s shelf) Shared(key string, create func() any) any {
	if v, ok := s[key]; ok {
		return v
	}
	s[key] = create()
	return s[key]
}

func TestUJLayoutChoiceIsSharedAndProseStartsSideBySide(t *testing.T) {
	s := shelf{}
	l := LayoutFrom(s)
	if !l.Side(true) || l.Side(false) {
		t.Fatal("prose should start side by side and code inline")
	}
	LayoutFrom(s).Set(false)
	if l.Side(true) || LayoutFrom(s).Side(false) {
		t.Fatal("the chosen layout is not shared")
	}
}

func TestUJTruncateLeftKeepsTheFileName(t *testing.T) {
	if got := TruncateLeft("a/b/c/name.md", 8); got != "…name.md" {
		t.Fatalf("got %q", got)
	}
}
