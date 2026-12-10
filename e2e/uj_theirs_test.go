package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJTheOutsideCopyHasOneNameEverywhere(t *testing.T) {
	t.Parallel()
	theirs := strings.Replace(rows, "plums", "PLUMS", 1)
	tm, _ := teammateChanged(t, theirs, func(tm *rig.Term) { editRow(tm, 3, " ripe") })
	s := tm.Screen()
	if !s.Contains("list.md was changed outside MDO") || s.Contains("another program") {
		t.Fatalf("dialog wording:\n%s", s.Text())
	}
	tm.ClickText("View Changes")
	tm.WaitFor("list.md · Theirs (from disk) → Yours")
	tm.Press("esc")
	tm.WaitFor("File changed on disk")
	tm.ClickText("Merge Both")
	tm.WaitFor("Theirs (from disk) → Yours")
	tm.Press("esc")
	tm.WaitGone("Theirs (from disk) → Yours")
	quitDiscardingAll(t, tm)
}
