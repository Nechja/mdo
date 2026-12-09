package daily_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func dailyNotesIn(t *testing.T, dir, folder string, days ...string) {
	t.Helper()
	for _, day := range days {
		harness.WriteFile(t, filepath.Join(dir, folder, day+".md"), "# "+day+"\n")
	}
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
}

func TestUJDailyOfferNotMadeWhenTheFolderPinsDailySettings(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dailyNotesIn(t, dir, "Journal", "01-11-2026", "02-11-2026", "03-11-2026")
	harness.WriteFile(t, filepath.Join(dir, ".mdo"), "[daily]\nfolder = \"Journal\"\nformat = \"YYYY-MM-DD\"\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor(time.Now().Format("2006-01-02") + ".md ×")
	tm.ExpectNoText("Use DD-MM-YYYY")
	harness.Quit(t, tm)
}

func TestUJDailyOfferButtonsNameTheFormats(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dailyNotesIn(t, dir, "journal", "01-11-2026", "02-11-2026", "03-11-2026")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor("Use DD-MM-YYYY")
	tm.ClickText("Keep YYYY-MM-DD")
	tm.WaitFor(time.Now().Format("2006-01-02") + ".md ×")
	harness.Quit(t, tm)
}

func TestUJDailyOfferNeverDuplicatesToday(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	today := time.Now().Format("02-01-2006")
	dailyNotesIn(t, dir, "Daily", "01-11-2026", "02-11-2026", "03-11-2026", today)
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor("Use Daily/")
	tm.ClickText("Keep journal/")
	tm.WaitFor(today + ".md ×")
	if _, err := os.Stat(filepath.Join(dir, "journal")); !os.IsNotExist(err) {
		t.Fatalf("a second note for today was made in journal/: %v", err)
	}
	harness.Quit(t, tm)
}
