package e2e

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestQARightClickElsewhereMovesAnOpenContextMenu(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}, cols: 100, rows: 30})
	tm.WaitFor("Markdown Office sample vault")
	tm.RightClick(60, 12)
	tm.WaitFor("Select All")
	tm.RightClick(treeNameX+2, treeRowOf(t, tm, "Roadmap.md"))
	tm.WaitFor("Rename…")
	tm.ExpectNoText("Select All")
	tm.RightClick(60, 12)
	tm.WaitFor("Select All")
	tm.ExpectNoText("Rename…")
	before := caretPosition.FindString(statusLine(tm.Screen()))
	tm.Click(50, 26)
	tm.WaitGone("Select All")
	if after := caretPosition.FindString(statusLine(tm.Screen())); after != before || before == "" {
		t.Fatalf("a click that only dismisses the menu must not move the cursor: %q then %q", before, after)
	}
}

func TestQAClosingTheActiveTabReturnsToTheLastUsedOne(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	tm.Press("alt+1")
	expectActive(tm, "a.md", "alpha")
	tm.Press("alt+3")
	expectActive(tm, "c.md", "charlie")
	tm.Press("alt+1")
	expectActive(tm, "a.md", "alpha")
	tm.Press("ctrl+w")
	expectTabs(tm, "b.md", "c.md")
	expectActive(tm, "c.md", "charlie")
	tm.Press("ctrl+w")
	expectTabs(tm, "b.md")
	expectActive(tm, "b.md", "bravo")
}

func TestQAReopenClosedTabBringsBackTheFileAndItsCursor(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("reopen closed tab")
	tm.WaitFor("No matching commands")
	tm.Press("esc")
	tm.WaitGone("Command Palette")
	tm.Press("alt+2")
	expectActive(tm, "b.md", "bravo")
	tm.Press("right", "right", "right")
	chromeStatusHas(tm, "Ln 1, Col 4")
	tm.Press("ctrl+w")
	expectTabs(tm, "a.md", "c.md")
	tm.Press("ctrl+w")
	expectTabs(tm, "a.md")
	paletteQuery(tm, "reopen closed tab")
	tm.WaitFor("Reopen Closed Tab")
	tm.Press("enter")
	expectTabs(tm, "a.md", "c.md")
	expectActive(tm, "c.md", "charlie")
	paletteQuery(tm, "reopen closed tab")
	tm.WaitFor("Reopen Closed Tab")
	tm.Press("enter")
	expectTabs(tm, "a.md", "c.md", "b.md")
	expectActive(tm, "b.md", "bravo")
	chromeStatusHas(tm, "Ln 1, Col 4")
}

func TestQATabContextMenuClosesToTheRightAndAll(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	tm.RightClick(tabX(t, tm, "a.md"), tabRow)
	tm.WaitFor("Close Tabs to the Right")
	tm.ExpectText("Close All Tabs")
	tm.ExpectText("Reopen Closed Tab")
	tm.ClickText("Close Tabs to the Right")
	expectTabs(tm, "a.md")
	expectActive(tm, "a.md", "alpha")
	tm.RightClick(tabX(t, tm, "a.md"), tabRow)
	tm.WaitFor("Close Tabs to the Right")
	tm.ClickText("Close Tabs to the Right")
	tm.ExpectText("Close All Tabs")
	tm.ClickText("Reopen Closed Tab")
	expectTabs(tm, "a.md", "b.md")
	tm.RightClick(tabX(t, tm, "a.md"), tabRow)
	tm.WaitFor("Close All Tabs")
	tm.ClickText("Close All Tabs")
	expectTabs(tm, "Welcome")
}

func qaPaletteInput(s *rig.Screen) string {
	_, y, ok := s.Find("Command Palette")
	if !ok {
		return ""
	}
	line := s.Line(y + 1)
	_, after, found := strings.Cut(line, "⌕")
	if !found {
		return ""
	}
	before, _, _ := strings.Cut(after, "│")
	return strings.TrimSpace(before)
}

func qaPaletteShows(t testing.TB, tm *rig.Term, want string) {
	t.Helper()
	tm.WaitForFunc("the palette input to read "+want, func(s *rig.Screen) bool { return qaPaletteInput(s) == want })
}

func TestQAPaletteInputUndoesCutsCopiesAndPastes(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}, cols: 100, rows: 30})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("zen mode")
	qaPaletteShows(t, tm, "zen mode")
	tm.Press("ctrl+a", "ctrl+x")
	tm.WaitFor("Type a command")
	tm.ExpectClipboard("zen mode")
	tm.Press("ctrl+z")
	qaPaletteShows(t, tm, "zen mode")
	tm.Press("ctrl+y")
	tm.WaitFor("Type a command")
	tm.Press("ctrl+v")
	qaPaletteShows(t, tm, "zen mode")
	tm.Press("ctrl+v")
	qaPaletteShows(t, tm, "zen modezen mode")
	tm.Press("ctrl+z")
	qaPaletteShows(t, tm, "zen mode")
	tm.Press("alt+left", "shift+home", "ctrl+c")
	tm.ExpectClipboard("zen ")
	tm.Press("backspace")
	qaPaletteShows(t, tm, "mode")
	tm.Press("esc")
	tm.WaitGone("Command Palette")
	chromeStatusLacks(tm, "●")
	chromeStatusHas(tm, "Ln 1, Col 1")
}
