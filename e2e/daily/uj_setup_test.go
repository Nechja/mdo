package daily_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func vaultWithOldDailyNotes(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, day := range []string{"01-11-2026", "02-11-2026", "03-11-2026", "16-11-2026", "17-11-2026"} {
		harness.WriteFile(t, filepath.Join(dir, "Daily", day+".md"), "# "+day+"\n")
	}
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	return dir
}

func TestUJSetupTodaysNoteOffersTheExistingDailyFolder(t *testing.T) {
	t.Parallel()
	dir, home := vaultWithOldDailyNotes(t), t.TempDir()
	tm := start(t, harness.Launch{Dir: dir, Home: home, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor("Use Daily/ (5 notes, DD-MM-YYYY)?")
	tm.ExpectText("Keep journal/")
	tm.Press("enter")
	name := time.Now().Format("02-01-2006") + ".md"
	tm.WaitFor(name + " ×")
	tm.WaitFor("# " + time.Now().Format("02-01-2006"))
	tm.Type("entry")
	tm.Press("ctrl+s")
	waitFile(t, tm, filepath.Join(dir, "Daily", name), func(s string) bool { return strings.Contains(s, "entry") })
	if folder := harness.ReadFile(t, filepath.Join(dir, ".mdo")); !strings.Contains(folder, `folder = "Daily"`) || !strings.Contains(folder, `format = "DD-MM-YYYY"`) {
		t.Fatalf("the choice was not kept for this folder:\n%s", folder)
	}
	harness.Quit(t, tm)

	other := vaultWithOldDailyNotes(t)
	next := start(t, harness.Launch{Dir: other, Home: home, Args: []string{"Home.md"}, Cols: 120})
	next.WaitFor("# Home")
	next.Press("alt+shift+d")
	next.WaitFor("Use Daily/ (5 notes, DD-MM-YYYY)?")
	next.ClickText("Keep journal/")
	next.WaitFor(time.Now().Format("2006-01-02") + ".md ×")
	harness.Quit(t, next)

	again := start(t, harness.Launch{Dir: other, Home: home, Args: []string{"Home.md"}, Cols: 120})
	again.WaitFor("# Home")
	again.Press("alt+shift+d")
	again.WaitFor(time.Now().Format("2006-01-02") + ".md ×")
	again.ExpectNoText("Use Daily/")
	harness.Quit(t, again)
}

func TestUJSetupObsidianOfferIsMadeOncePerVault(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	vault := func() string {
		dir := t.TempDir()
		harness.WriteFile(t, filepath.Join(dir, ".obsidian", "daily-notes.json"), `{"folder":"Daily/","format":"YYYY-MM-DD"}`)
		harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
		return dir
	}
	first, second := vault(), vault()
	tm := start(t, harness.Launch{Dir: first, Home: home, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("Use your Obsidian daily-note settings?")
	harness.Quit(t, tm)
	tm = start(t, harness.Launch{Dir: second, Home: home, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("Use your Obsidian daily-note settings?")
	harness.Quit(t, tm)
}
