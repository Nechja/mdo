package diffview

import (
	"strings"
	"testing"

	"mdoffice/internal/plugin"
)

func TestUJProseWrapsLongLinesAndSpeaksPlainly(t *testing.T) {
	long := strings.Repeat("the quick brown fox jumps over the lazy dog ", 6)
	old := []string{"# Notes", "", long + "end", "", "tail"}
	cur := []string{"# Notes", "", long + "finish", "", "tail", "new line"}
	v := New(Options{Title: "notes.md", Before: "Saved", After: "Now", Old: old, New: cur, Line: -1, Prose: true})
	f := frameOf(80, 20)
	v.Draw(f.Canvas(), true)
	text := f.PlainText()
	for _, want := range []string{"notes.md · Saved → Now", "change 1 of 2 · n/p next/prev", "Esc close", "finish"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q:\n%s", want, text)
		}
	}
	for _, unwanted := range []string{"ignore whitespace", "@@"} {
		if strings.Contains(text, unwanted) {
			t.Fatalf("shows %q:\n%s", unwanted, text)
		}
	}
	v.HandleKey(plugin.KeyEvent{Key: "n"})
	v.Draw(f.Canvas(), true)
	if !strings.Contains(f.PlainText(), "change 2 of 2") {
		t.Fatalf("after n:\n%s", f.PlainText())
	}
}

func TestUJProseSideBySideWrapsBothSides(t *testing.T) {
	long := strings.Repeat("words that keep going ", 8)
	v := New(Options{Old: []string{long + "alpha"}, New: []string{long + "omega"}, Line: -1, Prose: true, SideBySide: true})
	f := frameOf(120, 16)
	v.Draw(f.Canvas(), true)
	text := f.PlainText()
	if !v.side || !strings.Contains(text, "alpha") || !strings.Contains(text, "omega") || !strings.Contains(text, "t inline") {
		t.Fatalf("side-by-side prose:\n%s", text)
	}
}

func TestUJActionsSeeTheCurrentChange(t *testing.T) {
	var got []Change
	v := New(Options{Old: []string{"a", "b", "c"}, New: []string{"a", "B", "c", "d"}, Line: -1, Prose: true, Start: 1,
		Actions: []Action{{Key: "b", Label: "take change back", Run: func(c Change) { got = append(got, c) }}}})
	f := frameOf(100, 10)
	v.Draw(f.Canvas(), true)
	if !strings.Contains(f.PlainText(), "b take change back") {
		t.Fatalf("no action hint:\n%s", f.PlainText())
	}
	v.HandleKey(plugin.KeyEvent{Key: "b"})
	if len(got) != 1 || got[0] != (Change{Index: 1, OldStart: 3, OldEnd: 3, NewStart: 3, NewEnd: 4}) {
		t.Fatalf("got %+v", got)
	}
}

func TestWrapRangesBreaksAtSpaces(t *testing.T) {
	got := wrapRanges("aaa bbb ccc", 7)
	if len(got) != 2 || got[0] != [2]int{0, 8} || got[1] != [2]int{8, 11} {
		t.Fatalf("got %v", got)
	}
	if wrapRanges("short", 10) != nil {
		t.Fatal("short text wrapped")
	}
}
