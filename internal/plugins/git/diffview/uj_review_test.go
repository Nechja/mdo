package diffview

import (
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func frameOf(w, h int) *draw.Frame {
	return draw.NewFrame(w, h, theme.NewRegistry().GetOrDefault("trans-dark"), icons.New(icons.KindUnicode))
}

func TestUJSideBySideKeepsTheLeadingFold(t *testing.T) {
	old := lines(50, "l")
	cur := append([]string(nil), old...)
	cur[45] = "changed"
	v := New(Options{Old: old, New: cur, Line: 0})
	f := frameOf(140, 8)
	v.Draw(f.Canvas(), true)
	if !strings.Contains(f.PlainText(), "unchanged lines") {
		t.Fatalf("no leading fold inline:\n%s", f.PlainText())
	}
	v.HandleKey(plugin.KeyEvent{Key: "t"})
	v.Draw(f.Canvas(), true)
	if !v.side || strings.Count(f.PlainText(), "unchanged lines") != 1 {
		t.Fatalf("side-by-side dropped the leading fold:\n%s", f.PlainText())
	}
}

func TestUJIgnoreWhitespaceHidesIndentOnlyChanges(t *testing.T) {
	old := []string{"func a() {", "x := 1", "}", "keep", "old"}
	cur := []string{"func a() {", "\tx := 1", "}", "keep", "new"}
	v := New(Options{Old: old, New: cur, Line: -1})
	f := frameOf(140, 12)
	v.Draw(f.Canvas(), true)
	if v.ChangeCount() != 2 || !strings.Contains(f.PlainText(), "change 1 of 2 (whitespace only)") || !strings.Contains(f.PlainText(), "w ignore whitespace") {
		t.Fatalf("before:\n%s", f.PlainText())
	}
	var told []bool
	v.o.OnSpace = func(on bool) { told = append(told, on) }
	v.HandleKey(plugin.KeyEvent{Key: "w"})
	v.Draw(f.Canvas(), true)
	if v.ChangeCount() != 1 || !strings.Contains(f.PlainText(), "change 1 of 1") || len(told) != 1 || !told[0] {
		t.Fatalf("after w (%d changes):\n%s", v.ChangeCount(), f.PlainText())
	}
}

func TestUJFileStepAndOpenLineKeys(t *testing.T) {
	old := lines(30, "l")
	cur := append([]string(nil), old...)
	cur[20] = "changed"
	var steps []int
	opened := -1
	v := New(Options{Old: old, New: cur, Line: -1, Position: "file 2 of 3", OnStep: func(d int) { steps = append(steps, d) }, OnOpenLine: func(l int) { opened = l }})
	f := frameOf(140, 12)
	v.Draw(f.Canvas(), true)
	if !strings.Contains(f.PlainText(), "]/[ next/prev file (file 2 of 3)") {
		t.Fatalf("header:\n%s", f.PlainText())
	}
	v.HandleKey(plugin.KeyEvent{Key: "]"})
	v.HandleKey(plugin.KeyEvent{Key: "["})
	v.HandleKey(plugin.KeyEvent{Key: "g"})
	if len(steps) != 2 || steps[0] != 1 || steps[1] != -1 || opened != 20 {
		t.Fatalf("steps %v opened %d", steps, opened)
	}
}

func TestUJSyntaxColoursSurviveTheDiffTint(t *testing.T) {
	old := []string{"package main", "func a() {}"}
	cur := []string{"package main", "func b() {}"}
	v := New(Options{Old: old, New: cur, Line: -1, Language: "go"})
	f := frameOf(100, 8)
	v.Draw(f.Canvas(), true)
	rows := strings.Split(f.PlainText(), "\n")
	for y, l := range rows {
		x := strings.Index(l, "func b")
		if x < 0 {
			continue
		}
		kw, name := f.CellAt(x, y).Style, f.CellAt(x+5, y).Style
		if kw.FG == name.FG {
			t.Fatalf("keyword and name share a colour on the added row")
		}
		plain := New(Options{Old: old, New: cur, Line: -1})
		g := frameOf(100, 8)
		plain.Draw(g.Canvas(), true)
		if g.CellAt(x, y).Style.BG != kw.BG {
			t.Fatalf("highlighting changed the add background")
		}
		return
	}
	t.Fatalf("no added row:\n%s", f.PlainText())
}
