package daily_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/internal/core/datefmt"
)

func TestUJDailyFolderDifferingOnlyInCaseIsTheSameFolder(t *testing.T) {
	t.Parallel()
	for _, folder := range []string{"Journal", "JOURNAL"} {
		dir := t.TempDir()
		dailyNotesIn(t, dir, folder, "2026-11-01", "2026-11-02", "2026-11-03")
		tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
		tm.WaitFor("# Home")
		tm.Press("alt+shift+d")
		tm.WaitFor(time.Now().Format("2006-01-02") + ".md ×")
		tm.ExpectNoText("Keep journal/")
		if _, err := os.Stat(filepath.Join(dir, folder, time.Now().Format("2006-01-02")+".md")); err != nil {
			t.Fatalf("today's note is not in %s/: %v", folder, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "journal")); !os.IsNotExist(err) {
			t.Fatalf("a second, lower-case journal/ folder was made: %v", err)
		}
		harness.Quit(t, tm)
	}
}

func TestUJDailyCaseOnlyFolderWithAnotherFormatOffersOnlyTheFormat(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	dailyNotesIn(t, dir, "Journal", "01.11.2026", "02.11.2026", "13.11.2026")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	s := tm.WaitFor("Use DD.MM.YYYY")
	if s.Contains("journal/") || !s.Contains("Keep YYYY-MM-DD") {
		t.Fatalf("case-only folder offered as a different folder:\n%s", s.Text())
	}
	tm.ClickText("Use DD.MM.YYYY")
	tm.WaitFor(time.Now().Format("02.01.2006") + ".md ×")
	harness.Quit(t, tm)
}

func TestUJDailyHeadingFollowsTheExistingNotesInTheLocaleLanguage(t *testing.T) {
	t.Parallel()
	today := time.Now()
	for _, tc := range []struct {
		env, lang, earlier, style string
	}{
		{"fr_FR.UTF-8", "fr", "30 novembre", "D MMMM"},
		{"de_DE.UTF-8", "de", "Montag, 30. November 2026", "dddd, D. MMMM YYYY"},
		{"it_IT.UTF-8", "it", "Lunedì 30 novembre 2026", "dddd D MMMM YYYY"},
	} {
		dir := t.TempDir()
		harness.WriteFile(t, filepath.Join(dir, "journal", "2026-11-30.md"), "# "+tc.earlier+"\n\nNotes.\n")
		harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
		tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 140, Env: []string{"LC_ALL=" + tc.env}})
		tm.WaitFor("# Home")
		tm.Press("alt+shift+d")
		want := datefmt.FormatIn(today, tc.style, tc.lang)
		if strings.HasPrefix(tc.earlier, "Lun") {
			want = strings.ToUpper(want[:1]) + want[1:]
		}
		tm.WaitFor("# " + want)
		harness.Quit(t, tm)
	}
}

func TestUJDailyHeadingUsesTheLocaleLongDateWhenNothingIsSet(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 140, Env: []string{"LC_ALL=es_ES.UTF-8"}})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor(time.Now().Format("2006-01-02") + ".md ×")
	tm.WaitFor("# " + datefmt.FormatIn(time.Now(), "dddd, D [de] MMMM [de] YYYY", "es"))
	harness.Quit(t, tm)
}
