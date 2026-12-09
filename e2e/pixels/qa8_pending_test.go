package pixels

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestQuittingInTheMiddleOfAStrokeCanFinishIt(t *testing.T) {
	t.Parallel()
	tm := openCanvas(t, artNote, harness.Launch{})
	g := locate(t, tm)
	ax, ay := g.cell(0, 0)
	bx, by := g.cell(5, 0)
	tm.MouseDown(ax, ay, rig.MouseLeft)
	tm.MouseMove(bx, by)
	expectPixel(t, tm, g, 2, 0, red)
	tm.Press("ctrl+q")
	tm.WaitFor("Edit in progress")
	tm.ClickText("Finish Edit")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	if got := harness.ReadFile(t, artPath(tm)); !strings.Contains(got, "\nrrrrrr..\n") {
		t.Fatalf("the finished stroke was not saved:\n%s", got)
	}
}
