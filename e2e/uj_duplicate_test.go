package e2e

import (
	"path/filepath"
	"testing"
)

func TestUJDuplicateOffersToUpdateTheHeading(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Week 1.md": "# Week 1\n\nagenda\n"})
	tm := start(t, launch{dir: dir, args: []string{"Week 1.md"}, config: autosaveOff})
	tm.WaitFor("agenda")
	qa2RunCommand(tm, "Duplicate File")
	tm.WaitFor("Duplicate As")
	tm.Press("ctrl+a")
	tm.Type("Week 2")
	tm.Press("enter")
	rowContains(tm, tabRow, "Week 2.md")
	tm.WaitFor("Change Heading to Week 2")
	tm.Press("alt+shift+a")
	tm.WaitFor("# Week 2")
	expectFile(t, filepath.Join(dir, "Week 2.md"), "# Week 2\n\nagenda\n")
	expectFile(t, filepath.Join(dir, "Week 1.md"), "# Week 1\n\nagenda\n")
	quit(t, tm)
}

func TestUJDuplicateWithAnUnrelatedHeadingOffersNothing(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Plan.md": "# Budget\n\nnumbers\n"})
	tm := start(t, launch{dir: dir, args: []string{"Plan.md"}, config: autosaveOff})
	tm.WaitFor("numbers")
	qa2RunCommand(tm, "Duplicate File")
	tm.WaitFor("Duplicate As")
	tm.Press("enter")
	rowContains(tm, tabRow, "Plan copy.md")
	tm.WaitFor("Duplicated Plan.md")
	tm.ExpectNoText("Change Heading")
	quit(t, tm)
}
