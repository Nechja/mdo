package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const readOnlyFolder = "This folder can't be written to; changes stay"

func TestUJReadOnlyFolderSaysSoOnceAndPausesAutosave(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores permissions")
	}
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"plan.md": "plan\n", "notes.md": "notes\n"})
	for _, name := range []string{"plan.md", "notes.md"} {
		if err := os.Chmod(filepath.Join(dir, name), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	tm := start(t, launch{home: home, dir: dir, args: []string{"plan.md", "notes.md"}, config: "[autosave]\ndelay_ms = 250\n"})
	expectActive(tm, "notes.md", "notes")
	tm.Press("alt+1")
	expectActive(tm, "plan.md", "plan")
	tm.Type("a")
	tm.WaitFor(readOnlyFolder, slowWait)
	tm.ExpectText("open here")
	tm.ExpectNoText("Could not")
	tries := autosaveLogFailures(home)
	tm.Press("alt+2")
	expectActive(tm, "notes.md", "notes")
	tm.Type("b")
	tm.Press("alt+1")
	tm.Type("c")
	time.Sleep(1500 * time.Millisecond)
	if got := autosaveLogFailures(home); got != tries {
		t.Fatalf("autosave kept trying in a read-only folder: %d then %d", tries, got)
	}
	if n := len(tm.Screen().FindAll(readOnlyFolder)); n > 1 {
		t.Fatalf("%d read-only toasts", n)
	}
	tm.ExpectNoText("Could not")
	tm.Press("ctrl+s")
	tm.WaitFor(readOnlyFolder)
	tm.ExpectNoText("Could not")
	rowContains(tm, tabRow, "plan.md "+dirtyGlyph)
	rowContains(tm, tabRow, "notes.md "+dirtyGlyph)
	tm.Close()
}
