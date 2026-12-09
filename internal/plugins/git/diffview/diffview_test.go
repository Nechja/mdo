package diffview

import (
	"strconv"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func kinds(rows []row) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteByte(" -+_~"[r.kind])
	}
	return b.String()
}

func TestInlineRowsListDeletionsBeforeInsertions(t *testing.T) {
	m := newModel([]string{"a", "b", "c", "d"}, []string{"a", "B", "B2", "c"}, false, false)
	rows := m.rows(false)
	if got := kinds(rows); got != " -++ -" {
		t.Fatalf("kinds %q", got)
	}
	if rows[1].oldNo != 2 || rows[2].newNo != 2 || rows[4].oldNo != 3 || rows[4].newNo != 4 {
		t.Fatalf("numbers %+v", rows)
	}
}

func TestSideBySidePadsTheShorterSide(t *testing.T) {
	m := newModel([]string{"a", "b", "c", "d"}, []string{"a", "B", "B2", "c"}, false, false)
	rows := m.rows(true)
	if len(rows) != 5 {
		t.Fatalf("rows %d", len(rows))
	}
	if rows[1].left.text != "b" || rows[1].right.text != "B" || rows[2].left.kind != filler || rows[2].right.text != "B2" {
		t.Fatalf("hunk rows %+v %+v", rows[1], rows[2])
	}
	if rows[3].left.no != 3 || rows[3].right.no != 4 || rows[4].left.text != "d" || rows[4].right.kind != filler {
		t.Fatalf("tail %+v %+v", rows[3], rows[4])
	}
}

func lines(n int, prefix string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = prefix + strconv.Itoa(i)
	}
	return out
}

func TestLongUnchangedRunsFoldAndExpand(t *testing.T) {
	old := lines(100, "l")
	cur := append([]string(nil), old...)
	cur[20], cur[50] = "x", "y"
	v := New(Options{Old: old, New: cur, Line: -1})
	v.width, v.height = 80, 20
	v.rebuild()
	folds := strings.Count(kinds(v.rows), "~")
	if folds != 3 {
		t.Fatalf("folds %d in %q", folds, kinds(v.rows))
	}
	at := strings.Index(kinds(v.rows), "~")
	if v.rows[at].folded != 20-foldContext || v.rows[at+foldContext+1].kind != deleted {
		t.Fatalf("folded %d", v.rows[at].folded)
	}
	if !v.expandFold(at) || strings.Count(kinds(v.rows), "~") != 2 || v.rows[0].newNo != 1 {
		t.Fatalf("expand %q", kinds(v.rows))
	}
}

func TestChangeNavigationWraps(t *testing.T) {
	if step(-1, 3, true) != 0 || step(-1, 3, false) != 2 || step(2, 3, true) != 0 || step(0, 3, false) != 2 || step(0, 0, true) != -1 {
		t.Fatal("step")
	}
	old := lines(100, "l")
	cur := append([]string(nil), old...)
	cur[10], cur[50], cur[90] = "a", "b", "c"
	v := New(Options{Old: old, New: cur, Line: -1})
	frame := draw.NewFrame(80, 12, theme.NewRegistry().GetOrDefault("trans-dark"), icons.New(icons.KindUnicode))
	v.Draw(frame.Canvas(), true)
	press := func(k string) {
		v.HandleKey(plugin.KeyEvent{Key: k})
		v.Draw(frame.Canvas(), true)
	}
	if v.change != 0 || !strings.Contains(frame.PlainText(), "change 1 of 3") {
		t.Fatalf("initial change %d:\n%s", v.change, frame.PlainText())
	}
	press("n")
	press("n")
	if v.change != 2 || !strings.Contains(frame.PlainText(), "c") {
		t.Fatalf("after two next: %d", v.change)
	}
	press("n")
	if v.change != 0 {
		t.Fatalf("wrap forward: %d", v.change)
	}
	press("p")
	if v.change != 2 || !strings.Contains(frame.PlainText(), "change 3 of 3") {
		t.Fatalf("wrap back: %d\n%s", v.change, frame.PlainText())
	}
}

func TestLayoutTextExpandsTabsAndClipsWideClusters(t *testing.T) {
	got := layoutText("a\tb", 0, 10)
	if len(got) != 5 || got[4].text != "b" || got[4].col != 4 {
		t.Fatalf("%+v", got)
	}
	got = layoutText("日本語", 1, 10)
	if got[0].text != " " || got[0].col != 0 || got[1].text != "本" || got[1].col != 1 {
		t.Fatalf("left clip %+v", got)
	}
	got = layoutText("日本語", 0, 3)
	if len(got) != 2 || got[1].text != " " || got[1].col != 2 {
		t.Fatalf("right clip %+v", got)
	}
}

func TestWordHighlightOnlyCoversTheChangedWord(t *testing.T) {
	v := New(Options{Old: []string{"the quick fox"}, New: []string{"the slow fox"}, Line: -1})
	th := theme.NewRegistry().GetOrDefault("trans-dark")
	frame := draw.NewFrame(60, 6, th, icons.New(icons.KindUnicode))
	v.Draw(frame.Canvas(), true)
	text := strings.Split(frame.PlainText(), "\n")
	y := -1
	for i, l := range text {
		if strings.Contains(l, "slow") {
			y = i
		}
	}
	if y < 0 {
		t.Fatalf("no inserted row:\n%s", frame.PlainText())
	}
	x := strings.Index(text[y], "slow")
	the := strings.Index(text[y], "the")
	if frame.CellAt(x, y).Style.BG == frame.CellAt(the, y).Style.BG {
		t.Fatal("changed word not emphasised")
	}
	if frame.CellAt(the, y).Style.BG == frame.CellAt(the, 5).Style.BG {
		t.Fatal("inserted row not tinted")
	}
}

func TestPlainAndBinaryAndIdentical(t *testing.T) {
	ic := icons.New(icons.KindUnicode)
	th := theme.NewRegistry().GetOrDefault("lesbian-light")
	for name, o := range map[string]Options{
		"plain":     {Plain: true, New: []string{"hello", "world"}},
		"binary":    {Binary: true},
		"identical": {Old: []string{"same"}, New: []string{"same"}, Line: -1},
	} {
		frame := draw.NewFrame(120, 10, th, ic)
		v := New(o)
		v.Draw(frame.Canvas(), true)
		out := frame.PlainText()
		want := map[string]string{"plain": "world", "binary": "Binary file", "identical": "No changes"}[name]
		if !strings.Contains(out, want) {
			t.Errorf("%s: %q missing:\n%s", name, want, out)
		}
	}
}

func TestSideBySideNeedsRoomAndReportsToggle(t *testing.T) {
	var got []bool
	v := New(Options{Old: []string{"a"}, New: []string{"b"}, Line: -1, SideBySide: true, OnLayout: func(s bool) { got = append(got, s) }})
	th := theme.NewRegistry().GetOrDefault("trans-dark")
	narrow := draw.NewFrame(80, 6, th, icons.New(icons.KindUnicode))
	v.Draw(narrow.Canvas(), true)
	if v.side {
		t.Fatal("side-by-side at 80 columns")
	}
	wide := draw.NewFrame(140, 6, th, icons.New(icons.KindUnicode))
	v.Draw(wide.Canvas(), true)
	if !v.side || !strings.Contains(wide.PlainText(), "│") {
		t.Fatalf("not side-by-side:\n%s", wide.PlainText())
	}
	v.HandleKey(plugin.KeyEvent{Key: "t"})
	v.Draw(wide.Canvas(), true)
	if v.side || len(got) != 1 || got[0] {
		t.Fatalf("toggle %v %v", v.side, got)
	}
}
