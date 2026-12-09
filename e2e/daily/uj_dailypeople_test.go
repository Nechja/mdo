package daily_test

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestUJDailyOpenTasksByPerson(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	harness.WriteFile(t, filepath.Join(dir, "journal", daysAgo(1)+".md"), "# Yesterday\n\n- [ ] send draft to [[Ann]]\n- [x] lunch with @Ann\n")
	harness.WriteFile(t, filepath.Join(dir, "Projects", "Rent.md"), "# Rent\n\n- [ ] call @Ann about rent\n- [ ] ask [[Bob Smith]] for keys\n")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Cols: 120})
	tm.WaitFor("# Home")
	palette(tm, "Open Tasks by Person")
	tm.WaitFor("send draft to [[Ann]]")
	tm.WaitFor("call @Ann about rent")
	tm.WaitFor("Bob Smith")
	tm.ExpectNoText("lunch with")
	tm.Type("bob")
	tm.WaitGone("call @Ann about rent")
	tm.Press("enter")
	tm.WaitFor("Rent.md ×")
}
