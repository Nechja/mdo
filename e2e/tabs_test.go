package e2e

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func threeTabs(t *testing.T, l launch) (*rig.Term, string) {
	t.Helper()
	l.dir = vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n", "c.md": "charlie\n"})
	l.args = []string{"a.md", "b.md", "c.md"}
	l.config += autosaveOff
	tm := start(t, l)
	tm.WaitFor("charlie")
	waitTabGlyph(tm, "a.md", closeGlyph)
	return tm, l.dir
}

func expectActive(tm *rig.Term, name, body string) {
	tm.WaitForFunc("active tab "+name+" showing "+body, func(s *rig.Screen) bool {
		_, rows := s.Size()
		return strings.HasPrefix(strings.TrimLeft(s.Line(rows-1), " "), name) && s.Contains(body)
	})
}

func expectTabs(tm *rig.Term, names ...string) *rig.Screen {
	return tm.WaitForFunc("tab bar shows exactly "+strings.Join(names, ", "), func(s *rig.Screen) bool {
		return strings.Join(tabNames(s), ",") == strings.Join(names, ",")
	})
}

func tabNames(s *rig.Screen) []string {
	var names []string
	fields := strings.Fields(s.Line(tabRow))
	for i, f := range fields {
		if (f == closeGlyph || f == dirtyGlyph) && i > 0 {
			names = append(names, fields[i-1])
		}
	}
	return names
}

func tabX(t testing.TB, tm *rig.Term, name string) int {
	t.Helper()
	return findOnRow(t, rowContains(tm, tabRow, name), tabRow, name)
}

func tabHasGlyph(s *rig.Screen, name, glyph string) bool {
	fields := strings.Fields(s.Line(tabRow))
	for i := 0; i+1 < len(fields); i++ {
		if fields[i] == name && fields[i+1] == glyph {
			return true
		}
	}
	return false
}

func waitTabGlyph(tm *rig.Term, name, glyph string) *rig.Screen {
	return tm.WaitForFunc("tab "+name+" shows "+glyph, func(s *rig.Screen) bool {
		return tabHasGlyph(s, name, glyph)
	})
}

func closeX(t testing.TB, tm *rig.Term, name string) int {
	t.Helper()
	s := rowContains(tm, tabRow, name)
	x := findOnRow(t, s, tabRow, name) + len([]rune(name))
	cols, _ := s.Size()
	for ; x < cols; x++ {
		c := s.Cell(x, tabRow).Content
		if c == closeGlyph || c == dirtyGlyph {
			return x
		}
	}
	t.Fatalf("no close/dirty glyph after tab %q on row %d: %q", name, tabRow, s.Line(tabRow))
	return -1
}

func TestTabBarListsOpenFilesAndHighlightsActive(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	expectTabs(tm, "a.md", "b.md", "c.md")
	expectActive(tm, "c.md", "charlie")
	activeFg, activeBg := themeColor("rainbow-dark", theme.TabActive)
	inactiveFg, _ := themeColor("rainbow-dark", theme.TabInactive)
	tm.ExpectCellFg(tabX(t, tm, "c.md"), tabRow, activeFg)
	tm.ExpectCellBg(tabX(t, tm, "c.md"), tabRow, activeBg)
	tm.ExpectCellFg(tabX(t, tm, "a.md"), tabRow, inactiveFg)
	tm.Type("!")
	waitTabGlyph(tm, "c.md", dirtyGlyph)
	tm.SnapshotPNG("tabs-one-modified")
	modifiedFg, _ := themeColor("rainbow-dark", theme.TabModified)
	tm.ExpectCellFg(closeX(t, tm, "c.md"), tabRow, modifiedFg)
}

func TestTabSwitchWithKeyboard(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	tm.Press("alt+1")
	expectActive(tm, "a.md", "alpha")
	tm.Press("alt+2")
	expectActive(tm, "b.md", "bravo")
	tm.Press("ctrl+pgdown")
	expectActive(tm, "c.md", "charlie")
	tm.Press("ctrl+pgdown")
	expectActive(tm, "a.md", "alpha")
	tm.Press("ctrl+pgup")
	expectActive(tm, "c.md", "charlie")
	tm.Press("ctrl+pgup")
	expectActive(tm, "b.md", "bravo")
	tm.Press("alt+9")
	tm.Press("alt+3")
	expectActive(tm, "c.md", "charlie")
	quit(t, tm)
}

func TestTabSwitchWithCtrlTabOnKittyKeyboard(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{keyboard: rig.KeyboardKitty})
	tm.Press("ctrl+tab")
	expectActive(tm, "a.md", "alpha")
	tm.Press("ctrl+tab")
	expectActive(tm, "b.md", "bravo")
	tm.Press("ctrl+shift+tab")
	expectActive(tm, "a.md", "alpha")
	quit(t, tm)
}

func TestTabSwitchWithMouseClick(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	tm.Click(tabX(t, tm, "a.md"), tabRow)
	expectActive(tm, "a.md", "alpha")
	tm.Click(tabX(t, tm, "b.md")+2, tabRow)
	expectActive(tm, "b.md", "bravo")
	tm.Type("B")
	tm.ExpectText("Bbravo")
	quit2(t, tm, dontSave)
}

const dontSave = "Don't Save"

func quit2(t testing.TB, tm *rig.Term, answers ...string) {
	t.Helper()
	tm.Press("ctrl+q")
	for _, a := range answers {
		tm.WaitFor("Unsaved changes")
		if a == dontSave {
			tm.ClickText(a)
			continue
		}
		tm.Type(a)
	}
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

func TestTabCloseWithKeyboardCloseGlyphAndMiddleClick(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	tm.Press("ctrl+w")
	expectTabs(tm, "a.md", "b.md")
	expectActive(tm, "b.md", "bravo")
	tm.Click(closeX(t, tm, "a.md"), tabRow)
	expectTabs(tm, "b.md")
	expectActive(tm, "b.md", "bravo")
	tm.MiddleClick(tabX(t, tm, "b.md"), tabRow)
	expectTabs(tm, "Welcome")
	tm.ExpectText("Start")
	tm.ExpectNoText("bravo")
	quit(t, tm)
}

func TestTabMiddleClickClosesInactiveTabKeepingActive(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	tm.MiddleClick(tabX(t, tm, "a.md"), tabRow)
	expectTabs(tm, "b.md", "c.md")
	expectActive(tm, "c.md", "charlie")
	tm.Click(closeX(t, tm, "b.md"), tabRow)
	expectTabs(tm, "c.md")
	expectActive(tm, "c.md", "charlie")
	quit(t, tm)
}

func modifiedTabClosing(t *testing.T) (*rig.Term, string) {
	t.Helper()
	tm, dir := threeTabs(t, launch{})
	tm.Press("alt+2")
	expectActive(tm, "b.md", "bravo")
	tm.Type("edit ")
	waitTabGlyph(tm, "b.md", dirtyGlyph)
	tm.Press("ctrl+w")
	tm.WaitFor("Unsaved changes")
	tm.ExpectText("Save changes to b.md?")
	return tm, filepath.Join(dir, "b.md")
}

func TestTabCloseModifiedSave(t *testing.T) {
	t.Parallel()
	tm, file := modifiedTabClosing(t)
	tm.SnapshotPNG("unsaved-changes")
	tm.Press("enter")
	expectTabs(tm, "a.md", "c.md")
	expectFile(t, file, "edit bravo\n")
	quit(t, tm)
}

func TestTabCloseModifiedDontSave(t *testing.T) {
	t.Parallel()
	tm, file := modifiedTabClosing(t)
	tm.Press("tab", "enter")
	expectTabs(tm, "a.md", "c.md")
	expectFile(t, file, "bravo\n")
	quit(t, tm)
}

func TestTabCloseModifiedCancel(t *testing.T) {
	t.Parallel()
	tm, file := modifiedTabClosing(t)
	tm.Press("right", "right", "enter")
	tm.WaitGone("Unsaved changes")
	expectTabs(tm, "a.md", "b.md", "c.md")
	expectActive(tm, "b.md", "edit bravo")
	expectFile(t, file, "bravo\n")
	quit2(t, tm, dontSave)
}

func TestTabCloseModifiedEsc(t *testing.T) {
	t.Parallel()
	tm, file := modifiedTabClosing(t)
	tm.Press("esc")
	tm.WaitGone("Unsaved changes")
	expectTabs(tm, "a.md", "b.md", "c.md")
	waitTabGlyph(tm, "b.md", dirtyGlyph)
	expectFile(t, file, "bravo\n")
	tm.Type("more ")
	tm.ExpectText("edit more bravo")
	quit2(t, tm, "s")
	expectFile(t, file, "edit more bravo\n")
}

func TestTabCloseModifiedUntitledSaveAsksForName(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("draft")
	tm.Press("ctrl+w")
	tm.WaitFor("Unsaved changes")
	tm.Type("s")
	tm.WaitFor("Save As")
	tm.Type("draft.md")
	tm.Press("enter")
	expectTabs(tm, "Welcome")
	expectFile(t, filepath.Join(tm.Dir(), "draft.md"), "draft\n")
	quit(t, tm)
}

func manyTabs(t *testing.T, count int) (*rig.Term, []string) {
	t.Helper()
	files := map[string]string{}
	var names []string
	for i := 1; i <= count; i++ {
		name := fmt.Sprintf("chapter-%02d.md", i)
		names = append(names, name)
		files[name] = fmt.Sprintf("body of chapter %02d\n", i)
	}
	dir := vaultWith(t, files)
	tm := start(t, launch{dir: dir, args: names, cols: 100, rows: 24})
	tm.WaitFor(fmt.Sprintf("body of chapter %02d", count))
	return tm, names
}

func TestTabOverflowKeepsActiveVisibleAndScrolls(t *testing.T) {
	t.Parallel()
	tm, names := manyTabs(t, 12)
	last := names[len(names)-1]
	tabBar := func(desc string, pred func(line string) bool) {
		t.Helper()
		tm.WaitForFunc(desc, func(s *rig.Screen) bool { return pred(strings.TrimRight(s.Line(tabRow), " ")) })
	}
	tabBar("last tab visible behind a left arrow, first tab scrolled away", func(line string) bool {
		return strings.Contains(line, last+" "+closeGlyph) && strings.HasPrefix(line, "‹") && !strings.Contains(line, "›") && !strings.Contains(line, names[0])
	})
	tm.SnapshotPNG("overflow-end")
	tm.Press("alt+1")
	expectActive(tm, names[0], "body of chapter 01")
	tabBar("first tab visible, only a right arrow", func(line string) bool {
		return strings.Contains(line, names[0]+" "+closeGlyph) && !strings.HasPrefix(line, "‹") && strings.Contains(line, "›")
	})
	tm.SnapshotPNG("overflow-start")
	rightArrowX := findOnRow(t, tm.Screen(), tabRow, "›")
	for range 3 {
		tm.Click(rightArrowX, tabRow)
	}
	tabBar("scrolled right by three tabs", func(line string) bool {
		return strings.HasPrefix(line, "‹") && !strings.Contains(line, names[2]) && strings.Contains(line, names[3])
	})
	expectActive(tm, names[0], "body of chapter 01")
	tm.Click(0, tabRow)
	rowContains(tm, tabRow, names[2])
	rowLacks(tm, tabRow, names[1])
	tm.Press("ctrl+pgup")
	expectActive(tm, last, "body of chapter 12")
	rowContains(tm, tabRow, last+" "+closeGlyph)
	tm.Press("ctrl+pgdown")
	expectActive(tm, names[0], "body of chapter 01")
	rowContains(tm, tabRow, names[0]+" "+closeGlyph)
	quit(t, tm)
}

func TestTabOverflowClickingPartlyScrolledTabActivatesIt(t *testing.T) {
	t.Parallel()
	tm, names := manyTabs(t, 12)
	tm.Press("alt+1")
	expectActive(tm, names[0], "body of chapter 01")
	tm.Wheel(50, tabRow, 2)
	rowLacks(tm, tabRow, names[1])
	tm.Click(tabX(t, tm, names[4]), tabRow)
	expectActive(tm, names[4], "body of chapter 05")
	quit(t, tm)
}

func TestTabContextMenuCloseOthersAndCopyPath(t *testing.T) {
	t.Parallel()
	tm, dir := threeTabs(t, launch{})
	tm.RightClick(tabX(t, tm, "b.md"), tabRow)
	tm.WaitFor("Close Other Tabs")
	tm.ExpectText("Copy Path")
	tm.SnapshotPNG("tab-context-menu")
	expectActive(tm, "b.md", "Close Tab")
	tm.ClickText("Copy Path")
	tm.ExpectClipboard(filepath.ToSlash(filepath.Join(dir, "b.md")))
	tm.WaitGone("Close Other Tabs")
	tm.RightClick(tabX(t, tm, "b.md"), tabRow)
	tm.WaitFor("Close Other Tabs")
	tm.ClickText("Close Other Tabs")
	expectTabs(tm, "b.md")
	expectActive(tm, "b.md", "bravo")
	tm.RightClick(tabX(t, tm, "b.md"), tabRow)
	tm.WaitFor("Close Other Tabs")
	tm.ClickText("Close Tab")
	expectTabs(tm, "Welcome")
	quit(t, tm)
}

func TestTabDragReorders(t *testing.T) {
	t.Parallel()
	tm, dir := threeTabs(t, launch{})
	tm.Drag(tabX(t, tm, "a.md")+1, tabRow, tabX(t, tm, "c.md")+1, tabRow)
	expectTabs(tm, "b.md", "c.md", "a.md")
	expectActive(tm, "a.md", "alpha")
	tm.Press("alt+1")
	expectActive(tm, "b.md", "bravo")
	tm.Drag(tabX(t, tm, "a.md")+1, tabRow, tabX(t, tm, "b.md")+1, tabRow)
	expectTabs(tm, "a.md", "b.md", "c.md")
	expectActive(tm, "a.md", "alpha")
	tm.Type("still editable ")
	tm.Press("ctrl+s")
	waitTabGlyph(tm, "a.md", closeGlyph)
	tm.ExpectText("Saved a.md")
	expectFile(t, filepath.Join(dir, "a.md"), "still editable alpha\n")
	quit(t, tm)
}

func TestTabDoubleClickOnEmptyBarCreatesDocument(t *testing.T) {
	t.Parallel()
	tm, _ := threeTabs(t, launch{})
	tm.DoubleClick(90, tabRow)
	expectTabs(tm, "a.md", "b.md", "c.md", "Untitled-1")
	quit(t, tm)
}

func TestTabCloseOtherTabsAsksForEachModifiedTab(t *testing.T) {
	t.Parallel()
	tm, dir := threeTabs(t, launch{})
	tm.Type("C")
	waitTabGlyph(tm, "c.md", dirtyGlyph)
	tm.Press("alt+1")
	expectActive(tm, "a.md", "alpha")
	tm.Type("A")
	waitTabGlyph(tm, "a.md", dirtyGlyph)
	tm.RightClick(tabX(t, tm, "b.md"), tabRow)
	tm.WaitFor("Close Other Tabs")
	tm.ClickText("Close Other Tabs")
	tm.WaitFor("Save them before closing?")
	tm.Type("r")
	tm.WaitFor("Save changes to c.md?")
	expectActive(tm, "c.md", "Ccharlie")
	tm.SnapshotPNG("close-others")
	dim := tm.Screen().Cell(tabX(t, tm, "b.md"), tabRow).Fg
	tm.ClickText(dontSave)
	tm.WaitFor("Save changes to a.md?")
	expectActive(tm, "a.md", "Aalpha")
	tm.WaitGone("Save changes to c.md?")
	if again := tm.Screen().Cell(tabX(t, tm, "b.md"), tabRow).Fg; again != dim {
		t.Fatalf("the second question is dimmed differently (%v, was %v): dialogs are stacked", again, dim)
	}
	tm.Type("s")
	expectTabs(tm, "b.md")
	expectActive(tm, "b.md", "bravo")
	expectFile(t, filepath.Join(dir, "a.md"), "Aalpha\n")
	expectFile(t, filepath.Join(dir, "c.md"), "charlie\n")
	quit(t, tm)
}

func TestTabLongNameIsTruncatedWithEllipsis(t *testing.T) {
	t.Parallel()
	long := "a-really-quite-unreasonably-long-file-name-for-a-note.md"
	dir := vaultWith(t, map[string]string{long: "long\n", "b.md": "bravo\n"})
	tm := start(t, launch{dir: dir, args: []string{long, "b.md"}})
	tm.WaitFor("bravo")
	tm.WaitForFunc("long tab name truncated with an ellipsis", func(s *rig.Screen) bool {
		line := s.Line(tabRow)
		return tabHasGlyph(s, "b.md", closeGlyph) && !strings.Contains(line, long) &&
			strings.Contains(line, "a-really-quite-unreasonably") && strings.Contains(line, "… "+closeGlyph)
	})
	tm.SnapshotPNG("long-name")
	tm.Click(tabX(t, tm, "a-really"), tabRow)
	expectActive(tm, long, "long")
	quit(t, tm)
}

func TestTabNarrowWindowStillShowsActiveTab(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n", "c.md": "charlie\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md", "c.md"}, cols: 30, rows: 12})
	tm.WaitFor("charlie")
	waitTabGlyph(tm, "c.md", closeGlyph)
	tm.Press("alt+1")
	waitTabGlyph(tm, "a.md", closeGlyph)
	tm.Resize(100, 20)
	expectTabs(tm, "a.md", "b.md", "c.md")
	quit(t, tm)
}

func TestTabWelcomeTabIgnoresDocumentCommands(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+s", "f12", "ctrl+g", "ctrl+z", "ctrl+v")
	tm.Type("xyz")
	tm.Press("ctrl+w")
	tm.Press("ctrl+pgdown", "alt+3")
	tm.Press("ctrl+n")
	expectTabs(tm, "Untitled-1")
	tm.ExpectNoText("xyz")
	tm.ExpectNoText("crashed")
	quit(t, tm)
}

func TestTabCloseOtherTabsCancelStopsClosing(t *testing.T) {
	t.Parallel()
	tm, dir := threeTabs(t, launch{})
	tm.Type("C")
	waitTabGlyph(tm, "c.md", dirtyGlyph)
	tm.Press("alt+1")
	expectActive(tm, "a.md", "alpha")
	tm.Type("A")
	waitTabGlyph(tm, "a.md", dirtyGlyph)
	tm.RightClick(tabX(t, tm, "b.md"), tabRow)
	tm.WaitFor("Close Other Tabs")
	tm.ClickText("Close Other Tabs")
	tm.WaitFor("Save them before closing?")
	tm.Press("esc")
	tm.WaitGone("Unsaved changes")
	expectTabs(tm, "a.md", "b.md", "c.md")
	expectActive(tm, "b.md", "bravo")
	tm.Press("alt+3")
	expectActive(tm, "c.md", "Ccharlie")
	tm.Press("ctrl+w")
	tm.WaitFor("Save changes to c.md?")
	tm.ClickText(dontSave)
	expectTabs(tm, "a.md", "b.md")
	expectActive(tm, "b.md", "bravo")
	tm.ExpectNoText("Unsaved changes")
	expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
	quit2(t, tm, dontSave)
}

func TestTabsWithTheSameFileNameShowTheirFolder(t *testing.T) {
	t.Parallel()
	dir := sampleVault(t)
	writeFile(t, filepath.Join(dir, "projects", "notes.md"), "# Project notes\n")
	writeFile(t, filepath.Join(dir, "journal", "notes.md"), "# Journal notes\n")
	tm := start(t, launch{dir: dir, args: []string{"README.md", "projects/notes.md", "journal/notes.md"}})
	tm.WaitFor("# Journal notes")
	expectTabs(tm, "README.md", "projects/notes.md", "journal/notes.md")
	tm.ExpectTitle("journal/notes.md — " + tm.Folder() + " — MDO")
	tm.SnapshotPNG("namesakes")
	tm.Press("ctrl+pgup")
	tm.WaitFor("# Project notes")
	tm.ExpectTitle("projects/notes.md — " + tm.Folder() + " — MDO")
	tm.Press("ctrl+w")
	expectTabs(tm, "README.md", "notes.md")
	tm.Press("ctrl+pgdown")
	tm.WaitFor("# Journal notes")
	tm.ExpectTitle("notes.md — " + tm.Folder() + " — MDO")
}
