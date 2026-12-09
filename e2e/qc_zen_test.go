package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func zenTextColumn(t *testing.T, tm *rig.Term, want int) {
	t.Helper()
	tm.WaitForFunc("the zen text to start at column "+itoa(want), func(s *rig.Screen) bool {
		x, _, ok := s.Find("ZENSTART")
		return ok && x == want
	})
}

func TestQCZenModeIsWideAndCanBeWidenedAndNarrowedLive(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	writeFile(t, filepath.Join(dir, "z.md"), "ZENSTART "+strings.Repeat("word ", 80)+"\n")
	tm := start(t, launch{home: home, dir: dir, args: []string{"z.md"}, cols: 200, rows: 40})
	tm.WaitFor("ZENSTART")
	tm.Press("f11")
	tm.WaitGone("File")
	zenTextColumn(t, tm, 30+5)
	tm.SnapshotPNG("zen-200")
	tm.Press("ctrl+alt+right")
	zenTextColumn(t, tm, 26+5)
	chromeWaitConfig(t, tm, "zen_width = 148")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("narrow zen")
	tm.WaitFor("View: Narrow Zen Mode")
	tm.Press("enter")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("narrow zen")
	tm.WaitFor("View: Narrow Zen Mode")
	tm.Press("enter")
	zenTextColumn(t, tm, 34+5)
	chromeWaitConfig(t, tm, "zen_width = 132")
	quit(t, tm)

	again := start(t, launch{home: home, dir: dir, args: []string{"z.md"}, cols: 200, rows: 40})
	again.WaitFor("ZENSTART")
	again.Press("f11")
	again.WaitGone("File")
	zenTextColumn(t, again, 34+5)
	quit(t, again)
}
