package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJEverydayCompareSharesTheGitDiffKeys(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"trip.md": proseNote})
	tm := start(t, launch{dir: dir, args: []string{"trip.md"}, cols: 180, rows: 30, config: autosaveOff})
	tm.WaitFor("Pack light.")
	editSunday(tm)
	runCompare(tm, "compare saved", "Compare with Saved Version")
	s := tm.WaitFor("trip.md · Saved → Now")
	for _, want := range []string{"change 1 of 1 · n/p next/prev", "g go to line", "t inline", "o open as tab", "y copy location", "b take back"} {
		if !s.Contains(want) {
			t.Fatalf("compare header lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("y")
	tm.WaitFor("Copied trip.md:3")
	tm.Press("g")
	tm.WaitGone("Saved → Now")
	tm.WaitFor("Alt+Left returns to the changes")
	tm.Press("alt+left")
	tm.WaitFor("trip.md · Saved → Now")
	tm.Press("o")
	tm.WaitGone("change 1 of 1")
	tm.WaitForFunc("the diff in a tab", func(s *rig.Screen) bool {
		return s.Contains("-We leave on Friday") && s.Contains("+We leave on Sunday")
	})
	quitDiscardingAll(t, tm)
}

func TestUJEditCompareHidesCompareWithBranchOutsideARepo(t *testing.T) {
	t.Parallel()
	tm, _ := proseVault(t)
	tm.ClickText("Edit")
	tm.WaitFor("Undo")
	tm.ClickText("Compare")
	s := tm.WaitFor("Compare with Another Note…")
	if strings.Contains(s.Text(), "Compare with Branch") {
		t.Fatalf("git-only entry shown outside a repo:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.Press("esc")
	quit(t, tm)
}
