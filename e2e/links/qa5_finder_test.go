package links_test

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func qa5Vault(t testing.TB, notes map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range notes {
		harness.WriteFile(t, filepath.Join(dir, name), text)
	}
	return dir
}

func qa5Finder(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	l.Empty = true
	if l.Config == "" {
		l.Config = bare(darkTheme)
	}
	l.Args = []string{".", "Hub.md"}
	tm := start(t, l)
	tm.WaitFor("# Hub")
	return tm
}

func TestQA5TheActiveFinderModeStaysVisibleInANarrowTerminal(t *testing.T) {
	t.Parallel()
	dir := qa5Vault(t, map[string]string{"Hub.md": "# Hub\n\n## Section\n"})
	tm := qa5Finder(t, harness.Launch{Dir: dir, Cols: 40, Rows: 16})
	tm.Press("ctrl+t")
	tm.WaitFor("Text")
	tm.Press("tab", "tab", "tab")
	s := tm.WaitFor("> Headings")
	for _, compact := range []string{" @ ", " # "} {
		if !strings.Contains(s.Text(), compact) {
			t.Fatalf("the other modes lost their %q label:\n%s", compact, s.Text())
		}
	}
	tm.Press("tab")
	tm.WaitForFunc("Text active and Headings collapsed to its prefix", func(s *rig.Screen) bool {
		return !s.Contains("Headings") && s.Contains(" > ") && s.Contains(" Text ")
	})
}

func TestQA5TabIndentedLinesInTheSearchPreviewLineUpLikeTheEditor(t *testing.T) {
	t.Parallel()
	dir := qa5Vault(t, map[string]string{
		"Hub.md":  "# Hub\n",
		"Tabs.md": "# Tabs\n\nab\tcolumn\nabc\tcolumn\n\tindented needle\n",
	})
	tm := qa5Finder(t, harness.Launch{Dir: dir})
	tm.Press("ctrl+t")
	tm.WaitFor("Recent notes")
	tm.Type("needle")
	s := tm.WaitFor("    indented needle")
	var columns []int
	for _, at := range s.FindAll("column") {
		columns = append(columns, at.X)
	}
	if len(columns) != 2 || columns[0] != columns[1] {
		t.Fatalf("text after a tab does not reach the same tab stop (columns at %v):\n%s", columns, s.Text())
	}
}

func TestQA5TheFinderRefusesToCreateNotesWithNamesWindowsCannotStore(t *testing.T) {
	t.Parallel()
	dir := qa5Vault(t, map[string]string{"Hub.md": "# Hub\n"})
	tm := qa5Finder(t, harness.Launch{Dir: dir})
	tm.Press("alt+n")
	tm.WaitFor("Find or create note")
	tm.Type("todo?")
	tm.WaitFor("Cannot create “todo?”")
	tm.WaitFor("“?” is not allowed in note names")
	tm.ExpectNoText("Create note “todo?”")
	tm.Press("enter")
	tm.WaitFor("Cannot create")
	tm.Press("backspace")
	tm.WaitFor("Create note “todo”")
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("todo.md")
}

func TestQA5TheFinderNeverShowsTheOldResultCountNextToANewQuery(t *testing.T) {
	t.Parallel()
	notes := map[string]string{"Hub.md": "# Hub\n"}
	for i := range 40 {
		notes[fmt.Sprintf("n%02d.md", i)] = fmt.Sprintf("# N%02d\n\napple %d\n", i, i)
	}
	notes["pear.md"] = "# Pear\n\napple pear\n"
	tm := qa5Finder(t, harness.Launch{Dir: qa5Vault(t, notes)})
	tm.Press("ctrl+t")
	tm.WaitFor("Recent notes")
	tm.Type("apple")
	tm.WaitFor("41 lines in 41 notes")
	tm.Type(" pear")
	var stale string
	tm.WaitForFunc("the count for the new query", func(s *rig.Screen) bool {
		if s.Contains("⌕ apple pear") && s.Contains("41 lines in 41 notes") {
			stale = s.Text()
		}
		return s.Contains("2 lines in 1 note")
	})
	if stale != "" {
		t.Fatalf("the old count stayed next to the new query:\n%s", stale)
	}
}

func TestQA5TheSearchPreviewOpensAtTheSelectedHitNotTheTopOfTheNote(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("# Long\n\n")
	for i := range 300 {
		switch i {
		case 200, 250:
			fmt.Fprintf(&b, "line %d has the needle word\n", i)
		default:
			fmt.Fprintf(&b, "line %d filler\n", i)
		}
	}
	dir := qa5Vault(t, map[string]string{"Hub.md": "# Hub\n", "Long.md": b.String()})
	tm := qa5Finder(t, harness.Launch{Dir: dir})
	tm.Press("ctrl+t")
	tm.WaitFor("Recent notes")
	tm.Type("needle")
	previewShows := func(line string) {
		t.Helper()
		tm.WaitForFunc("the preview to show line "+line+" and not the top of the note", func(s *rig.Screen) bool {
			_, y, ok := s.Find("│  " + line + "  line")
			return ok && !s.Contains("    1  # Long") && y > 0
		})
	}
	previewShows("203")
	tm.Press("down")
	previewShows("253")
	tm.Press("up", "up")
	previewShows("203")
	tm.ClickText("253  line 250")
	previewShows("253")
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("Ln 253, Col")
}

func TestQA5RenamingALinkTargetRefusesANameWindowsCannotStore(t *testing.T) {
	t.Parallel()
	dir := qa5Vault(t, map[string]string{"Hub.md": "# Hub\n\nSee [[Plan]].\n", "Plan.md": "# Plan\n"})
	tm := qa5Finder(t, harness.Launch{Dir: dir})
	tm.Press("down", "down", "end", "left", "left", "left")
	runPalette(tm, "Rename Link Target…")
	tm.WaitFor("New name for Plan")
	tm.Press("ctrl+a")
	tm.Type("Plan?")
	tm.WaitFor("“?” is not allowed in note names")
	tm.Press("backspace")
	tm.WaitGone("is not allowed in note names")
	tm.Type(" v2")
	tm.Press("enter")
	tm.WaitFor("See [[Plan v2]].")
}
