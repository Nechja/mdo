package e2e

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJDuplicateInADeckAsksForANameFirst(t *testing.T) {
	t.Parallel()
	deck := "---\ndeck: true\n---\n\n# One\n\n---\n\n# Two\n"
	dir := vaultWith(t, map[string]string{"Week 1.md": deck})
	tm := start(t, launch{dir: dir, args: []string{"Week 1.md"}, cols: 120, rows: 40, config: autosaveOff})
	tm.WaitFor("# Two")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("duplicate")
	tm.WaitFor("Duplicate Slide")
	tm.Press("enter")
	s := tm.WaitFor("Duplicate As")
	if !s.Contains("Week 1 copy.md") {
		t.Fatalf("the copy name is not suggested:\n%s", s.Text())
	}
	tm.Press("ctrl+a")
	tm.Type("Week 2")
	tm.Press("enter")
	rowContains(tm, tabRow, "Week 2.md")
	expectFile(t, filepath.Join(dir, "Week 2.md"), deck)
	expectFile(t, filepath.Join(dir, "Week 1.md"), deck)
	quit(t, tm)
}

func TestUJQuickOpenPrefersExactNamesAndAliases(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"a.md":                         "alpha\n",
		"Home.md":                      "the home note\n",
		"projects/Home Renovation.md":  "renovation\n",
		"homework/Home Assignments.md": "assignments\n",
		"people/Robert Smith.md":       "---\naliases: [Bob]\n---\nrobert's page\n",
		"Bobbin lace.md":               "lace\n",
	})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40})
	tm.WaitFor("alpha")
	for query, want := range map[string]string{"Home": "the home note", "Bob": "robert's page"} {
		tm.Press("ctrl+p")
		tm.WaitFor("Quick Open")
		tm.Type(query)
		tm.WaitFor("⌕ " + query)
		tm.WaitForFunc("the file list", func(s *rig.Screen) bool { return !s.Contains("Searching") })
		tm.Press("enter")
		tm.WaitGone("Quick Open")
		tm.WaitFor(want)
	}
	quit(t, tm)
}
