package editor

import (
	"testing"

	"mdoffice/internal/core/layout"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

func inlineHints(line int) plugin.LineDecorations {
	if line != 0 {
		return plugin.LineDecorations{}
	}
	return plugin.LineDecorations{Inline: []plugin.InlineText{
		{Col: 7, Text: "b: ", Role: theme.TextMuted},
		{Col: 4, Text: "a:\t", Role: theme.TextMuted},
	}}
}

func TestInlineVirtualTextRenderingAndHitTesting(t *testing.T) {
	r := newRig(t, "foo(1, 2)\n0123456789abcdef", 30, 4, plain)
	r.e.SetHooks(Hooks{Decorate: inlineHints})
	r.draw()
	if got := r.row(0); got != "foo(a: 1, b: 2)" {
		t.Fatalf("row = %q", got)
	}
	if got := r.frame.CellAt(4, 0).Style.FG; got != r.style(theme.TextMuted).FG {
		t.Fatalf("virtual text colour = %+v", got)
	}
	if got := r.frame.CellAt(7, 0).Style.FG; got != r.style(theme.Text).FG {
		t.Fatalf("real text colour = %+v", got)
	}
	clicks := []struct{ x, col int }{{3, 3}, {4, 4}, {5, 4}, {6, 4}, {7, 4}, {8, 5}, {11, 7}, {13, 7}, {14, 8}, {20, 9}}
	for _, c := range clicks {
		if got := r.click(c.x, 0); got != at(0, c.col) {
			t.Errorf("click x=%d = %+v, want col %d", c.x, got, c.col)
		}
	}
	screen := []struct{ col, x int }{{3, 3}, {4, 4}, {5, 8}, {7, 10}, {8, 14}, {9, 15}}
	for _, c := range screen {
		r.buf.MoveTo(at(0, c.col), false)
		r.draw()
		r.wantScreenCursor(c.x, 0)
	}
	if r.buf.Text() != "foo(1, 2)\n0123456789abcdef" {
		t.Fatal("virtual text leaked into the buffer")
	}
}

func TestVerticalMovementAcrossInlineVirtualText(t *testing.T) {
	r := newRig(t, "foo(1, 2)\n0123456789abcdef", 30, 4, plain)
	r.e.SetHooks(Hooks{Decorate: inlineHints})
	r.buf.MoveTo(at(1, 8), false)
	r.exec(CursorUp)
	r.wantCursor(0, 5)
	r.wantScreenCursor(8, 0)
	r.exec(CursorDown)
	r.wantCursor(1, 8)
	r.buf.MoveTo(at(1, 5), false)
	r.exec(CursorUp)
	r.wantCursor(0, 4)
	r.exec(CursorDown)
	r.wantCursor(1, 5)
	r.buf.MoveTo(at(0, 9), false)
	r.exec(CursorDown)
	r.wantCursor(1, 15)
}

func TestInlineVirtualTextInWrappedLines(t *testing.T) {
	r := newRig(t, "aaaa bbbb cccc dddd\nxx", 21, 5, wrapped)
	r.e.SetHooks(Hooks{Decorate: func(line int) plugin.LineDecorations {
		if line != 0 {
			return plugin.LineDecorations{}
		}
		return plugin.LineDecorations{Inline: []plugin.InlineText{{Col: 5, Text: "hint ", Role: theme.TextMuted}}}
	}})
	r.draw()
	if r.row(0) != "aaaa hint bbbb cccc" || r.row(1) != "dddd" || r.row(2) != "xx" {
		t.Fatalf("frame = %q", r.frame.PlainText())
	}
	if got := r.click(2, 1); got != at(0, 17) {
		t.Fatalf("click on the wrapped row = %+v", got)
	}
	r.exec(CursorUp)
	r.wantCursor(0, 2)
	r.exec(CursorLineEnd)
	r.wantCursor(0, 14)
	r.wantScreenCursor(19, 0)
	r.exec(CursorLineEnd, CursorDown)
	r.wantCursor(1, 2)
}

func TestLineViewColumnMapping(t *testing.T) {
	inline := []plugin.InlineText{{Col: 2, Text: "<<"}, {Col: 2, Text: ">"}, {Col: 99, Text: "END"}, {Col: 0, Text: ""}, {Col: 5, Text: "é"}}
	v := newLineView("ab日c", inline, layout.Options{TabWidth: 4})
	if v.display != "ab<<>日écEND" {
		t.Fatalf("display = %q", v.display)
	}
	for col, want := range map[int]int{0: 0, 1: 1, 2: 2, 5: 8, 6: 11} {
		if got := v.displayCol(col); got != want {
			t.Errorf("displayCol(%d) = %d, want %d", col, got, want)
		}
		if got, virtual := v.bufferCol(want); got != col || (virtual != nil) != (col == 2 || col == 5 || col == 6) {
			t.Errorf("bufferCol(%d) = %d (virtual %v), want %d", want, got, virtual != nil, col)
		}
	}
	virtualCols := map[int]int{2: 2, 3: 2, 4: 2, 8: 5, 9: 5, 11: 6, 13: 6}
	for d, want := range virtualCols {
		if got, virtual := v.bufferCol(d); got != want || virtual == nil {
			t.Errorf("bufferCol(%d) = %d (virtual %v), want virtual at %d", d, got, virtual != nil, want)
		}
	}
	if got, virtual := v.bufferCol(5); got != 2 || virtual != nil {
		t.Errorf("first real cluster after virtual text = %d (virtual %v)", got, virtual != nil)
	}
	plainView := newLineView("abc", nil, layout.Options{TabWidth: 4})
	if plainView.inserts != nil || plainView.display != "abc" {
		t.Fatal("lines without inline text must not be augmented")
	}
}
