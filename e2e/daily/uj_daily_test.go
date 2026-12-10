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

func daysAgo(n int) string { return time.Now().AddDate(0, 0, -n).Format("2006-01-02") }

const lastWeek = "# Last week\n\n- [ ] ancient task\n"

const earlierNote = "# Earlier\n\n- [ ] email Bob\n- [x] done thing\n- [ ] write report\n  - [ ] outline\n\n```\n- [ ] not a task\n```\n"

func TestUJDailyCarryOverMovesOpenTasksIntoToday(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	earlier := filepath.Join(dir, "journal", daysAgo(3)+".md")
	older := filepath.Join(dir, "journal", daysAgo(10)+".md")
	harness.WriteFile(t, earlier, earlierNote)
	harness.WriteFile(t, older, lastWeek)
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	palette(tm, "Carry Over Open Tasks")
	tm.WaitFor("- [ ] outline")
	waitStatus(tm, "Carried over 3 open tasks from journal/"+daysAgo(3)+".md and marked them [>] there")
	today := filepath.Join(dir, "journal", todayName()+".md")
	waitFile(t, tm, today, func(s string) bool {
		return s == "# "+todayName()+"\n\n- [ ] email Bob\n- [ ] write report\n  - [ ] outline\n- [ ] \n"
	})
	want := strings.NewReplacer("- [ ] email", "- [>] email", "- [ ] write", "- [>] write", "- [ ] outline", "- [>] outline").Replace(earlierNote)
	waitFile(t, tm, earlier, func(s string) bool { return s == want })
	if got := harness.ReadFile(t, older); got != lastWeek {
		t.Fatalf("an older note was changed:\n%s", got)
	}
	palette(tm, "Carry Over Open Tasks")
	waitStatus(tm, "No open tasks in journal/"+daysAgo(3)+".md")
	if got := harness.ReadFile(t, today); strings.Count(got, "email Bob") != 1 {
		t.Fatalf("carrying over twice copied the tasks again:\n%s", got)
	}
	harness.Quit(t, tm)
}

func TestUJDailyCarryOverMarksAnOpenEarlierNoteInItsTab(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	earlier := filepath.Join(dir, "journal", daysAgo(1)+".md")
	harness.WriteFile(t, earlier, "# Yesterday\n\n- [ ] call the bank\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	quickOpen(tm, daysAgo(1), "journal/"+daysAgo(1)+".md")
	tm.WaitFor("- [ ] call the bank")
	palette(tm, "Carry Over Open Tasks")
	waitStatus(tm, "Carried over 1 open task from journal/"+daysAgo(1)+".md and marked it [>] there")
	waitFile(t, tm, earlier, func(s string) bool { return s == "# Yesterday\n\n- [>] call the bank\n" })
	palette(tm, "Previous Daily Note")
	tm.WaitFor("- [>] call the bank")
}

func TestUJDailyTemplateFillsInOpenTasks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	earlier := filepath.Join(dir, "journal", daysAgo(2)+".md")
	harness.WriteFile(t, earlier, "# Earlier\n\n- [ ] water plants\n- [x] done\n")
	harness.WriteFile(t, filepath.Join(dir, "templates", "day.md"), "# {{date}}\n\n## Carried over\n\n{{open_tasks}}\n## Today\n\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Config: "[plugins.daily]\ntemplate = \"templates/day.md\"\n"})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor("- [ ] water plants")
	today := filepath.Join(dir, "journal", todayName()+".md")
	waitFile(t, tm, today, func(s string) bool {
		return s == "# "+todayName()+"\n\n## Carried over\n\n- [ ] water plants\n\n## Today\n\n"
	})
	waitFile(t, tm, earlier, func(s string) bool { return s == "# Earlier\n\n- [>] water plants\n- [x] done\n" })
}

func TestUJDailyYesterdayOpensTheLastNoteWritten(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(4)+".md"), "# Friday\n\nshipped it\n")
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(9)+".md"), "# Before\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	palette(tm, "Open Yesterday's Note")
	tm.WaitFor("shipped it")
	if _, err := os.Stat(filepath.Join(dir, "journal", daysAgo(1)+".md")); !os.IsNotExist(err) {
		t.Fatalf("an empty note for the calendar yesterday was created: %v", err)
	}
	empty := t.TempDir()
	harness.WriteFile(t, filepath.Join(empty, "Home.md"), "# Home\n")
	none := start(t, harness.Launch{Dir: empty, Args: []string{"Home.md"}})
	none.WaitFor("# Home")
	palette(none, "Open Yesterday's Note")
	waitStatus(none, "No earlier daily note")
	if _, err := os.Stat(filepath.Join(empty, "journal")); !os.IsNotExist(err) {
		t.Fatalf("a journal folder was created with no notes in it: %v", err)
	}
}

func TestUJDailyPreviousAndNextHaveKeysShownInTheGoMenu(t *testing.T) {
	t.Parallel()
	for name, kb := range map[string]rig.Keyboard{"legacy": rig.KeyboardLegacy, "kitty": rig.KeyboardKitty} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(6)+".md"), "# Monday\n\nfirst entry\n")
			harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(2)+".md"), "# Friday\n\nsecond entry\n")
			harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
			tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Keyboard: kb})
			tm.WaitFor("# Home")
			quickOpen(tm, daysAgo(2), "journal/"+daysAgo(2)+".md")
			tm.WaitFor("second entry")
			tm.Press("alt+shift+pgup")
			tm.WaitFor("first entry")
			tm.Press("alt+shift+pgdown")
			tm.WaitFor("second entry")
			tm.Press("alt+shift+pgdown")
			waitStatus(tm, "No later daily note")
			tm.Press("f10")
			tm.WaitFor("Open Recent")
			tm.Press("left", "left")
			s := tm.WaitFor("Previous Daily Note")
			_, y, _ := s.Find("Previous Daily Note")
			if !strings.Contains(s.Line(y), "Alt+Shift+PgUp") {
				t.Fatalf("the Go menu does not show the key for Previous Daily Note:\n%s", s.Text())
			}
			_, y, _ = s.Find("Next Daily Note")
			if !strings.Contains(s.Line(y), "Alt+Shift+PgDn") {
				t.Fatalf("the Go menu does not show the key for Next Daily Note:\n%s", s.Text())
			}
			tm.Press("esc")
		})
	}
}
