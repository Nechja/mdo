package e2e

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUJR8CopyWithoutASystemClipboardSaysWhereTheTextWent(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"hosts.md": "web01 10.0.0.4\ndb01 10.0.0.9\n"})
	tm := start(t, launch{dir: dir, args: []string{"hosts.md"}, cols: 80, rows: 24, config: autosaveOff})
	tm.WaitFor("web01")
	tm.Press("shift+end", "ctrl+c")
	tm.ExpectClipboard("web01 10.0.0.4")
	sc := tm.WaitFor("no system clipboard")
	if !strings.Contains(sc.Text(), "terminal") {
		t.Fatalf("the copy notice should say the text went to the terminal:\n%s", sc.Text())
	}
	tm.Press("end", "ctrl+v")
	tm.WaitFor("web01 10.0.0.4web01 10.0.0.4")
	quit2(t, tm, dontSave)
}

func TestUJR8MenuLettersOnlySelectAndEnterRuns(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"CONTRIBUTING.md": "# How to help\n", "notes/Plan.md": "plan\n"})
	tm := start(t, launch{dir: dir, args: []string{"CONTRIBUTING.md"}, cols: 80, rows: 24, config: autosaveOff})
	tm.WaitFor("How to help")
	tm.Press("alt+f")
	tm.WaitFor("Save As")
	tm.Type("m")
	sc := tm.WaitFor("Move File")
	tm.Type("w")
	tm.WaitStable(300 * time.Millisecond)
	if !tm.Screen().Contains("Save As") {
		t.Fatalf("typing letters in a menu must not run an item:\n%s\n%s", sc.Text(), tm.Screen().Text())
	}
	expectFile(t, filepath.Join(dir, "CONTRIBUTING.md"), "# How to help\n")
	tm.Press("esc")
	tm.WaitGone("Save As")
	tm.Press("alt+f")
	tm.WaitFor("Save As")
	tm.Type("m")
	tm.WaitFor("Move File")
	tm.Press("enter")
	tm.WaitGone("Save As")
	tm.WaitFor("Move")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJR8AltDigitSwitchesTabsEvenFromTheFileTree(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"alpha.md": "first file\n", "beta.md": "second file\n", "gamma.md": "third file\n"})
	tm := start(t, launch{dir: dir, args: []string{"alpha.md", "beta.md", "gamma.md"}, cols: 80, rows: 24, config: autosaveOff})
	tm.WaitFor("third file")
	tm.Press("alt+1")
	tm.WaitFor("first file")
	tm.Press("ctrl+e")
	tm.WaitStable(200 * time.Millisecond)
	tm.Press("alt+2")
	tm.WaitFor("second file")
	tm.Press("alt+3")
	tm.WaitFor("third file")
	tm.Press("alt+9")
	tm.WaitStable(200 * time.Millisecond)
	if !tm.Screen().Contains("third file") {
		t.Fatalf("Alt+9 with three tabs should do nothing:\n%s", tm.Screen().Text())
	}
	quit(t, tm)
}
