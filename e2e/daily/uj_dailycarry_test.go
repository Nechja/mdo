package daily_test

import (
	"path/filepath"
	"testing"
	"time"

	"mdoffice/e2e/harness"
)

func TestUJDailyCarryOverSkipsEmptyTasks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(2)+".md"), "# Earlier\n\n- [ ] real one\n- [ ] \n- [ ]\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	palette(tm, "Carry Over Open Tasks")
	waitStatus(tm, "Carried over 1 open task from journal/"+daysAgo(2)+".md and marked it [>] there")
	waitFile(t, tm, filepath.Join(dir, "journal", todayName()+".md"), func(s string) bool {
		return s == "# "+todayName()+"\n\n- [ ] real one\n- [ ] \n"
	})
}

func TestUJDailyCarryOverKeepsTheTasksSection(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(1)+".md"), "# Earlier\n\n## Tasks\n\n- [ ] call Ann\n- [x] done\n\n## Notes\n\nquiet day\n")
	harness.WriteFile(t, filepath.Join(dir, "templates", "day.md"), "# {{date}}\n\n## Tasks\n\n## Log\n\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Config: "[plugins.daily]\ntemplate = \"templates/day.md\"\n"})
	tm.WaitFor("# Home")
	palette(tm, "Carry Over Open Tasks")
	waitFile(t, tm, filepath.Join(dir, "journal", todayName()+".md"), func(s string) bool {
		return s == "# "+todayName()+"\n\n## Tasks\n\n- [ ] call Ann\n- [ ] \n\n## Log\n\n"
	})

	plain := t.TempDir()
	harness.WriteFile(t, filepath.Join(plain, "journal", daysAgo(1)+".md"), "# Earlier\n\n## Tasks\n\n- [ ] call Ann\n")
	harness.WriteFile(t, filepath.Join(plain, "Home.md"), "# Home\n")
	other := start(t, harness.Launch{Dir: plain, Args: []string{"Home.md"}})
	other.WaitFor("# Home")
	palette(other, "Carry Over Open Tasks")
	waitFile(t, other, filepath.Join(plain, "journal", todayName()+".md"), func(s string) bool {
		return s == "# "+todayName()+"\n\n## Tasks\n\n- [ ] call Ann\n- [ ] \n"
	})
}

func TestUJDailyTodayOffersToCarryOverOpenTasks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	earlier := filepath.Join(dir, "journal", daysAgo(2)+".md")
	harness.WriteFile(t, earlier, "# Earlier\n\n- [ ] one\n- [ ] two\n- [ ] three\n- [ ] \n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor("3 open tasks from " + time.Now().AddDate(0, 0, -2).Format("Monday"))
	tm.WaitFor("Carry Over")
	tm.Press("alt+shift+a")
	waitFile(t, tm, filepath.Join(dir, "journal", todayName()+".md"), func(s string) bool {
		return s == "# "+todayName()+"\n\n- [ ] one\n- [ ] two\n- [ ] three\n- [ ] \n"
	})
	waitFile(t, tm, earlier, func(s string) bool { return s == "# Earlier\n\n- [>] one\n- [>] two\n- [>] three\n- [ ] \n" })
}

func TestUJDailyTodayClosesTheDailyTabItOpenedBefore(t *testing.T) {
	t.Parallel()
	dir, home := t.TempDir(), t.TempDir()
	yesterday := filepath.Join(dir, "journal", daysAgo(1)+".md")
	harness.WriteFile(t, yesterday, "# Yesterday\n\nall done\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Home: home, Args: []string{"Home.md"}})
	tm.WaitFor("# Home")
	quickOpen(tm, daysAgo(1), "journal/"+daysAgo(1)+".md")
	tm.WaitFor("all done")
	harness.Quit(t, tm)
	harness.WriteFile(t, filepath.Join(home, ".config", "mdo", "daily-auto-opened"), filepath.ToSlash(yesterday)+"\n")

	again := start(t, harness.Launch{Dir: dir, Home: home})
	again.WaitFor(daysAgo(1) + ".md ×")
	again.Press("alt+shift+d")
	again.WaitFor(todayName() + ".md ×")
	again.WaitGone(daysAgo(1) + ".md ×")
	again.Press("alt+shift+pgup")
	again.WaitFor("all done")
	again.Press("alt+shift+d")
	again.WaitFor("# " + todayName())
	again.ExpectText(daysAgo(1) + ".md ×")
	harness.Quit(t, again)
}
