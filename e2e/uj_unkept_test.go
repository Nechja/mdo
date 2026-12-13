package e2e

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

const unkeptWarning = "Not saved: couldn't keep the earlier version"

func TestUJAutosaveSaysOnceWhenTheEarlierVersionCannotBeKept(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "mdo", "history"), "not a folder")
	dir := vaultWith(t, map[string]string{"plan.md": "plan\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"plan.md"}, env: noGit, config: "[autosave]\ndelay_ms = 250\n"})
	expectActive(tm, "plan.md", "plan")
	tm.Type("a")
	scr := tm.WaitFor(unkeptWarning, slowWait)
	if !scr.Contains("Save Anyway") || !scr.Contains("plan.md") {
		t.Fatalf("the warning names the note and offers to save anyway:\n%s", scr.Text())
	}
	x, y, _ := scr.Find(unkeptWarning)
	tm.Click(x, y)
	tm.WaitGone(unkeptWarning, 3*time.Second)
	tm.ExpectNoText("Earlier version not kept")
	tm.Type("b")
	tm.WaitStable(500 * time.Millisecond)
	tm.ExpectNoText(unkeptWarning)
	if got, _ := os.ReadFile(filepath.Join(dir, "plan.md")); string(got) != "plan\n" {
		t.Fatalf("autosave wrote over a file it could not keep: %q", got)
	}
	rowContains(tm, tabRow, "plan.md "+dirtyGlyph)
	tm.Press("ctrl+s")
	tm.WaitFor("Earlier version not kept")
	tm.WaitFor("Save Anyway")
	tm.Press("esc")
	tm.WaitGone("Earlier version not kept", 3*time.Second)
	if got, _ := os.ReadFile(filepath.Join(dir, "plan.md")); string(got) != "plan\n" {
		t.Fatalf("cancel still wrote: %q", got)
	}
	rowContains(tm, tabRow, "plan.md "+dirtyGlyph)
	tm.Close()
}
