package links_test

import (
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

const qa2HoverQuiet = 900 * time.Millisecond

func TestQA2NoLinkHoverCardWhileACompletionIsOpen(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Cols: 60, Rows: 16, Config: bare("paper")})
	tm.Press("ctrl+end")
	tm.Type("\n[[Com")
	tm.WaitFor("▪ Compost")
	x, y := find(t, tm.Screen(), "[[Greenhouse]]")
	tm.MouseMove(x+3, y)
	tm.WaitStable(qa2HoverQuiet)
	tm.ExpectText("▪ Compost")
	tm.ExpectNoText("Note not found")
	tm.Press("esc")
	tm.WaitGone("▪ Compost")
	tm.MouseMove(x+4, y)
	tm.WaitFor("Note not found")
}
