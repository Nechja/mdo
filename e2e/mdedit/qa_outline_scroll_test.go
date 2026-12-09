package mdedit_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestGoToHeadingEscRestoresTheExactScrollOffset(t *testing.T) {
	t.Parallel()
	e := open(t, longDoc(), harness.Launch{})
	e.goTo(100, 3)
	centred := e.Screen().Cursor
	e.Wheel(e.x+10, e.y+5, 1)
	scrolled := e.WaitForFunc("the wheel to move the cursor line off its centred row", func(s *rig.Screen) bool {
		return s.CursorVisible && s.Cursor.Y != centred.Y
	})
	top := e.textOf(scrolled, 0)

	for _, browse := range [][]string{{"down", "down", "down"}, {"up", "up", "up"}, {"down", "up", "up", "up", "down", "down", "down"}} {
		e.openGoToHeading(func() { e.Press("alt+m") })
		e.Press(browse...)
		e.Press("esc")
		e.WaitGone("Type to filter headings")
		e.at(100, 3)
		e.WaitForFunc("the view to return to the exact scroll offset", func(s *rig.Screen) bool {
			return e.textOf(s, 0) == top && s.CursorVisible && s.Cursor == scrolled.Cursor
		})
	}
	e.Type("X")
	e.WaitFor("liXne 100")
	if got := e.textOf(e.Screen(), 0); got != top {
		t.Fatalf("typing after the restore scrolled the view: first row %q, want %q", got, top)
	}
	e.discard()
}
