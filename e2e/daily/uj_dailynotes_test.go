package daily_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func expectGone(t testing.TB, tm *rig.Term, path string) {
	t.Helper()
	tm.WaitForFunc(filepath.Base(path)+" to be removed", func(*rig.Screen) bool {
		_, err := os.Stat(path)
		return os.IsNotExist(err)
	})
}

func TestUJDailyUntouchedTodayLeavesNoFileBehind(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	today := filepath.Join(dir, "journal", todayName()+".md")
	tm.Press("alt+shift+d")
	tm.WaitFor(todayName() + ".md ×")
	tm.Press("ctrl+w")
	tm.WaitGone(todayName() + ".md ×")
	expectGone(t, tm, today)
	expectGone(t, tm, filepath.Join(dir, "journal"))

	tm.Press("alt+shift+d")
	tm.WaitFor(todayName() + ".md ×")
	tm.Type("went for a run")
	tm.Press("ctrl+s")
	waitFile(t, tm, today, func(s string) bool { return strings.Contains(s, "went for a run") })
	tm.Press("ctrl+w")
	tm.WaitGone(todayName() + ".md ×")
	if got := harness.ReadFile(t, today); !strings.Contains(got, "went for a run") {
		t.Fatalf("an edited daily note was removed or changed: %q", got)
	}
	harness.Quit(t, tm)

	again := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}})
	again.WaitFor("# Home")
	tomorrowless := filepath.Join(dir, "journal")
	entries, _ := os.ReadDir(tomorrowless)
	if len(entries) != 1 {
		t.Fatalf("journal holds %d files, want 1", len(entries))
	}
	harness.Quit(t, again)
}

func TestUJDailyUntouchedTodayIsRemovedOnQuit(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor(todayName() + ".md ×")
	harness.Quit(t, tm)
	if _, err := os.Stat(filepath.Join(dir, "journal", todayName()+".md")); !os.IsNotExist(err) {
		t.Fatalf("an untouched daily note was left on disk: %v", err)
	}
}

func TestUJDailyFileNameAcceptsMomentTokens(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	earlier := time.Now().AddDate(0, 0, -2)
	harness.WriteFile(t, filepath.Join(dir, "journal", earlier.Format("02-01-2006 Monday")+".md"), "# Earlier\n\nolder entry\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120, Config: "[plugins.daily]\nformat = \"DD-MM-YYYY dddd\"\n"})
	tm.WaitFor("# Home")
	name := time.Now().Format("02-01-2006 Monday") + ".md"
	tm.Press("alt+shift+d")
	tm.WaitFor(name + " ×")
	tm.Type("today")
	tm.Press("ctrl+s")
	waitFile(t, tm, filepath.Join(dir, "journal", name), func(s string) bool { return strings.Contains(s, "today") })
	tm.Press("alt+shift+pgup")
	tm.WaitFor("older entry")
	harness.Quit(t, tm)
}

func TestUJDailyOffersObsidianSettingsOnce(t *testing.T) {
	t.Parallel()
	dir, home := t.TempDir(), t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, ".obsidian", "daily-notes.json"), `{"folder":"Daily/","format":"YYYY-MM-DD dddd","template":"Templates/Day"}`)
	harness.WriteFile(t, filepath.Join(dir, ".obsidian", "templates.json"), `{"folder":"Templates"}`)
	harness.WriteFile(t, filepath.Join(dir, "Templates", "Day.md"), "# {{date:dddd D MMMM}}\n\n{{cursor}}\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Home: home, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("Use your Obsidian daily-note settings?")
	tm.ClickText("Use Them")
	waitStatus(tm, "Daily notes now follow your Obsidian settings")
	now := time.Now()
	name := now.Format("2006-01-02 Monday") + ".md"
	tm.Press("alt+shift+d")
	tm.WaitFor(name + " ×")
	tm.WaitFor("# " + now.Format("Monday 2 January"))
	tm.Type("entry")
	tm.Press("ctrl+s")
	waitFile(t, tm, filepath.Join(dir, "Daily", name), func(s string) bool {
		return s == "# "+now.Format("Monday 2 January")+"\n\nentry\n"
	})
	harness.Quit(t, tm)
	folder := harness.ReadFile(t, filepath.Join(dir, ".mdo"))
	if !strings.Contains(folder, `templates_folder = "Templates"`) || !strings.Contains(folder, `folder = "Daily"`) {
		t.Fatalf("the Obsidian settings were not kept for this folder:\n%s", folder)
	}
	if config := harness.ReadFile(t, filepath.Join(home, ".config", "mdo", "config.toml")); strings.Contains(config, "Daily") {
		t.Fatalf("one vault's Obsidian settings leaked into the global config:\n%s", config)
	}
	again := start(t, harness.Launch{Dir: dir, Home: home, Args: []string{"Home.md"}, Cols: 120})
	again.WaitFor("# Home")
	time.Sleep(300 * time.Millisecond)
	again.ExpectNoText("Use your Obsidian")
	harness.Quit(t, again)
}

func TestUJDailyFileNamePreviewInPreferences(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 140, Rows: 40})
	tm.WaitFor("# Home")
	tm.Press("shift+f9")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.ClickText("This Folder")
	tm.WaitFor("Daily note file name")
	tm.Press("ctrl+f", "ctrl+a")
	tm.Type("Daily note file name")
	tm.Press("enter")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("DD-MM-YYYY dddd")
	tm.WaitFor("Today's note: journal/" + time.Now().Format("02-01-2006 Monday") + ".md")
	tm.Press("ctrl+a")
	tm.Type("notes")
	tm.WaitFor("Not a usable date format")
	tm.Press("enter")
	tm.WaitFor("Not a usable date format")
	tm.Press("esc")
	tm.WaitGone("Not a usable date format")
	tm.Press("ctrl+f", "ctrl+a", "backspace")
	tm.WaitFor("Search settings, shortcuts and plugins")
	tm.Press("esc")
	tm.WaitGone("Open as Text")
	harness.Quit(t, tm)
}

func TestUJDailyUntouchedTodayDoesNotComeBackWithTheSession(t *testing.T) {
	t.Parallel()
	dir, home := t.TempDir(), t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Home: home, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor(todayName() + ".md ×")
	harness.Quit(t, tm)
	again := start(t, harness.Launch{Dir: dir, Home: home})
	again.WaitFor("Home.md")
	time.Sleep(300 * time.Millisecond)
	again.ExpectNoText(todayName() + ".md")
	if _, err := os.Stat(filepath.Join(dir, "journal", todayName()+".md")); !os.IsNotExist(err) {
		t.Fatalf("the untouched daily note came back: %v", err)
	}
	harness.Quit(t, again)
}
