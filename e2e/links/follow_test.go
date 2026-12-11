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

const backlinkSegmentMinCols = 80

func garden(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	if l.Config == "" {
		l.Config = bare(darkTheme)
	}
	tm := openNote(t, l, "Garden.md", "# Garden")
	if l.Cols == 0 || l.Cols >= backlinkSegmentMinCols {
		tm.WaitFor("2 backlinks")
	}
	return tm
}

func cursorOn(t testing.TB, tm *rig.Term, text string, offset int) {
	t.Helper()
	x, y := find(t, tm.Screen(), text)
	tm.Click(x+offset, y)
	tm.WaitCursor(x+offset, y)
}

func TestFollowByKeyOpensTheNoteAndHistoryGoesBackAndForward(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	cursorOn(t, tm, "[[Compost]]", 3)
	tm.Press("ctrl+]")
	tm.WaitFor("Kitchen scraps become soil")
	tm.WaitFor("Ln 1, Col 1")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
	tm.WaitFor("Ln 7, Col 22")
	tm.Press("alt+.")
	tm.WaitFor("Kitchen scraps become soil")
	tm.Press("alt+.")
	clickMenu(t, tm, "Go")
	disabled := colorOf(themeNamed(darkTheme).Style(theme.MenuItemDisabled).FG)
	tm.ExpectStyleAt("Go Forward", func(c rig.Cell) bool { return c.Fg == disabled })
	tm.ExpectStyleAt("Go Back", func(c rig.Cell) bool { return c.Fg != disabled })
	tm.Press("esc")
	tm.WaitGone("Go Forward")
	tm.ExpectText("Kitchen scraps become soil")
}

func TestFollowToAHeadingAndAMissingHeading(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	cursorOn(t, tm, "[[Compost#Turning", 4)
	tm.Press("ctrl+]")
	tm.WaitFor("Turn it weekly")
	tm.WaitFor("Ln 5, Col 1")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
	cursorOn(t, tm, "[[Compost#No such", 4)
	tm.Press("ctrl+]")
	tm.WaitFor("Heading “No such heading” not found in Compost")
	tm.WaitFor("Ln 1, Col 1")
	tm.SnapshotPNG("heading-missing")
}

func TestFollowByCtrlClickHandlesSubfoldersAmbiguityAndUnicodeNames(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	for _, hop := range []struct{ link, lands string }{
		{"[[Notes]]", "Root level notes."},
		{"[[projects/Notes]]", "Project notes about the Budget."},
		{"[[日本語ノート]]", "庭の記録"},
		{"[[🌱 Seedlings]]", "Started from seed"},
		{"(Compost.md)", "Kitchen scraps become soil"},
	} {
		x, y := find(t, tm.WaitFor(hop.link), hop.link)
		tm.Click(x+3, y, rig.Ctrl)
		tm.WaitFor(hop.lands)
		tm.Press("alt+,")
		tm.WaitFor("Tomatoes need")
	}
	x, y := find(t, tm.Screen(), "Tomatoes")
	tm.Click(x+2, y, rig.Ctrl)
	tm.WaitFor("Tomatoes need")
	tm.ExpectNoText("Kitchen scraps")
}

func TestFollowFromMenuAndPaletteAndReportsWhenThereIsNoLink(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	cursorOn(t, tm, "[[Compost]]", 3)
	clickMenu(t, tm, "Go")
	s := tm.WaitFor("Follow Link")
	for _, item := range []string{"Follow Link", "Go Back", "Go Forward", "Search Notes…", "Find Note…", "Search Tags…", "Show Local Graph", "Ctrl+]", "Alt+,", "Alt+.", "Ctrl+T"} {
		if !s.Contains(item) {
			t.Errorf("the Go menu lacks %q:\n%s", item, s.Text())
		}
	}
	tm.SnapshotPNG("go-menu")
	tm.ClickText("Follow Link")
	tm.WaitFor("Kitchen scraps become soil")
	clickMenu(t, tm, "Go")
	tm.ClickText("Go Back")
	tm.WaitFor("Tomatoes need")
	clickMenu(t, tm, "Go")
	tm.ClickText("Go Forward")
	tm.WaitFor("Kitchen scraps become soil")
	runPalette(tm, "Go Back")
	tm.WaitFor("Tomatoes need")
	runPalette(tm, "Follow Link")
	tm.WaitFor("Kitchen scraps become soil")
	tm.Press("ctrl+]")
	tm.WaitFor("No link under the cursor")
}

func TestHistorySpansQuickOpenAndSurvivesClosedTabs(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("Island")
	tm.WaitFor("Island.md")
	tm.Press("enter")
	tm.WaitFor("Nothing links here.")
	tm.Press("ctrl+w")
	tm.WaitFor("Tomatoes need")
	tm.Press("alt+,")
	tm.WaitFor("Nothing links here.")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
}

func openerScript(t testing.TB) (script, log string) {
	t.Helper()
	dir := t.TempDir()
	script, log = filepath.Join(dir, "opener.sh"), filepath.Join(dir, "opened.log")
	body := "#!/bin/sh\nprintf '%s\\n' \"$1\" >> '" + log + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return script, log
}

func TestFollowExternalLinksUseTheSystemOpener(t *testing.T) {
	t.Parallel()
	script, log := openerScript(t)
	tm := garden(t, harness.Launch{Env: []string{"MDO_OPENER=" + script}})
	cursorOn(t, tm, "https://example.org", 4)
	tm.Press("ctrl+]")
	tm.WaitFor("Opened https://example.org")
	x, y := find(t, tm.Screen(), "[docs]")
	tm.Click(x+2, y, rig.Ctrl)
	tm.WaitFor("Opened https://example.com/docs")
	if got := harness.ReadFile(t, log); got != "https://example.org\nhttps://example.com/docs\n" {
		t.Fatalf("the opener was called with %q", got)
	}
	tm.ExpectNoText("Could not open")
}

func TestFollowExternalLinkReportsAFailingOpener(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{Env: []string{"MDO_OPENER=" + filepath.Join(t.TempDir(), "no-such-opener")}})
	cursorOn(t, tm, "https://example.org", 4)
	tm.Press("ctrl+]")
	tm.WaitFor("Could not open https://example.org")
}

func TestFollowBrokenLinkOffersToCreateTheNote(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	created := filepath.Join(tm.Dir(), "Greenhouse.md")
	cursorOn(t, tm, "[[Greenhouse]]", 4)
	tm.Press("ctrl+]")
	tm.WaitFor("Create note “Greenhouse”?")
	tm.SnapshotPNG("create-confirm")
	tm.Press("esc")
	tm.WaitGone("Create note “Greenhouse”?")
	if _, err := os.Stat(created); err == nil {
		t.Fatal("cancelling still created the note")
	}
	tm.Press("ctrl+]")
	tm.WaitFor("Create note “Greenhouse”?")
	tm.ClickText("Cancel")
	tm.WaitGone("Create note “Greenhouse”?")
	if _, err := os.Stat(created); err == nil {
		t.Fatal("the Cancel button still created the note")
	}
	tm.Press("ctrl+]")
	tm.WaitFor("Create note “Greenhouse”?")
	tm.Press("enter")
	tm.WaitFor("Created Greenhouse.md")
	tm.WaitFor("Greenhouse.md ×")
	if got := harness.ReadFile(t, created); got != "" {
		t.Fatalf("a note without a template should start empty, got %q", got)
	}
	tm.WaitFor("1 backlink")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")
	waitCell(tm, "[[Greenhouse]]", 2, "a resolved link", func(c rig.Cell) bool { return !c.Underlined() })
}

func TestCreatedNotesStartFromTheTemplateSetting(t *testing.T) {
	t.Parallel()
	dir := linksVault(t)
	harness.WriteFile(t, filepath.Join(dir, "meta", "Template.md"), "# {{title}}\n\nPlanted on {{date}}.\n")
	config := bare(darkTheme) + "[notes]\ntemplate = \"meta/Template.md\"\n"
	tm := garden(t, harness.Launch{Dir: dir, Config: config})
	x, y := find(t, tm.Screen(), "[[Greenhouse]]")
	tm.Click(x+4, y, rig.Ctrl)
	tm.WaitFor("Create note “Greenhouse”?")
	tm.ClickText("Create  ")
	tm.WaitFor("# Greenhouse")
	tm.WaitFor("Planted on 20")
	got := harness.ReadFile(t, filepath.Join(dir, "Greenhouse.md"))
	if !strings.HasPrefix(got, "# Greenhouse\n\nPlanted on 20") || strings.Contains(got, "{{") {
		t.Fatalf("template was not applied: %q", got)
	}
}

func TestLinkContextMenuFollowsCopiesAndCreates(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	x, y := find(t, tm.Screen(), "[[Compost]]")
	tm.RightClick(x+3, y)
	s := tm.WaitFor("Copy Link")
	if !s.Contains("Follow Link") {
		t.Fatalf("no Follow Link in the context menu:\n%s", s.Text())
	}
	tm.SnapshotPNG("context-menu")
	tm.ClickText("Copy Link")
	tm.ExpectClipboard("[[Compost]]")
	tm.RightClick(x+3, y)
	tm.ClickText("Follow Link")
	tm.WaitFor("Kitchen scraps become soil")
	tm.Press("alt+,")
	tm.WaitFor("Tomatoes need")

	x, y = find(t, tm.Screen(), "[[Greenhouse]]")
	tm.RightClick(x+3, y)
	tm.ClickText("Create Note “Greenhouse”")
	tm.WaitFor("Create note “Greenhouse”?")
	tm.Press("esc")
	tm.WaitGone("Create note “Greenhouse”?")

	x, y = find(t, tm.Screen(), "https://example.org")
	tm.RightClick(x+3, y)
	tm.WaitFor("Open Link in Browser")
	tm.ClickText("Copy Link Address")
	tm.ExpectClipboard("https://example.org")
	tm.WaitFor("Copied https://example.org")
	tm.WaitGone("Copy Link Address")

	x, y = find(t, tm.Screen(), "Tomatoes")
	tm.RightClick(x+2, y)
	s = tm.WaitFor("Select All")
	if s.Contains("Follow Link") || s.Contains("Copy Link") {
		t.Fatalf("link items shown away from a link:\n%s", s.Text())
	}
	tm.Press("esc")
}

func TestFileOutsideTheVaultStillFollowsLinksIntoIt(t *testing.T) {
	t.Parallel()
	outside := filepath.Join(t.TempDir(), "Loose.md")
	harness.WriteFile(t, outside, "# Loose\n\nPoints at [[Compost]] and [[Nowhere Else]].\n")
	tm := start(t, harness.Launch{Config: bare(darkTheme), Args: []string{".", outside}})
	s := tm.WaitFor("# Loose")
	if s.Contains("backlink") {
		t.Fatalf("a file outside the vault shows a backlink count:\n%s", s.Text())
	}
	cursorOn(t, tm, "[[Compost]]", 3)
	tm.Press("ctrl+]")
	tm.WaitFor("Kitchen scraps become soil")
	tm.Press("alt+,")
	tm.WaitFor("# Loose")
	tm.Press("alt+b")
	tm.WaitFor("Open a note to see backlinks.")
	tm.Press("alt+r")
	tm.WaitFor("This file is not in the notes folder")
	tm.Press("ctrl+t")
	tm.WaitFor("Find Anything")
	tm.Type("Loose")
	tm.WaitFor("No results for “Loose”")
}

func TestTagsOpenATagSearchByKeyClickAndContextMenu(t *testing.T) {
	t.Parallel()
	tm := garden(t, harness.Launch{})
	cursorOn(t, tm, "#todo", 2)
	tm.Press("ctrl+]")
	tm.WaitFor("Find Anything")
	tm.WaitFor("3 notes")
	tm.ExpectText("tag:#todo")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	x, y := find(t, tm.Screen(), "#todo")
	tm.Click(x+4, y, rig.Ctrl)
	tm.WaitFor("3 notes")
	tm.Press("esc")
	tm.WaitGone("Find Anything")
	tm.RightClick(x+2, y)
	tm.ClickText("Search Tag #todo")
	tm.WaitFor("3 notes")
	tm.Press("down", "enter")
	tm.WaitGone("Find Anything")
	tm.ExpectNoText("Could not open")
}
