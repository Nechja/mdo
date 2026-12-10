package daily_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJDailyCarrySaysHowManyOlderTasksStayBehind(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	month := filepath.Join(dir, "journal", daysAgo(30)+".md")
	fortnight := filepath.Join(dir, "journal", daysAgo(14)+".md")
	harness.WriteFile(t, month, "# Month\n\n- [ ] renew passport\n")
	harness.WriteFile(t, fortnight, "# Fortnight\n\n- [ ] fix bike\n- [ ] return books\n- [x] done\n")
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(1)+".md"), "# Yesterday\n\n- [ ] call Ann\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	palette(tm, "Carry Over Open Tasks")
	tm.WaitFor("- [ ] call Ann")
	tm.WaitFor("3 older open tasks not carried")
	tm.ClickText("Show")
	tm.WaitFor("journal/" + daysAgo(14) + ".md")
	tm.WaitFor("journal/" + daysAgo(30) + ".md")
	tm.Press("enter")
	tm.WaitFor("return books")
	if got := harness.ReadFile(t, fortnight); got != "# Fortnight\n\n- [ ] fix bike\n- [ ] return books\n- [x] done\n" {
		t.Fatalf("an older note was changed:\n%s", got)
	}
	if got := harness.ReadFile(t, month); got != "# Month\n\n- [ ] renew passport\n" {
		t.Fatalf("an older note was changed:\n%s", got)
	}
}

func TestUJDailyCarryWithNothingRecentStillPointsAtOlderTasks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(20)+".md"), "# Old\n\n- [ ] renew passport\n")
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(2)+".md"), "# Recent\n\n- [x] all done\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	palette(tm, "Carry Over Open Tasks")
	tm.WaitFor("1 older open task not carried")
	tm.ClickText("Show")
	tm.WaitFor("renew passport")
}

func TestUJDailyTodayPointsAtOlderTasksWhenNothingRecentIsOpen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(20)+".md"), "# Old\n\n- [ ] renew passport\n")
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(2)+".md"), "# Recent\n\n- [x] all done\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	tm.Press("alt+shift+d")
	tm.WaitFor(todayName() + ".md ×")
	tm.WaitFor("1 older open task not carried")
	tm.ClickText("Show")
	tm.WaitFor("renew passport")
}
