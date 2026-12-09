package editor

import (
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
)

func TestRevealKeepsScrollOffWithoutWrap(t *testing.T) {
	r := newRig(t, numbered(100), 30, 10, plain)
	r.repeat(CursorDown, 20)
	if r.e.ScrollTop() != 14 {
		t.Fatalf("top after 20 downs = %d, want 14", r.e.ScrollTop())
	}
	r.wantScreenCursor(0, 6)
	r.repeat(CursorUp, 10)
	if r.e.ScrollTop() != 7 {
		t.Fatalf("top after 10 ups = %d, want 7", r.e.ScrollTop())
	}
	r.repeat(CursorUp, 50)
	r.wantScreenCursor(0, 0)
	r.exec(CursorDocEnd)
	if r.e.ScrollTop() != 90 {
		t.Fatalf("top at the end = %d, want 90", r.e.ScrollTop())
	}
	r.wantScreenCursor(7, 9)
}

func TestRevealKeepsScrollOffWithWrap(t *testing.T) {
	line := "aaaa bbbb cccc dddd eeee ffff gggg hhhh"
	r := newRig(t, strings.Repeat(line+"\n", 30), 21, 10, wrapped)
	if got := r.row(1); got != "eeee ffff gggg hhhh" {
		t.Fatalf("second display row = %q", got)
	}
	r.repeat(CursorDown, 15)
	r.wantCursor(7, 20)
	r.wantScreenCursor(0, 6)
	if r.e.ScrollTop() != 4 || r.e.topRow != 1 {
		t.Fatalf("top = line %d row %d, want line 4 row 1", r.e.ScrollTop(), r.e.topRow)
	}
	if got := r.row(0); got != "eeee ffff gggg hhhh" {
		t.Fatalf("view must start inside line 4: %q", got)
	}
	r.repeat(CursorUp, 12)
	r.wantCursor(1, 20)
	r.wantScreenCursor(0, 3)
}

func TestScrollOffShrinksInTinyViewports(t *testing.T) {
	r := newRig(t, numbered(50), 20, 2, plain)
	r.repeat(CursorDown, 10)
	r.wantScreenCursor(0, 1)
	r = newRig(t, numbered(50), 20, 1, plain)
	r.repeat(CursorDown, 10)
	r.wantScreenCursor(0, 0)
}

func TestRevealCentersAndLeavesTheCursorAlone(t *testing.T) {
	r := newRig(t, numbered(100), 30, 11, plain)
	r.e.Reveal(at(50, 0), true)
	r.draw()
	if r.e.ScrollTop() != 45 {
		t.Fatalf("centred top = %d, want 45", r.e.ScrollTop())
	}
	r.wantCursor(0, 0)
	if r.frame.Cursor().Visible {
		t.Fatal("cursor is out of view and must be hidden")
	}
	if _, _, ok := r.e.CursorScreen(); ok {
		t.Fatal("CursorScreen must report the cursor as out of view")
	}
	if x, y, ok := r.e.ScreenPos(at(50, 2)); !ok || x != 2 || y != 5 {
		t.Fatalf("ScreenPos = %d,%d,%v", x, y, ok)
	}
}

func TestRevealBeforeFirstDrawIsApplied(t *testing.T) {
	buf := buffer.NewFromBytes([]byte(numbered(100)), buffer.Options{})
	e := New(buf, nil)
	buf.MoveTo(at(60, 0), false)
	e.RevealCursor()
	r := &rig{t: t, e: e, buf: buf, th: newRig(t, "", 1, 1, nil).th, w: 30, h: 10}
	r.draw()
	if !r.frame.Cursor().Visible {
		t.Fatalf("cursor not revealed on the first frame, top = %d", e.ScrollTop())
	}
}

func TestPageMovementWithoutWrap(t *testing.T) {
	lines := make([]string, 40)
	for i := range lines {
		lines[i] = "ab"
		if i%9 == 0 {
			lines[i] = "0123456789"
		}
	}
	r := newRig(t, strings.Join(lines, "\n"), 30, 10, plain)
	r.buf.MoveTo(at(0, 8), false)
	r.exec(CursorDown)
	r.wantCursor(1, 2)
	r.exec(CursorPageDown)
	r.wantCursor(10, 2)
	r.repeat(CursorDown, 8)
	r.wantCursor(18, 8)
	r.exec(CursorPageUp)
	r.wantCursor(9, 8)
	r.exec(SelectPageDown)
	r.wantSelection(at(9, 8), at(18, 8))
	r.exec(CursorPageUp, CursorPageUp)
	r.wantCursor(0, 0)
	if r.e.Exec(CursorPageUp) {
		t.Fatal("page up at the top must report that nothing happened")
	}
}

func TestPageMovementUsesDisplayRowsWhenWrapping(t *testing.T) {
	word := "abcd "
	r := newRig(t, strings.Repeat(word, 80)+"\nnext", 21, 10, wrapped)
	r.buf.MoveTo(at(0, 2), false)
	r.exec(CursorPageDown)
	r.wantCursor(0, 9*20+2)
	r.exec(CursorDown)
	r.wantCursor(0, 10*20+2)
	r.exec(CursorPageUp, CursorUp)
	r.wantCursor(0, 2)
}

func TestVerticalMovementKeepsStickyCellAcrossWideAndWrappedRows(t *testing.T) {
	r := newRig(t, "0123456789\n日本語\n\n0123456789", 30, 10, wrapped)
	r.buf.MoveTo(at(0, 5), false)
	r.exec(CursorDown)
	r.wantCursor(1, 6)
	r.exec(CursorDown)
	r.wantCursor(2, 0)
	r.exec(CursorDown)
	r.wantCursor(3, 5)
}

func TestHorizontalScrollWithWideCharacters(t *testing.T) {
	r := newRig(t, strings.Repeat("日本語", 4)+"\nshort", 11, 4, plain)
	r.repeat(CursorRight, 7)
	if r.e.left != 9 {
		t.Fatalf("left = %d, want 9", r.e.left)
	}
	r.wantScreenCursor(5, 0)
	if c := r.frame.CellAt(0, 0); c.Text != " " || c.Width != 1 {
		t.Fatalf("a wide character cut by the left edge must render as a space, got %+v", c)
	}
	if c := r.frame.CellAt(1, 0); c.Text != "語" || c.Width != 2 {
		t.Fatalf("first whole character = %+v", c)
	}
	if got := r.row(1); got != "" {
		t.Fatalf("short line must be scrolled out, got %q", got)
	}
	if pos := r.click(3, 0); pos != at(0, 18) {
		t.Fatalf("click on the left half of a wide char in a scrolled row = %+v", pos)
	}
	if pos := r.click(4, 0); pos != at(0, 21) {
		t.Fatalf("click on the right half of a wide char in a scrolled row = %+v", pos)
	}
	r.exec(CursorLineStart)
	if r.e.left != 0 {
		t.Fatalf("left after home = %d", r.e.left)
	}
}

func TestHomeAndEndWorkOnDisplayRows(t *testing.T) {
	r := newRig(t, "  aaaa bbbb cccc dd eeee ffff", 21, 5, wrapped)
	if got := r.row(1); got != "  eeee ffff" {
		t.Fatalf("rows = %q", r.frame.PlainText())
	}
	r.buf.MoveTo(at(0, 4), false)
	r.exec(CursorLineEnd)
	r.wantCursor(0, 19)
	r.exec(CursorLineEnd)
	r.wantCursor(0, 29)
	r.buf.MoveTo(at(0, 25), false)
	r.exec(CursorLineStart)
	r.wantCursor(0, 20)
	r.wantScreenCursor(2, 1)
	r.exec(CursorLineStart)
	r.wantCursor(0, 2)
	r.exec(CursorLineStart)
	r.wantCursor(0, 0)
}

func TestScrollByLeavesTheCursorBehind(t *testing.T) {
	r := newRig(t, numbered(100), 30, 10, plain)
	r.e.ScrollBy(25)
	r.draw()
	r.wantCursor(0, 0)
	if r.e.ScrollTop() != 25 || r.frame.Cursor().Visible {
		t.Fatalf("top = %d, cursor %+v", r.e.ScrollTop(), r.frame.Cursor())
	}
	r.e.ScrollBy(1000)
	if r.e.ScrollTop() != 90 {
		t.Fatalf("scrolling stops with the last line at the bottom, top = %d", r.e.ScrollTop())
	}
	if !r.e.Exec(ScrollLineUp) || r.e.ScrollTop() != 89 {
		t.Fatalf("scroll-line-up top = %d", r.e.ScrollTop())
	}
	r.e.SetScrollTop(0)
	if r.e.Exec(ScrollLineUp) {
		t.Fatal("scrolling up at the top must report that nothing happened")
	}
}

func TestResizeKeepsAVisibleCursorVisible(t *testing.T) {
	r := newRig(t, numbered(100), 30, 30, plain)
	r.repeat(CursorDown, 20)
	r.h = 6
	r.draw()
	if !r.frame.Cursor().Visible {
		t.Fatal("cursor lost after shrinking the viewport")
	}
}

func TestNoPanicForAnyCanvasSize(t *testing.T) {
	text := "# Title\n\n- item with a long tail of words that wraps\n\t日本語 mixed 👨‍👩‍👧 text\n```go\nfunc main() {}\n```\n"
	for _, tweak := range []func(*Config){plain, wrapped, nil, func(c *Config) { c.WrapColumn = 3; c.ShowWhitespace = true }} {
		for w := 0; w <= 9; w++ {
			for h := 0; h <= 4; h++ {
				r := newRig(t, text, w, h, tweak)
				r.exec(SelectAll, CursorDocEnd, CursorPageUp, CursorLineEnd, CursorLineStart, SelectLine)
				r.press(w/2, h/2, 2)
				r.dragTo(w+3, h+3)
				r.e.AutoScrollTick()
				r.release(0, 0)
				r.e.PosAtScreen(w, h)
				r.e.Reveal(at(3, 2), true)
				r.draw()
			}
		}
	}
}

func TestTogglingWrapKeepsTheCursorInView(t *testing.T) {
	long := strings.Repeat("word ", 40)
	r := newRig(t, long+"\n"+numbered(40), 20, 6, wrapped)
	r.exec(CursorLineEnd)
	r.exec(CursorLineEnd)
	r.draw()
	cfg := r.e.Config()
	cfg.Wrap = false
	r.e.SetConfig(cfg)
	r.draw()
	if !r.frame.Cursor().Visible {
		t.Fatal("turning wrap off left the cursor outside the view")
	}
	r.repeat(CursorDown, 3)
	r.draw()
	cfg.Wrap = true
	r.e.SetConfig(cfg)
	r.draw()
	if !r.frame.Cursor().Visible {
		t.Fatal("turning wrap on pushed the cursor below the view")
	}
}
