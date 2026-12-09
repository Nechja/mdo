package editor

import (
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

func TestClickHitTesting(t *testing.T) {
	r := newRig(t, "\tab\n日本語x\n\nlast", 30, 8, plain)
	cases := []struct {
		x, y int
		want buffer.Pos
	}{
		{1, 0, at(0, 0)},
		{2, 0, at(0, 1)},
		{4, 0, at(0, 1)},
		{5, 0, at(0, 2)},
		{20, 0, at(0, 3)},
		{0, 1, at(1, 0)},
		{1, 1, at(1, 3)},
		{2, 1, at(1, 3)},
		{3, 1, at(1, 6)},
		{6, 1, at(1, 9)},
		{9, 2, at(2, 0)},
		{2, 3, at(3, 2)},
		{2, 6, at(3, 4)},
	}
	for _, c := range cases {
		if got := r.click(c.x, c.y); got != c.want {
			t.Errorf("click (%d,%d) = %+v, want %+v", c.x, c.y, got, c.want)
		}
	}
	r.click(4, 0)
	r.mouse(draw.MouseEvent{X: 2, Y: 1, Action: draw.MousePress, Button: draw.ButtonLeft, Clicks: 1, Shift: true})
	r.wantSelection(at(0, 1), at(1, 3))
}

func TestClickOnWrappedRowsAndHangingIndent(t *testing.T) {
	r := newRig(t, "aaaa bbbb cccc dddd eeee ffff\n- aaaa bbbb cccc dddd eeee", 21, 6, wrapped)
	if got := r.row(3); got != "  dddd eeee" {
		t.Fatalf("frame = %q", r.frame.PlainText())
	}
	if got := r.click(5, 1); got != at(0, 25) {
		t.Errorf("click on the second row = %+v", got)
	}
	if got := r.click(18, 1); got != at(0, 29) {
		t.Errorf("click past the end of the last row = %+v", got)
	}
	if got := r.click(3, 3); got != at(1, 18) {
		t.Errorf("click on a hanging row = %+v", got)
	}
	if got := r.click(0, 3); got != at(1, 17) {
		t.Errorf("click inside the hanging indent = %+v", got)
	}
	r.wantScreenCursor(2, 3)
}

func TestDoubleClickDragSelectsWholeWords(t *testing.T) {
	r := newRig(t, "alpha beta gamma delta", 40, 3, plain)
	r.press(7, 0, 2)
	r.wantSelection(at(0, 6), at(0, 10))
	r.dragTo(13, 0)
	r.wantSelection(at(0, 6), at(0, 16))
	r.dragTo(8, 0)
	r.wantSelection(at(0, 6), at(0, 10))
	r.dragTo(1, 0)
	r.wantSelection(at(0, 10), at(0, 0))
	r.release(1, 0)
	r.dragTo(20, 0)
	r.wantSelection(at(0, 10), at(0, 0))
}

func TestTripleClickDragSelectsWholeLines(t *testing.T) {
	r := newRig(t, "zero\none\ntwo\nthree\nfour", 40, 8, plain)
	r.press(2, 1, 3)
	r.wantSelection(at(1, 0), at(1, 3))
	r.dragTo(1, 3)
	r.wantSelection(at(1, 0), at(3, 5))
	r.dragTo(30, 0)
	r.wantSelection(at(1, 3), at(0, 0))
	r.dragTo(0, 7)
	r.wantSelection(at(1, 0), at(4, 4))
}

func TestLineNumberClicksSelectLines(t *testing.T) {
	r := newRig(t, "zero\none\ntwo\nthree\nfour", 40, 8, func(c *Config) { c.Wrap = false })
	r.press(2, 1, 1)
	r.wantSelection(at(1, 0), at(2, 0))
	r.dragTo(2, 2)
	r.wantSelection(at(1, 0), at(3, 0))
	r.dragTo(2, 0)
	r.wantSelection(at(2, 0), at(0, 0))
	r.release(2, 0)
	r.mouse(draw.MouseEvent{X: 1, Y: 3, Action: draw.MousePress, Button: draw.ButtonLeft, Clicks: 1, Shift: true})
	r.wantSelection(at(1, 0), at(4, 0))
	r.release(1, 3)
	if got := r.click(7, 2); got != at(2, 2) {
		t.Fatalf("text click next to the gutter = %+v", got)
	}
}

func TestDragBeyondTheEdgeAutoScrolls(t *testing.T) {
	r := newRig(t, numbered(100), 30, 10, plain)
	r.press(2, 5, 1)
	r.dragTo(2, 9)
	if r.e.AutoScrolling() {
		t.Fatal("no auto scroll while the pointer is inside")
	}
	r.dragTo(2, 10)
	if !r.e.AutoScrolling() {
		t.Fatal("pointer below the view must auto scroll")
	}
	r.e.AutoScrollTick()
	if r.e.ScrollTop() != 1 {
		t.Fatalf("one row past the edge scrolls one row, top = %d", r.e.ScrollTop())
	}
	r.wantSelection(at(5, 2), at(10, 2))
	r.dragTo(2, 30)
	r.e.AutoScrollTick()
	r.e.AutoScrollTick()
	if r.e.ScrollTop() != 7 {
		t.Fatalf("far past the edge scrolls three rows per tick, top = %d", r.e.ScrollTop())
	}
	r.wantSelection(at(5, 2), at(16, 2))
	r.dragTo(2, -2)
	r.e.AutoScrollTick()
	if r.e.ScrollTop() != 5 {
		t.Fatalf("dragging above scrolls up, top = %d", r.e.ScrollTop())
	}
	r.wantSelection(at(5, 2), at(5, 2))
	r.release(2, -2)
	if r.e.AutoScrolling() {
		t.Fatal("release must stop auto scrolling")
	}
	top := r.e.ScrollTop()
	r.e.AutoScrollTick()
	if r.e.ScrollTop() != top {
		t.Fatal("tick after release must not scroll")
	}
}

func TestDragPastTheRightEdgeScrollsHorizontally(t *testing.T) {
	r := newRig(t, "0123456789abcdefghijklmnopqrstuvwxyz\nshort", 11, 4, plain)
	r.press(1, 0, 1)
	r.dragTo(12, 0)
	if !r.e.AutoScrolling() {
		t.Fatal("pointer right of the view must auto scroll")
	}
	r.e.AutoScrollTick()
	if r.e.left != 3 {
		t.Fatalf("left = %d", r.e.left)
	}
	r.wantSelection(at(0, 1), at(0, 12))
	for i := 0; i < 40; i++ {
		r.e.AutoScrollTick()
	}
	if r.e.left != 27 {
		t.Fatalf("horizontal scrolling must stop at the end of the longest visible line, left = %d", r.e.left)
	}
	r.wantSelection(at(0, 1), at(0, 36))
}

func TestWheelScrollsWithoutMovingTheCursor(t *testing.T) {
	r := newRig(t, numbered(100)+"\n"+"0123456789abcdefghijklmnopqrstuvwxyz", 12, 10, plain)
	wheel := func(dx, dy int, shift bool) {
		r.mouse(draw.MouseEvent{X: 3, Y: 3, Action: draw.MouseWheel, WheelX: dx, WheelY: dy, Shift: shift})
	}
	wheel(0, 2, false)
	if r.e.ScrollTop() != 6 {
		t.Fatalf("top = %d", r.e.ScrollTop())
	}
	r.wantCursor(0, 0)
	wheel(0, -1, false)
	if r.e.ScrollTop() != 3 {
		t.Fatalf("top = %d", r.e.ScrollTop())
	}
	wheel(0, 1, true)
	if r.e.ScrollTop() != 3 || r.e.left != 0 {
		t.Fatalf("lines of 7 cells fit: nothing to scroll sideways, left = %d", r.e.left)
	}
	r.e.ScrollBy(1000)
	r.draw()
	wheel(0, 1, true)
	if r.e.left != 3 || r.row(9) != "3456789abcd#" {
		t.Fatalf("shift+wheel scrolls sideways: left = %d row %q", r.e.left, r.row(9))
	}
	wheel(-1, 0, false)
	if r.e.left != 0 {
		t.Fatalf("WheelX scrolls back, left = %d", r.e.left)
	}
}

func TestScrollbarClicksAndDragsScroll(t *testing.T) {
	r := newRig(t, numbered(100), 30, 10, plain)
	r.press(29, 5, 1)
	r.release(29, 5)
	if r.e.ScrollTop() != 10 {
		t.Fatalf("track click pages down, top = %d", r.e.ScrollTop())
	}
	r.press(29, 1, 1)
	r.dragTo(29, 9)
	if r.e.ScrollTop() != 90 {
		t.Fatalf("dragging the thumb to the bottom shows the end, top = %d", r.e.ScrollTop())
	}
	r.release(29, 9)
	r.wantCursor(0, 0)
}

func TestClickAndContextHooks(t *testing.T) {
	r := newRig(t, "see [[note]] here\nsecond", 30, 5, plain)
	var clicked, menu []any
	var clickPos, menuPos buffer.Pos
	consume := true
	r.e.SetHooks(Hooks{
		Decorate: func(line int) plugin.LineDecorations {
			if line != 0 {
				return plugin.LineDecorations{}
			}
			return plugin.LineDecorations{Spans: []plugin.SpanDecoration{
				{Start: 4, End: 12, Role: theme.MDWikilink, Tag: "note"},
				{Start: 0, End: 17, Role: theme.Text},
				{Start: 6, End: 10, Role: theme.Text, Tag: 7},
			}}
		},
		Click: func(pos buffer.Pos, e draw.MouseEvent, tags []any) bool {
			clickPos, clicked = pos, tags
			return consume
		},
		ContextMenu: func(pos buffer.Pos, e draw.MouseEvent, tags []any) { menuPos, menu = pos, tags },
	})
	r.draw()
	r.click(1, 1)
	if clicked != nil {
		t.Fatal("a plain click must not reach the click hook")
	}
	r.mouse(draw.MouseEvent{X: 7, Y: 0, Action: draw.MousePress, Button: draw.ButtonLeft, Clicks: 1, Ctrl: true})
	if clickPos != at(0, 7) || len(clicked) != 2 || clicked[0] != "note" || clicked[1] != 7 {
		t.Fatalf("click hook got %+v %v", clickPos, clicked)
	}
	r.wantCursor(1, 1)
	consume = false
	r.press(7, 0, 2)
	r.wantSelection(at(0, 6), at(0, 10))
	r.release(7, 0)

	r.mouse(draw.MouseEvent{X: 8, Y: 0, Action: draw.MousePress, Button: draw.ButtonRight, Clicks: 1})
	if menuPos != at(0, 8) || len(menu) != 2 {
		t.Fatalf("context hook got %+v %v", menuPos, menu)
	}
	r.wantSelection(at(0, 6), at(0, 10))
	r.mouse(draw.MouseEvent{X: 2, Y: 1, Action: draw.MousePress, Button: draw.ButtonRight, Clicks: 1})
	if menuPos != at(1, 2) || menu != nil {
		t.Fatalf("context hook got %+v %v", menuPos, menu)
	}
	r.wantSelection(at(1, 2), at(1, 2))
}

func TestHoverReportsWhetherThePointerIsOnText(t *testing.T) {
	r := newRig(t, "abc", 30, 5, plain)
	type report struct {
		pos    buffer.Pos
		onText bool
		sx, sy int
	}
	var got []report
	r.e.SetHooks(Hooks{Hover: func(pos buffer.Pos, onText bool, e draw.MouseEvent) {
		got = append(got, report{pos, onText, e.ScreenX, e.ScreenY})
	}})
	r.draw()
	hover := func(x, y int) { r.mouse(draw.MouseEvent{X: x, Y: y, Action: draw.MouseHover}) }
	hover(1, 0)
	hover(10, 0)
	hover(1, 3)
	hover(29, 0)
	want := []report{{at(0, 1), true, 1, 0}, {at(0, 3), false, 10, 0}, {at(0, 3), false, 1, 3}}
	if len(got) != 4 || got[0] != want[0] || got[1] != want[1] || got[2] != want[2] || got[3].onText {
		t.Fatalf("hover reports = %+v", got)
	}
}
