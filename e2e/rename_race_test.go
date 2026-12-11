package e2e

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSidebarRenameRefusesAFileThatAppearsWhileThePromptIsOpen(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	dir := tm.Dir()
	long := readFile(t, filepath.Join(dir, "Long.md"))
	tm.Press("ctrl+e", "end", "up", "up", "f2")
	tm.WaitFor("New name for Long.md")
	tm.Press("ctrl+a")
	tm.Type("Plan.md")
	tm.ExpectNoText("Plan.md already exists")
	outside := "# Plan\n\nwritten by another program\n"
	if err := os.WriteFile(filepath.Join(dir, "Plan.md"), []byte(outside), 0o644); err != nil {
		t.Fatal(err)
	}
	tm.Press("enter")
	tm.WaitFor("Plan.md already exists")
	tm.ExpectText("New name for Long.md")
	expectFile(t, filepath.Join(dir, "Long.md"), long)
	expectFile(t, filepath.Join(dir, "Plan.md"), outside)
	tm.Press("escape")
	tm.WaitGone("New name for Long.md")
	expectFile(t, filepath.Join(dir, "Long.md"), long)
	expectFile(t, filepath.Join(dir, "Plan.md"), outside)
	quit(t, tm)
}
