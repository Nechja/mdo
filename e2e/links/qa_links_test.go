package links_test

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func vaultWith(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := linksVault(t)
	for name, content := range files {
		harness.WriteFile(t, filepath.Join(dir, name), content)
	}
	return dir
}

func TestBlockReferenceCompletionOffersBlockIdentifiers(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Blocks.md": "# Blocks\n\nFirst paragraph. ^first\n\nSecond one here ^second-para\n\n```\ncode ^nope\n```\n",
	})
	tm := island(t, harness.Launch{Dir: dir})
	tm.Type("[[Blocks#^")
	s := tm.WaitFor("^second-para")
	if !s.Contains("^first") || !s.Contains("First paragraph.") || s.Contains("^nope") {
		t.Fatalf("the block popup is wrong:\n%s", s.Text())
	}
	tm.Type("sec")
	tm.WaitGone("^first")
	tm.Press("enter")
	lastLine(tm, "[[Blocks#^second-para]]")
	tm.WaitFor("Ln 4, Col 24")
	tm.Press("ctrl+z")
	lastLine(tm, "[[Blocks#^sec]]")
	tm.Press("ctrl+y")
	lastLine(tm, "[[Blocks#^second-para]]")
	tm.WaitFor("Ln 4, Col 24")
	tm.Type(" local ^mine")
	tm.Press("enter")
	tm.Type("[[#^")
	tm.WaitFor("^mine")
	tm.Press("tab")
	tm.WaitForFunc("the local block reference", func(s *rig.Screen) bool {
		return strings.TrimSpace(s.Line(6)) == "5 [[#^mine]]"
	})
	x, y := find(t, tm.Screen(), "[[Blocks#^second-para]]")
	tm.Click(x+4, y, rig.Ctrl)
	tm.WaitFor("Blocks.md ×")
	tm.WaitFor("Ln 5, Col 1")
}

func TestCtrlClickFollowsEvenRightAfterAnotherClick(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	x, y := find(t, tm.Screen(), "[[Compost]]")
	tm.Click(x+3, y)
	tm.Click(x+3, y, rig.Ctrl)
	tm.WaitFor("Kitchen scraps become soil")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
	tm.Click(x+3, y)
	tm.Click(x+3, y)
	tm.Click(x+3, y, rig.Ctrl)
	tm.WaitFor("Kitchen scraps become soil")
}

func TestRenameTargetFromTheContextMenuAndThePalette(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	x, y := find(t, tm.Screen(), "[[Compost]]")
	tm.RightClick(x+3, y)
	tm.WaitFor("Follow Link")
	tm.ClickText("Rename Target…")
	tm.WaitFor("New name for Compost")
	tm.Press("esc")
	tm.WaitGone("New name for Compost")
	tm.ExpectText("need the [[Compost]] heap")
	tm.RightClick(x+3, y)
	tm.ClickText("Rename Target…")
	tm.WaitFor("New name for Compost")
	tm.Press("ctrl+a")
	tm.Type("Garden")
	tm.WaitFor("Garden.md already exists")
	tm.Press("ctrl+a")
	tm.Type("Humus")
	tm.Press("enter")
	tm.WaitFor("Renamed to Humus, updated 4 links")
	tm.WaitFor("need the [[Humus]] heap")
	tm.WaitFor("[markdown link](Humus.md)")
	if _, err := filepath.Glob(filepath.Join(tm.Dir(), "Humus.md")); err != nil {
		t.Fatal(err)
	}
	if got := harness.ReadFile(t, filepath.Join(tm.Dir(), "Humus.md")); !strings.HasPrefix(got, "# Compost") {
		t.Fatalf("the renamed note lost its content: %q", got)
	}
	cursorOn(t, tm, "[[Humus#Turning", 4)
	runPalette(tm, "Rename Link Target…")
	tm.WaitFor("New name for Humus")
	tm.Press("ctrl+a")
	tm.Type("Soil")
	tm.Press("enter")
	tm.WaitFor("[[Soil#Turning the heap]]")
	cursorOn(t, tm, "Tomatoes", 2)
	runPalette(tm, "Rename Link Target…")
	tm.WaitFor("No link under the cursor")
	cursorOn(t, tm, "[[Greenhouse]]", 4)
	runPalette(tm, "Rename Link Target…")
	tm.WaitFor("does not point to a note")
}

func TestFindNoteOpensFromTheMenuThePaletteAndItsKey(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	active := colorOf(themeNamed(darkTheme).Style(theme.PickerItemSelected).BG)
	notesMode := func() {
		t.Helper()
		tm.WaitFor("Find Anything")
		tm.WaitForFunc("the Notes mode to be the active one", func(s *rig.Screen) bool {
			x, y, ok := s.Find("@ Notes")
			return ok && s.Cell(x, y).Bg == active
		})
	}
	clickMenu(t, tm, "Go")
	tm.ClickText("Find Note…")
	notesMode()
	tm.Type("compo")
	tm.WaitFor("▪ Compost")
	tm.Press("enter")
	tm.WaitFor("Kitchen scraps become soil")
	runPalette(tm, "Find Note…")
	notesMode()
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.Press("alt+n")
	notesMode()
	tm.Type("isl")
	tm.WaitFor("▪ Island")
	tm.Press("enter")
	tm.WaitFor("Nothing links here.")
}

func TestOrphansAndUnresolvedLinksOpenFromEverySurface(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	const orphans, unresolved = "Orphans — notes nothing links to", "Unresolved links"
	closePicker := func(title string) {
		t.Helper()
		tm.Press("esc")
		tm.WaitGone(title)
	}
	clickMenu(t, tm, "Go")
	tm.ClickText("Show Orphans")
	s := tm.WaitFor(orphans)
	if !s.Contains("▪ Island") || !s.Contains("▪ Long file  Long") || !s.Contains("▪ Deck demo  projects/Slides") {
		t.Fatalf("the orphan list is incomplete:\n%s", s.Text())
	}
	if s.Contains("Island  Island") {
		t.Fatalf("an orphan whose title is its file name repeats it:\n%s", s.Text())
	}
	closePicker(orphans)
	runPalette(tm, "Show Orphans")
	tm.WaitFor(orphans)
	closePicker(orphans)
	tm.Press("alt+shift+o")
	tm.WaitFor(orphans)
	tm.Type("isl")
	tm.Press("enter")
	tm.WaitFor("Nothing links here.")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")

	clickMenu(t, tm, "Go")
	tm.ClickText("Show Unresolved Links")
	s = tm.WaitFor(unresolved)
	if !s.Contains("“Greenhouse” · 1 reference") || !s.Contains("“Missing” · 1 reference") {
		t.Fatalf("the unresolved list is incomplete:\n%s", s.Text())
	}
	closePicker(unresolved)
	runPalette(tm, "Show Unresolved Links")
	tm.WaitFor(unresolved)
	closePicker(unresolved)
	tm.Press("alt+shift+u")
	tm.WaitFor(unresolved)
	tm.Type("greenh")
	tm.Press("enter")
	tm.WaitGone(unresolved)
	tm.WaitFor("Ln 17, Col 9")
}

func TestFinderPreviewShiftsEveryLineTogetherForAFarHit(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("lorem ipsum dolor sit amet ", 8)
	dir := vaultWith(t, map[string]string{
		"Wide.md": "# Wide\n\nshort line before\n" + long + "NEEDLEWORD tail\nshort line after\n",
	})
	tm := garden(t, harness.Launch{Dir: dir})
	finderOpen(t, tm)
	tm.Type("needleword")
	s := tm.WaitFor("1 line in 1 note")
	if hits := s.FindAll("NEEDLEWORD tail"); len(hits) != 2 {
		t.Fatalf("want the hit in the list and in the preview, found %d:\n%s", len(hits), s.Text())
	}
	for _, shifted := range []string{"short line before", "short line after", "# Wide"} {
		if s.Contains(shifted) {
			t.Errorf("%q stayed in place while the hit line scrolled sideways:\n%s", shifted, s.Text())
		}
	}
	tm.Press("ctrl+a")
	tm.Type("short")
	s = tm.WaitFor("2 lines in 1 note")
	if !s.Contains("short line before") || !s.Contains("# Wide") {
		t.Fatalf("a near hit must not shift the preview:\n%s", s.Text())
	}
}

func TestLocalGraphIsOnlyAsTallAsItsNeighbourhoodAndCountsNotes(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	s := graphOpen(t, tm)
	if !s.Contains("LINKED FROM 2 NOTES") || !s.Contains("LINKS TO 7 NOTES") {
		t.Fatalf("the captions do not say what they count:\n%s", s.Text())
	}
	height := func(s *rig.Screen) int {
		_, top, _ := s.Find("╭─ Local Graph")
		_, bottom, _ := s.Find("Arrows move")
		return bottom - top
	}
	if got := height(s); got != 11 {
		t.Fatalf("seven neighbours need eleven rows, the overlay has %d:\n%s", got, s.Text())
	}
	tm.Press("right")
	tm.Press("space")
	s = tm.WaitFor("LINKED FROM 1 NOTE ")
	if !s.Contains("LINKS TO 0 NOTES") {
		t.Fatalf("the recentred graph has the wrong captions:\n%s", s.Text())
	}
	if got := height(s); got != 5 {
		t.Fatalf("a single row of neighbours must not leave blank rows, the overlay has %d rows:\n%s", got, s.Text())
	}
}

func TestReferenceStyleLinksAndSetextHeadingsResolve(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Refs.md": "# Refs\n\nSee [the heap][heap] and [missing][nowhere] and [gone][lost].\n\n[heap]: Compost.md#Ratios \"Numbers\"\n[lost]: Lost.md\n\nSetext Title\n============\n\nJump to [[Refs#Setext Title]] or [[#Setext Title]] or [[#No Such]].\n",
	})
	tm := openNote(t, harness.Launch{Config: bare(darkTheme), Dir: dir}, "Refs.md", "# Refs")
	th := themeNamed(darkTheme)
	resolved, broken := colorOf(th.Style(theme.MDWikilink).FG), colorOf(th.Style(theme.MDWikilinkBroken).FG)
	waitCell(tm, "[the heap][heap]", 12, "a resolved reference", func(c rig.Cell) bool { return c.Fg == resolved })
	waitCell(tm, "[gone][lost]", 8, "a broken reference", func(c rig.Cell) bool { return c.Fg == broken })
	x, y := find(t, tm.Screen(), "[the heap]")
	tm.Click(x+3, y, rig.Ctrl)
	tm.WaitFor("Compost.md ×")
	tm.WaitFor("Ln 10, Col 1")
	s := tm.WaitFor("5 backlinks")
	if !s.Contains("## Ratios") {
		t.Fatalf("the heading of the reference is not shown:\n%s", s.Text())
	}
	tm.Press("alt+,")
	tm.WaitFor("# Refs")
	x, y = find(t, tm.Screen(), "[missing][nowhere]")
	tm.Click(x+3, y, rig.Ctrl)
	tm.ExpectNoText("Create note")
	x, y = find(t, tm.Screen(), "[[#Setext Title]]")
	tm.Click(x+5, y, rig.Ctrl)
	tm.WaitFor("Ln 8, Col 1")
	x, y = find(t, tm.Screen(), "[[Refs#Setext Title]]")
	if c := tm.Screen().Cell(x+8, y); c.Fg == broken {
		t.Errorf("a link to a setext heading is drawn as broken: %+v", c)
	}
	waitCell(tm, "[[#No Such]]", 4, "untouched by the setext support", func(c rig.Cell) bool { return true })
	cursorOn(t, tm, "[[#No Such]]", 4)
	tm.Press("ctrl+]")
	tm.WaitFor("Heading “No Such” not found in this note")
}

func TestRenamingAFolderRewritesEveryKindOfLinkIntoIt(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Refs.md": "# Refs\n\nSee [the budget][bud] and [[projects/Budget]] and [inline](projects/Budget.md) and [[Budget]].\n\n[bud]: projects/Budget.md \"Numbers\"\n",
	})
	tm := openNote(t, harness.Launch{Config: themed(darkTheme), Cols: 150, Dir: dir}, "Refs.md", "# Refs")
	x, y := find(t, tm.WaitFor("▸ projects"), "▸ projects")
	tm.RightClick(x+3, y)
	tm.ClickText("Rename…")
	tm.WaitFor("New name for projects")
	tm.Press("ctrl+a")
	tm.Type("work")
	tm.Press("enter")
	tm.WaitFor("Renamed to work")
	tm.WaitFor("[bud]: work/Budget.md \"Numbers\"")
	tm.WaitFor("[[work/Budget]] and [inline](work/Budget.md) and [[Budget]].")
	want := "# Refs\n\nSee [the budget][bud] and [[work/Budget]] and [inline](work/Budget.md) and [[Budget]].\n\n[bud]: work/Budget.md \"Numbers\"\n"
	tm.WaitForFunc("the rewritten note to be saved", func(*rig.Screen) bool {
		return harness.ReadFile(t, filepath.Join(dir, "Refs.md")) == want
	})
	if got := harness.ReadFile(t, filepath.Join(dir, "Roadmap.md")); !strings.Contains(got, "[[work/Budget]]") {
		t.Fatalf("a closed note was not rewritten: %q", got)
	}
	x, y = find(t, tm.Screen(), "[the budget]")
	tm.Click(x+3, y, rig.Ctrl)
	tm.WaitFor("Budget.md ×")
	tm.WaitFor("Back to [[Roadmap]].")
}

func TestUnlinkedMentionsSkipCodeSpansAndFences(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{
		"Code.md": "# Code\n\n`Compost` in code and Compost outside.\n\n```\nCompost fenced\n```\n",
	})
	tm := openNote(t, harness.Launch{Config: bare(darkTheme), Cols: 130, Dir: dir}, "Compost.md", "# Compost")
	panelOpen(t, tm)
	s := tm.WaitFor("Compost outsid")
	tm.WaitForFunc("exactly one unlinked mention", func(s *rig.Screen) bool {
		x, y, ok := s.Find("UNLINKED MENTIONS")
		return ok && strings.HasSuffix(strings.TrimRight(s.Line(y)[x:], " "), " 1")
	})
	if s.Contains("fenced") {
		t.Fatalf("a mention inside a code fence is offered:\n%s", s.Text())
	}
	tm.Press("end", "right", "enter")
	tm.WaitFor("Linked the mention in Code")
	if got := harness.ReadFile(t, filepath.Join(dir, "Code.md")); got != "# Code\n\n`Compost` in code and [[Compost]] outside.\n\n```\nCompost fenced\n```\n" {
		t.Fatalf("the wrong mention was linked: %q", got)
	}
}
