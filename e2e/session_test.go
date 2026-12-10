package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

const editorTextX = 33

func goToLine(tm *rig.Term, position, status string) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(position)
	tm.Press("enter")
	rowContains(tm, statusRow(tm), status)
}

func expectRecents(tm *rig.Term, files ...string) (*rig.Screen, int) {
	recentY := -1
	s := tm.WaitForFunc("welcome lists the recent files "+strings.Join(files, ", "), func(s *rig.Screen) bool {
		_, y, found := s.Find("Recent")
		if !found {
			return false
		}
		recentY = y
		for i, file := range files {
			if !strings.HasSuffix(strings.TrimRight(s.Line(y+1+i), " "), " "+file) {
				return false
			}
		}
		_, below, _ := strings.Cut(s.Line(y+1+len(files)), "│")
		return strings.TrimSpace(below) == ""
	})
	return s, recentY
}

func firstSession(t *testing.T) (home, dir string) {
	t.Helper()
	home, dir = t.TempDir(), sampleVault(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"Roadmap.md", "Long.md", "README.md"}, config: autosaveOff})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("alt+2")
	expectActive(tm, "Long.md", "# Long file")
	goToLine(tm, "200:7", "Ln 200, Col 7")
	tm.Press("alt+1")
	expectActive(tm, "Roadmap.md", "# Roadmap")
	goToLine(tm, "5", "Ln 5, Col 1")
	tm.Press("right", "right")
	rowContains(tm, statusRow(tm), "Ln 5, Col 3")
	tm.ExpectCursorAt(editorTextX+2, 6)
	quit(t, tm)
	return home, dir
}

func TestSessionRestoresTabsActiveTabAndCursor(t *testing.T) {
	t.Parallel()
	home, dir := firstSession(t)
	tm := start(t, launch{home: home, dir: dir, config: autosaveOff})
	tm.WaitFor("# Roadmap")
	expectTabs(tm, "Roadmap.md", "Long.md", "README.md")
	expectActive(tm, "Roadmap.md", "# Roadmap")
	rowContains(tm, statusRow(tm), "Ln 5, Col 3")
	tm.ExpectCursorAt(editorTextX+2, 6)
	tm.Type("X")
	tm.ExpectText("- X[ ] Write")
	tm.Press("alt+2")
	expectActive(tm, "Long.md", "Line 177: the quick")
	s := rowContains(tm, statusRow(tm), "Ln 200, Col 7")
	x, y, _ := s.Find("Line 177: the quick")
	tm.ExpectCursorAt(x+6, y)
	quit2(t, tm, dontSave)
}

func TestSessionSkipsFilesDeletedBetweenRuns(t *testing.T) {
	t.Parallel()
	home, dir := firstSession(t)
	if err := os.Remove(filepath.Join(dir, "Roadmap.md")); err != nil {
		t.Fatal(err)
	}
	tm := start(t, launch{home: home, dir: dir})
	tm.WaitFor("Line 177: the quick")
	expectTabs(tm, "Long.md", "README.md")
	expectActive(tm, "Long.md", "Line 177: the quick")
	tm.ExpectNoText("Could not open")
	quit(t, tm)
}

func TestSessionIsIgnoredWhenAFileIsNamed(t *testing.T) {
	t.Parallel()
	home, dir := firstSession(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"projects/../README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	expectTabs(tm, "README.md")
	rowContains(tm, statusRow(tm), "Ln 1, Col 1")
	quit(t, tm)
}

func TestSessionIsPerVault(t *testing.T) {
	t.Parallel()
	home, _ := firstSession(t)
	tm := start(t, launch{home: home, dir: sampleVault(t)})
	tm.WaitFor("Start")
	expectTabs(tm, "Welcome")
	quit(t, tm)
}

func TestSessionWelcomeListsRecentFilesAndOpensThem(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), sampleVault(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"Roadmap.md", "projects/Budget.md"}})
	tm.WaitFor("# Budget")
	tm.Press("ctrl+w")
	expectTabs(tm, "Roadmap.md")
	tm.Press("ctrl+w")
	expectTabs(tm, "Welcome")
	expectRecents(tm, "projects/Budget.md", "Roadmap.md")
	quit(t, tm)

	tm = start(t, launch{home: home, dir: dir})
	s, recentY := expectRecents(tm, "projects/Budget.md", "Roadmap.md")
	expectTabs(tm, "Welcome")
	tm.SnapshotPNG("welcome-recent")
	tm.Click(findOnRow(t, s, recentY+2, "Roadmap.md")+2, recentY+2)
	tm.WaitFor("# Roadmap")
	expectTabs(tm, "Roadmap.md")
	tm.Press("ctrl+w")
	expectRecents(tm, "Roadmap.md", "projects/Budget.md")
	tm.Press("up", "enter")
	tm.WaitFor("# Budget")
	expectTabs(tm, "Budget.md")
	quit(t, tm)
}

func TestSessionRecentFileThatVanishedIsNotOffered(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), sampleVault(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"Roadmap.md", "projects/Budget.md"}})
	tm.WaitFor("# Budget")
	tm.Press("ctrl+w")
	expectTabs(tm, "Roadmap.md")
	tm.Press("ctrl+w")
	tm.WaitFor("Recent")
	quit(t, tm)
	if err := os.Remove(filepath.Join(dir, "projects", "Budget.md")); err != nil {
		t.Fatal(err)
	}
	tm = start(t, launch{home: home, dir: dir})
	s, _ := expectRecents(tm, "Roadmap.md")
	if strings.Contains(s.Text(), "Budget.md") {
		t.Fatalf("a deleted file is still offered as recent:\n%s", s.Text())
	}
	quit(t, tm)
}
