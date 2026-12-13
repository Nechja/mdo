package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

const readOnlyFolder = "This folder can't be written to; changes stay"

func lockFolder(t *testing.T, dir string, mode os.FileMode, files ...string) {
	t.Helper()
	for _, name := range files {
		if err := os.Chmod(filepath.Join(dir, name), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(dir, mode); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
}

func dismissReadOnly(tm *rig.Term) {
	scr := tm.WaitFor(readOnlyFolder, slowWait)
	x, y, _ := scr.Find(readOnlyFolder)
	tm.Click(x, y)
	tm.WaitGone(readOnlyFolder, 3*time.Second)
}

func TestUJReadOnlyFolderSaysSoOnceAndPausesAutosave(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"locked/plan.md": "plan\n", "shared/notes.md": "notes\n"})
	lockFolder(t, filepath.Join(dir, "locked"), 0o555, "plan.md")
	lockFolder(t, filepath.Join(dir, "shared"), 0o575, "notes.md")
	tm := start(t, launch{home: home, dir: dir, args: []string{"locked/plan.md", "shared/notes.md"}, config: "[autosave]\ndelay_ms = 250\n"})
	expectActive(tm, "shared/notes.md", "notes")
	tm.Press("alt+1")
	expectActive(tm, "locked/plan.md", "plan")
	tm.Type("a")
	dismissReadOnly(tm)
	tm.ExpectNoText("Could not")
	tm.Press("alt+2")
	expectActive(tm, "shared/notes.md", "notes")
	tm.Type("b")
	dismissReadOnly(tm)
	tm.ExpectNoText("Could not")
	tries := autosaveLogFailures(home)
	tm.Type("c")
	tm.Press("alt+1")
	tm.Type("d")
	tm.WaitStable(500 * time.Millisecond)
	if got := autosaveLogFailures(home); got != tries {
		t.Fatalf("autosave kept trying in a read-only folder: %d then %d", tries, got)
	}
	tm.ExpectNoText(readOnlyFolder)
	tm.ExpectNoText("Could not")
	tm.Press("ctrl+s")
	tm.WaitFor(readOnlyFolder)
	tm.ExpectNoText("Could not")
	rowContains(tm, tabRow, "plan.md "+dirtyGlyph)
	rowContains(tm, tabRow, "notes.md "+dirtyGlyph)
	tm.Close()
}

func TestUJReadOnlyFolderResumesAutosaveOnceWritable(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	dir := vaultWith(t, map[string]string{"locked/plan.md": "plan\n"})
	locked := filepath.Join(dir, "locked")
	lockFolder(t, locked, 0o555, "plan.md")
	tm := start(t, launch{dir: dir, args: []string{"locked/plan.md"}, config: "[autosave]\ndelay_ms = 250\n"})
	expectActive(tm, "locked/plan.md", "plan")
	tm.Type("a")
	tm.WaitFor(readOnlyFolder, slowWait)
	if err := os.Chmod(locked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(locked, "plan.md"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitFileContains(t, filepath.Join(locked, "plan.md"), "aplan")
	tm.WaitFor("Autosave is back on", slowWait)
	tabClean(tm, "plan.md")
	tm.Close()
}
