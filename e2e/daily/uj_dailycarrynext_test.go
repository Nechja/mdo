package daily_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJDailyCarryOverLeavesAFreshTaskLine(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(1)+".md"), "# Earlier\n\n## Tasks\n\n- [ ] call Ann\n- [ ] send invoice\n\n## Notes\n\nquiet\n")
	harness.WriteFile(t, filepath.Join(dir, "templates", "day.md"), "# {{date}}\n\n## Tasks\n\n## Log\n\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Config: "[plugins.daily]\ntemplate = \"templates/day.md\"\n"})
	tm.WaitFor("# Home")
	palette(tm, "Carry Over Open Tasks")
	today := filepath.Join(dir, "journal", todayName()+".md")
	waitFile(t, tm, today, func(s string) bool { return strings.Contains(s, "- [ ] send invoice\n") })
	tm.Type("book room")
	tm.Press("ctrl+s")
	waitFile(t, tm, today, func(s string) bool {
		return s == "# "+todayName()+"\n\n## Tasks\n\n- [ ] call Ann\n- [ ] send invoice\n- [ ] book room\n\n## Log\n\n"
	})
}
