package git_test

import (
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func TestUJBackupSetUpToastSaysItPlainly(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	tm := s.open("a.md", harness.Launch{})
	tm.WaitFor("# A")
	runPalette(tm, "Backup: Set Up Backup")
	tm.WaitFor("1 note, 0 pictures in")
	tm.Press("enter")
	sc := tm.WaitFor("Backup enabled", 20*time.Second)
	if sc.Contains("git") {
		t.Fatalf("the set-up note talks about git:\n%s", sc.Text())
	}
	if log := s.git("log", "--format=%s"); strings.Count(log, "\n") != 1 {
		t.Fatalf("set-up made no single first backup:\n%s", log)
	}
}

func TestUJBackedUpNotesFolderStillHidesDeveloperItems(t *testing.T) {
	t.Parallel()
	s := newSandbox(t)
	s.write("a.md", "# A\n")
	tm := s.open("a.md", harness.Launch{Cols: 140, Rows: 40})
	tm.WaitFor("# A")
	runPalette(tm, "Backup: Set Up Backup")
	tm.WaitFor("1 note, 0 pictures in")
	tm.Press("enter")
	tm.WaitFor("Backup enabled", 20*time.Second)
	for menu, last := range map[string]string{"Tools": "Open Settings File", "Edit": "Paste"} {
		harness.ClickMenu(t, tm, menu)
		sc := tm.WaitFor(last)
		if sc.Contains("Language Server") || sc.Contains("LF/CRLF") || sc.Contains("Trust This Project") {
			t.Errorf("%s menu in a backed-up notes folder lists developer items:\n%s", menu, sc.Text())
		}
		tm.Press("esc")
		tm.WaitGone(last)
	}
}
