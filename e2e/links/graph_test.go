package links_test

import (
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func graphOpen(t testing.TB, tm *rig.Term) *rig.Screen {
	t.Helper()
	tm.Press("alt+r")
	tm.WaitFor("Local Graph")
	return tm.WaitFor("THIS NOTE")
}

func selectedIn(themeID string) func(rig.Cell) bool {
	bg := colorOf(themeNamed(themeID).Style(theme.PickerItemSelected).BG)
	return func(c rig.Cell) bool { return c.Bg == bg }
}

func nodeIs(tm *rig.Term, label string, pred func(rig.Cell) bool) {
	tm.WaitForFunc("graph node "+label+" to have the expected style", func(s *rig.Screen) bool {
		for _, at := range s.FindAll(label) {
			if at.Y > 10 && pred(s.Cell(at.X, at.Y)) {
				return true
			}
		}
		return false
	})
}

func assertGraph(t *testing.T, themeID string) {
	tm := garden(t, harness.Launch{Config: bare(themeID)})
	s := graphOpen(t, tm)
	for _, want := range []string{"LINKED FROM 2", "LINKS TO 7", "日本語ノート", "🌱 Seedlings", "Compost", "Greenhouse", "projects/Notes", "Tab depth 2"} {
		if !s.Contains(want) {
			t.Errorf("the graph lacks %q:\n%s", want, s.Text())
		}
	}
	selected := selectedIn(themeID)
	broken := colorOf(themeNamed(themeID).Style(theme.MDWikilinkBroken).FG)
	nodeIs(tm, " Garden ", selected)
	nodeIs(tm, "Greenhouse", func(c rig.Cell) bool { return c.Fg == broken })
	nodeIs(tm, "Compost", func(c rig.Cell) bool { return c.Fg != broken })
	tm.SnapshotPNG("depth1")
	tm.Press("tab")
	s = tm.WaitFor("TWO STEPS")
	if !s.Contains("Tab depth 1") {
		t.Errorf("the hint does not offer the way back to depth 1:\n%s", s.Text())
	}
	tm.SnapshotPNG("depth2")
	tm.Press("1")
	tm.WaitGone("TWO STEPS")
	tm.Press("2")
	tm.WaitFor("TWO STEPS")
	tm.Press("tab")
	tm.WaitGone("TWO STEPS")
	tm.Press("esc")
	tm.WaitGone("Local Graph")
	tm.Type("z")
	tm.WaitFor("z---")
}

func TestLocalGraphShowsTheNeighbourhoodInADarkTheme(t *testing.T) {
	t.Parallel()
	assertGraph(t, darkTheme)
}

func TestLocalGraphShowsTheNeighbourhoodInALightTheme(t *testing.T) {
	t.Parallel()
	assertGraph(t, lightTheme)
}

func TestLocalGraphNavigatesWithArrowsAndOpensNotes(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	graphOpen(t, tm)
	selected := selectedIn(darkTheme)
	tm.Press("right")
	nodeIs(tm, "Notes", selected)
	tm.Press("up", "up", "up")
	nodeIs(tm, "Compost", selected)
	tm.Press("up")
	nodeIs(tm, "Compost", selected)
	tm.Press("down")
	nodeIs(tm, "Missing", selected)
	tm.Press("left")
	nodeIs(tm, " Garden ", selected)
	tm.Press("left")
	nodeIs(tm, "🌱 Seedlings", selected)
	tm.Press("up")
	nodeIs(tm, "日本語ノート", selected)
	tm.Press("home")
	nodeIs(tm, " Garden ", selected)
	tm.Press("right", "up", "up", "up")
	nodeIs(tm, "Compost", selected)
	tm.Press("space")
	tm.WaitFor("LINKED FROM 1")
	nodeIs(tm, " Compost ", selected)
	tm.SnapshotPNG("recentred")
	tm.Press("enter")
	tm.WaitGone("Local Graph")
	tm.WaitFor("Kitchen scraps become soil")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")

	graphOpen(t, tm)
	tm.Press("right", "up")
	nodeIs(tm, "Greenhouse", selected)
	tm.Press("enter")
	tm.WaitFor("Create note “Greenhouse”?")
	tm.Press("esc")
	tm.WaitGone("Create note “Greenhouse”?")
}

func TestLocalGraphMouseSelectsAndOpens(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	clickMenu(t, tm, "Go")
	tm.ClickText("Show Local Graph")
	s := tm.WaitFor("THIS NOTE")
	selected := selectedIn(darkTheme)
	x, y := find(t, s, "🌱 Seedlings")
	tm.Click(x+4, y)
	nodeIs(tm, "🌱 Seedlings", selected)
	tm.ExpectText("Local Graph")
	x, y = find(t, tm.Screen(), "› projects/Notes")
	tm.DoubleClick(x+4, y)
	tm.WaitGone("Local Graph")
	tm.WaitFor("Project notes about the Budget.")
	runPalette(tm, "Show Local Graph")
	tm.WaitFor("LINKED FROM 1")
	tm.Press("esc")
	tm.WaitGone("Local Graph")
}

func TestLocalGraphFollowsEditsAndSurvivesTinyTerminals(t *testing.T) {
	t.Parallel()
	tm := openNote(t, harness.Launch{Config: bare(darkTheme), Cols: 60, Rows: 16, Env: []string{"MDO_ICONS=ascii"}}, "Island.md", "# Island")
	tm.Press("ctrl+end")
	tm.Type("Off to the [[Garden]].")
	graphOpen(t, tm)
	s := tm.WaitFor("LINKS TO 1")
	if !s.Contains("Garden") {
		t.Fatalf("the unsaved link is missing from the graph:\n%s", s.Text())
	}
	tm.SnapshotPNG("tiny")
	tm.Resize(120, 36)
	tm.WaitFor("Arrows move")
	tm.Press("tab")
	tm.WaitFor("TWO STEPS AFTER")
	tm.WaitFor("Compost")
	tm.SnapshotPNG("grown")
	tm.Resize(60, 16)
	tm.WaitFor("THIS NOTE")
	tm.Press("right", "enter")
	tm.WaitGone("Local Graph")
	tm.WaitFor("# Garden.md")
}

func TestOrphansAndUnresolvedPickers(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	tm.Press("alt+shift+o")
	s := tm.WaitFor("Orphans — notes nothing links to")
	if !s.Contains("Island") || s.Contains("▪ Compost") {
		t.Fatalf("orphans are wrong:\n%s", s.Text())
	}
	tm.SnapshotPNG("orphans")
	tm.Press("esc")
	tm.WaitGone("Orphans — notes nothing links to")
	clickMenu(t, tm, "Go")
	tm.ClickText("Show Orphans")
	tm.WaitFor("Orphans — notes nothing links to")
	tm.Type("isl")
	tm.WaitFor("Nothing links here.")
	tm.Press("enter")
	tm.WaitFor("Island.md ×")

	tm.Press("alt+shift+u")
	s = tm.WaitFor("Unresolved links")
	for _, want := range []string{"“Greenhouse” · 1 reference", "“Missing” · 1 reference", "Garden:17"} {
		if !s.Contains(want) {
			t.Errorf("unresolved links lack %q:\n%s", want, s.Text())
		}
	}
	tm.SnapshotPNG("unresolved")
	tm.Type("greenh")
	tm.WaitGone("“Missing”")
	tm.Press("enter")
	tm.WaitFor("Ln 17, Col 9")
	runPalette(tm, "Show Unresolved Links")
	tm.WaitFor("Unresolved links")
	tm.Press("esc")
	tm.WaitGone("Unresolved links")
}
