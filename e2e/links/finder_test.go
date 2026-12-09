package links_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func finderOpen(t testing.TB, tm *rig.Term) *rig.Screen {
	t.Helper()
	tm.Press("ctrl+t")
	tm.WaitFor("Find Anything")
	return tm.WaitFor("RECENT NOTES")
}

func assertFinderSearch(t *testing.T, themeID string) {
	th := themeNamed(themeID)
	tm := garden(t, harness.Launch{Config: bare(themeID)})
	s := finderOpen(t, tm)
	for _, want := range []string{"Search inside every note", "words · \"exact phrase\" · tag:#name · path:folder", "Enter open", "▪ Garden"} {
		if !s.Contains(want) {
			t.Errorf("the empty finder lacks %q:\n%s", want, s.Text())
		}
	}
	tm.SnapshotPNG("recent")
	tm.Type("weekly")
	s = tm.WaitFor("1 line in 1 note")
	match := colorOf(th.Style(theme.PickerMatch).FG)
	active := colorOf(th.Style(theme.FindMatchActive).BG)
	x, y := find(t, s, "Turn it weekly with a fork.")
	if c := s.Cell(x+8, y); c.Fg != match {
		t.Errorf("the hit in the result list is not emphasised: %+v", c)
	}
	if c := s.Cell(x, y); c.Fg == match {
		t.Errorf("the text around the hit is emphasised: %+v", c)
	}
	hits := s.FindAll("Turn it weekly with a fork.")
	if len(hits) != 2 {
		t.Fatalf("want the hit in the list and in the preview, found %d:\n%s", len(hits), s.Text())
	}
	if c := s.Cell(hits[1].X+8, hits[1].Y); c.Bg != active {
		t.Errorf("the hit in the preview is not highlighted: %+v", c)
	}
	if c := s.Cell(hits[1].X, hits[1].Y); c.Bg == active {
		t.Errorf("the preview highlights more than the hit: %+v", c)
	}
	tm.SnapshotPNG("hit")
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("Compost.md ×")
	tm.WaitFor("Ln 7, Col 15")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
}

func TestFinderSearchesTextAndOpensAtTheHitInADarkTheme(t *testing.T) {
	t.Parallel()
	assertFinderSearch(t, darkTheme)
}

func TestFinderSearchesTextAndOpensAtTheHitInALightTheme(t *testing.T) {
	t.Parallel()
	assertFinderSearch(t, lightTheme)
}

func clearQuery(tm *rig.Term) {
	tm.Press("ctrl+a", "backspace")
}

func TestFinderUnderstandsTheQuerySyntax(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	finderOpen(t, tm)
	tm.Type("tag:#todo")
	s := tm.WaitFor("3 notes")
	for _, want := range []string{"Compost", "Garden", "Sample Vault"} {
		if !s.Contains("▪ " + want) {
			t.Errorf("tag:#todo misses %q:\n%s", want, s.Text())
		}
	}
	tm.Type(" scraps")
	tm.WaitFor("1 line in 1 note")
	clearQuery(tm)
	tm.WaitFor("RECENT NOTES")
	tm.Type("path:projects notes")
	s = tm.WaitFor("in 1 note")
	if !s.Contains("Project notes about the Budget.") {
		t.Fatalf("path: filter did not narrow to the subfolder:\n%s", s.Text())
	}
	clearQuery(tm)
	tm.Type("\"so does\"")
	tm.WaitFor("1 line in 1 note")
	tm.WaitFor("and so does the Plot.")
	clearQuery(tm)
	tm.Type("does so")
	tm.WaitFor("1 line in 1 note")
	clearQuery(tm)
	tm.Type("\"does so\"")
	s = tm.WaitFor("No results for")
	if !s.Contains("Try fewer words, or press Tab") {
		t.Fatalf("the no-results state gives no way forward:\n%s", s.Text())
	}
	tm.SnapshotPNG("no-results")
	tm.Press("enter")
	tm.ExpectText("Find Anything")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.Type("y")
	tm.WaitFor("y---")
}

func TestFinderSwitchesModesByTabPrefixAndClick(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	finderOpen(t, tm)
	selected := colorOf(themeNamed(darkTheme).Style(theme.PickerItemSelected).BG)
	tm.Press("tab")
	tm.WaitFor("Type a name. A new name offers to create the note.")
	tm.ExpectStyleAt("@ Notes", func(c rig.Cell) bool { return c.Bg == selected })
	tm.Press("tab")
	tm.WaitFor("Pick a tag to list the notes that carry it.")
	tm.Press("tab")
	tm.WaitFor("Jump straight to a section of any note.")
	tm.Press("tab")
	tm.WaitFor("RECENT NOTES")
	tm.Press("shift+tab")
	tm.WaitFor("Jump straight to a section of any note.")
	tm.Press("backspace")
	tm.WaitFor("RECENT NOTES")
	tm.Type("#")
	tm.WaitFor("5 tags")
	tm.Press("backspace")
	tm.WaitFor("RECENT NOTES")
	tm.Type("@")
	tm.WaitFor("Type a name.")
	tm.Press("backspace")
	tm.Type(">")
	tm.WaitFor("headings")
	tm.ClickText("# Tags")
	tm.WaitFor("5 tags")
	tm.ClickText("Text ")
	tm.WaitFor("RECENT NOTES")
	tm.Type("garden")
	tm.WaitFor("4 lines in 4 notes")
	tm.Press("tab")
	s := tm.WaitFor("Type a name.")
	if !s.Contains("⌕ garden") && !s.Contains("garden") {
		t.Fatalf("switching mode dropped the query:\n%s", s.Text())
	}
	tm.WaitGone("4 lines in 4 notes")
}

func TestFinderFindsNotesByNameAndAliasAndCreatesMissingOnes(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	tm.Press("alt+n")
	tm.WaitFor("Type a name.")
	tm.Type("allot")
	s := tm.WaitFor("Allotment")
	if !s.Contains("Garden") {
		t.Fatalf("an alias should lead to its note:\n%s", s.Text())
	}
	tm.SnapshotPNG("alias")
	clearQuery(tm)
	tm.Type("proj not")
	tm.WaitFor("Project notes about the Budget.")
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("projects/Notes.md")
	tm.Press("alt+n")
	tm.WaitFor("Type a name.")
	tm.Type("Wild Meadow")
	s = tm.WaitFor("Create note “Wild Meadow”")
	if !s.Contains("A new note will be created at") || !s.Contains("Wild Meadow.md") {
		t.Fatalf("the create row does not say where the note goes:\n%s", s.Text())
	}
	tm.SnapshotPNG("create")
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("Created Wild Meadow.md")
	tm.WaitFor("Wild Meadow.md ×")
	if _, err := os.Stat(filepath.Join(tm.Dir(), "Wild Meadow.md")); err != nil {
		t.Fatal(err)
	}
}

func TestFinderTagsLeadToTheirNotesAndHeadingsJumpToSections(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	clickMenu(t, tm, "Go")
	tm.ClickText("Search Tags…")
	s := tm.WaitFor("5 tags")
	if !s.Contains("3 notes tagged #todo") || !s.Contains("outdoors/soil") {
		t.Fatalf("the tag list or its preview is incomplete:\n%s", s.Text())
	}
	tm.SnapshotPNG("tags")
	tm.Type("soil")
	tm.WaitFor("1 note tagged #outdoors/soil")
	tm.Press("enter")
	tm.WaitFor("Kitchen scraps become soil.")
	s = tm.WaitFor("1 note")
	if !s.Contains("tag:#outdoors/soil") {
		t.Fatalf("picking a tag did not turn into a tag query:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("Compost.md ×")

	runPalette(tm, "Search Headings")
	tm.WaitFor("Jump straight to a section of any note.")
	tm.Type("ratio")
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("Ln 10, Col 1")
	tm.Press("alt+shift+h")
	tm.WaitFor("Jump straight to a section of any note.")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.Press("alt+shift+t")
	tm.WaitFor("5 tags")
}

func TestFinderKeepsOpenWhileOpeningAndMovesWithTheKeyboard(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	finderOpen(t, tm)
	tm.Type("\"Section 12\"")
	tm.WaitFor("1 line in 1 note")
	tm.Press("alt+enter")
	tm.WaitFor("Long.md ×")
	tm.ExpectText("Find Anything")
	clearQuery(tm)
	tm.Type("garden")
	tm.WaitFor("4 lines in 4 notes")
	const gardenPreview = "  2  aliases: [Plot, Allotment]"
	tm.WaitFor(gardenPreview)
	tm.Press("ctrl+end")
	tm.WaitGone(gardenPreview)
	tm.Press("ctrl+home")
	tm.WaitFor(gardenPreview)
	tm.Press("pgdown")
	tm.WaitGone(gardenPreview)
	tm.Press("pgup")
	tm.WaitFor(gardenPreview)
	tm.Press("down", "down")
	tm.WaitGone(gardenPreview)
	tm.Press("up", "up")
	tm.WaitFor(gardenPreview)
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.ExpectText("Long.md ×")
}

func TestFinderOpensWithCtrlShiftFOnKittyAndKeepsOpenWithCtrlEnter(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Keyboard: rig.KeyboardKitty})
	tm.Press("ctrl+shift+f")
	tm.WaitFor("RECENT NOTES")
	tm.Type("weekly")
	tm.WaitFor("1 line in 1 note")
	tm.Press("ctrl+enter")
	tm.WaitFor("Compost.md ×")
	tm.ExpectText("Find Anything")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
}

func TestFinderMouseSelectsOpensAndScrolls(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	finderOpen(t, tm)
	tm.Type("garden")
	s := tm.WaitFor("4 lines in 4 notes")
	x, y := find(t, s, "▪ Compost")
	tm.Click(x+3, y)
	tm.WaitFor("  3  Kitchen scraps become soil.")
	tm.ExpectText("Find Anything")
	x, y = find(t, tm.Screen(), "Started from seed")
	tm.DoubleClick(x+3, y)
	tm.WaitGone("Find Anything")
	tm.WaitFor("🌱 Seedlings.md ×")
	tm.WaitFor("6 selected  Ln 3, Col 34")

	tm.Press("ctrl+t")
	tm.WaitFor("RECENT NOTES")
	tm.Type(">")
	s = tm.WaitFor("38 headings")
	x, y = find(t, s, "≡ Compost")
	tm.Wheel(x+2, y, 2)
	tm.WaitGone("≡ Compost")
	tm.Wheel(x+2, y, -2)
	s = tm.WaitFor("≡ Compost")
	sx, sy := find(t, s, "≡ Section 1 ")
	tm.Click(sx+3, sy)
	s = tm.WaitFor("## Section 1")
	px, py := find(t, s, "## Section 1")
	top := func(s *rig.Screen) string { return strings.TrimSpace(s.Region(px-8, y, 30, 1).Text()) }
	first := top(s)
	scrolled := func(s *rig.Screen) bool { return top(s) != first }
	restored := func(s *rig.Screen) bool { return top(s) == first }
	tm.Wheel(px+4, py, 2)
	tm.WaitForFunc("the preview to scroll down", scrolled)
	tm.Wheel(px+4, py, -2)
	tm.WaitForFunc("the preview to scroll back", restored)
	tm.Press("alt+down")
	tm.WaitForFunc("the preview to scroll by key", scrolled)
	tm.Press("alt+up")
	tm.WaitForFunc("the preview to scroll back by key", restored)
	tm.ExpectText("≡ Compost")
}

func TestFinderInATinyAsciiTerminalAndAcrossResizes(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Cols: 60, Rows: 16, Env: []string{"MDO_ICONS=ascii"}})
	tm.Press("ctrl+t")
	tm.WaitFor("RECENT NOTES")
	tm.Type("weekly")
	s := tm.WaitFor("Turn it weekly with a fork.")
	if len(s.FindAll("Turn it weekly")) != 1 {
		t.Fatalf("a narrow finder should drop the preview pane:\n%s", s.Text())
	}
	for _, y := range []int{0, 15} {
		if strings.ContainsAny(s.Line(y), "⌕▪≡") {
			t.Errorf("non-ascii glyph on row %d: %q", y, s.Line(y))
		}
	}
	if strings.ContainsAny(s.Text(), "⌕▪≡›") {
		t.Errorf("non-ascii icons in ascii mode:\n%s", s.Text())
	}
	tm.SnapshotPNG("tiny")
	tm.Resize(120, 36)
	tm.WaitForFunc("the preview pane to appear", func(s *rig.Screen) bool { return len(s.FindAll("Turn it weekly")) == 2 })
	tm.SnapshotPNG("grown")
	tm.Resize(60, 16)
	tm.WaitForFunc("the preview pane to go", func(s *rig.Screen) bool { return len(s.FindAll("Turn it weekly")) == 1 })
	tm.Press("enter")
	tm.WaitGone("Find Anything")
	tm.WaitFor("Ln 7, Col 15")
}
