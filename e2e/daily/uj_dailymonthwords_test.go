package daily_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/internal/core/datefmt"
)

func TestUJDailyMonthWordNamesAreFoundAndContinued(t *testing.T) {
	t.Parallel()
	today := time.Now()
	yesterday := today.AddDate(0, 0, -1)
	for _, tc := range []struct {
		env, lang, folder, format, nameLang string
	}{
		{"es_MX.UTF-8", "es", "Diario", "D MMM YYYY", "es"},
		{"de_DE.UTF-8", "de", "Tagebuch", "D. MMMM YYYY", "de"},
		{"es_MX.UTF-8", "es", "log", "MMM D YYYY", "en"},
	} {
		dir := t.TempDir()
		earlier := datefmt.FormatIn(yesterday, tc.format, tc.nameLang)
		dailyNotesIn(t, dir, tc.folder, earlier)
		tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 140, Env: []string{"LC_ALL=" + tc.env}})
		tm.WaitFor("# Home")
		tm.Press("alt+shift+d")
		tm.WaitFor("1 note, " + tc.format)
		tm.ClickText("Use " + tc.folder + "/ (" + tc.format + ")")
		name := datefmt.FormatIn(today, tc.format, tc.nameLang)
		tm.WaitFor(name + ".md ×")
		if _, err := os.Stat(filepath.Join(dir, tc.folder, name+".md")); err != nil {
			t.Fatalf("%s: today's note is not %s: %v", tc.env, name, err)
		}
		if _, err := os.Stat(filepath.Join(dir, "journal")); !os.IsNotExist(err) {
			t.Fatalf("%s: journal/ was made beside %s/: %v", tc.env, tc.folder, err)
		}
		tm.Press("alt+shift+pgup")
		tm.WaitFor("# " + earlier)
		tm.Press("alt+shift+pgdown")
		tm.WaitFor(name + ".md ×")
		harness.Quit(t, tm)
	}
}

func TestUJDailyNeverMakesASecondNoteForTodayInAnotherFormat(t *testing.T) {
	t.Parallel()
	today := time.Now()
	for _, tc := range []struct{ env, lang, format string }{
		{"es_MX.UTF-8", "es", "D MMM YYYY"},
		{"de_DE.UTF-8", "de", "D. MMMM YYYY"},
		{"en_GB.UTF-8", "en", "DD.MM.YYYY"},
	} {
		dir := t.TempDir()
		name := datefmt.FormatIn(today, tc.format, tc.lang)
		dailyNotesIn(t, dir, "journal", "2026-11-01", "2026-11-02", "2026-11-03", name)
		tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 140, Env: []string{"LC_ALL=" + tc.env}})
		tm.WaitFor("# Home")
		tm.Press("alt+shift+d")
		tm.WaitFor(name + ".md ×")
		if _, err := os.Stat(filepath.Join(dir, "journal", today.Format("2006-01-02")+".md")); !os.IsNotExist(err) {
			t.Fatalf("%s: a second note for today was made: %v", tc.env, err)
		}
		harness.Quit(t, tm)
	}
}

func TestUJDailyCarryOverUsesTodaysNoteWhateverItsName(t *testing.T) {
	t.Parallel()
	today := time.Now()
	name := datefmt.FormatIn(today, "D MMM YYYY", "es")
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "journal", today.AddDate(0, 0, -1).Format("2006-01-02")+".md"), "# Ayer\n\n- [ ] llamar al molino\n")
	harness.WriteFile(t, filepath.Join(dir, "journal", name+".md"), "# Hoy\n\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 140, Env: []string{"LC_ALL=es_MX.UTF-8"}})
	tm.WaitFor("# Home")
	palette(tm, "Carry Over Open Tasks")
	tm.WaitFor("llamar al molino")
	tm.WaitFor(name + ".md")
	if _, err := os.Stat(filepath.Join(dir, "journal", today.Format("2006-01-02")+".md")); !os.IsNotExist(err) {
		t.Fatalf("Carry Over made a second note for today: %v", err)
	}
	harness.Quit(t, tm)
}
