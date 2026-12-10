package daily_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJDailyCarryGathersTheLastWeekAndLeavesTheCaretOnANewTask(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	older := filepath.Join(dir, "journal", daysAgo(3)+".md")
	harness.WriteFile(t, older, "# Older\n\n## Tasks\n\n- [ ] book flights\n")
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(1)+".md"), "# Yesterday\n\n## Tasks\n\n- [ ] call Ann\n")
	harness.WriteFile(t, filepath.Join(dir, "templates", "day.md"), "# {{date}}\n\n## Tasks\n\n## Log\n\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Config: "[plugins.daily]\ntemplate = \"templates/day.md\"\n"})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor("2 open tasks from the last 2 daily notes")
	palette(tm, "Carry Over Open Tasks")
	waitStatus(tm, "Carried over 2 open tasks from 2 daily notes")
	tm.WaitFor("- [ ] call Ann")
	tm.Type("pack bags")
	tm.Press("ctrl+s")
	waitFile(t, tm, filepath.Join(dir, "journal", todayName()+".md"), func(s string) bool {
		return s == "# "+todayName()+"\n\n## Tasks\n\n- [ ] book flights\n- [ ] call Ann\n- [ ] pack bags\n\n## Log\n\n"
	})
	waitFile(t, tm, older, func(s string) bool { return s == "# Older\n\n## Tasks\n\n- [>] book flights\n" })
}
