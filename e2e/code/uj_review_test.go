package code_test

import (
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func TestUJAltLeftReturnsToTheNoteAfterFollowingAPathLink(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"notes.md":  "# Notes\n\nSee ledger.go:4 for totals.\n",
		"ledger.go": "package ledger\n\n// totals\nfunc Total() int { return 0 }\n",
	})
	tm := harness.Start(t, harness.Launch{Cmd: binary, Dir: dir, Args: []string{".", "notes.md"}, Config: "[plugins.code]\nlanguage_servers = false\n"})
	sc := tm.WaitFor("See ledger.go")
	x, y, _ := sc.Find("ledger.go:4")
	tm.Click(x+2, y)
	tm.WaitCursor(x+2, y)
	tm.Press("ctrl+]")
	tm.WaitFor("func Total() int")
	tm.WaitForFunc("ledger.go at line 4", func(sc *rig.Screen) bool { return strings.Contains(harness.StatusLine(sc), "Ln 4,") })
	tm.Press("alt+left")
	tm.WaitForFunc("back in the note", func(sc *rig.Screen) bool {
		return sc.Contains("See ledger.go") && strings.Contains(harness.StatusLine(sc), "Ln 3,")
	})
}
