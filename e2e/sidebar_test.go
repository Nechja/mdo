package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	treeTop   = 3
	treeNameX = 3
)

func treeRows(s *rig.Screen) []string {
	split := splitterX(s)
	var rows []string
	_, height := s.Size()
	for y := treeTop; y < height-1; y++ {
		line := []rune(s.Line(y))
		if split > 0 && split <= len(line) {
			line = line[:split]
		}
		text := strings.TrimRight(string(line), " ")
		if text == "" {
			break
		}
		rows = append(rows, text)
	}
	return rows
}

func splitterX(s *rig.Screen) int {
	_, height := s.Size()
	for _, p := range s.FindAll("│") {
		if p.Y == height-2 {
			return p.X
		}
	}
	return -1
}

func expectTree(tm *rig.Term, rows ...string) *rig.Screen {
	want := strings.Join(rows, "\n")
	return tm.WaitForFunc("file tree shows\n"+want, func(s *rig.Screen) bool {
		return strings.Join(treeRows(s), "\n") == want
	})
}

func treeRowOf(t testing.TB, tm *rig.Term, name string) int {
	t.Helper()
	var found int
	tm.WaitForFunc("file tree row "+name, func(s *rig.Screen) bool {
		for i, row := range treeRows(s) {
			if strings.HasSuffix(row, " "+name) {
				found = treeTop + i
				return true
			}
		}
		return false
	})
	return found
}

func clickTree(t testing.TB, tm *rig.Term, name string) {
	t.Helper()
	tm.Click(treeNameX+2, treeRowOf(t, tm, name))
}

func rightClickTree(t testing.TB, tm *rig.Term, name string) {
	t.Helper()
	tm.RightClick(treeNameX+2, treeRowOf(t, tm, name))
	tm.WaitFor("Refresh File Tree")
}

var collapsedSampleTree = []string{" ▸ assets", " ▸ journal", " ▸ projects", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md"}

func TestSidebarListsFoldersFirstAndExpandsOnClick(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	expectTree(tm, collapsedSampleTree...)
	folderFg, _ := themeColor("rainbow-dark", theme.SidebarDirectory)
	fileFg, _ := themeColor("rainbow-dark", theme.SidebarItem)
	tm.ExpectCellFg(treeNameX, treeRowOf(t, tm, "journal"), folderFg)
	tm.ExpectCellFg(treeNameX, treeRowOf(t, tm, "Long.md"), fileFg)
	clickTree(t, tm, "projects")
	expectTree(tm, " ▸ assets", " ▸ journal", " ▾ projects", "   ▪ Budget.md", "   ▪ Slides.md", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	clickTree(t, tm, "assets")
	expectTree(tm, " ▾ assets", "   ≡ notes.txt", " ▸ journal", " ▾ projects", "   ▪ Budget.md", "   ▪ Slides.md", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	tm.SnapshotPNG("expanded")
	clickTree(t, tm, "projects")
	expectTree(tm, " ▾ assets", "   ≡ notes.txt", " ▸ journal", " ▸ projects", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	expectTabs(tm, "Welcome")
	quit(t, tm)
}

func TestSidebarClickOpensFile(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{config: autosaveOff})
	tm.WaitFor("Start")
	clickTree(t, tm, "projects")
	clickTree(t, tm, "Budget.md")
	tm.WaitFor("# Budget")
	expectTabs(tm, "Budget.md")
	clickTree(t, tm, "Roadmap.md")
	tm.WaitFor("# Roadmap")
	expectTabs(tm, "Budget.md", "Roadmap.md")
	clickTree(t, tm, "Budget.md")
	tm.WaitFor("# Budget")
	expectTabs(tm, "Budget.md", "Roadmap.md")
	tm.Type("typed in the editor ")
	tm.ExpectText("typed in the editor # Budget")
	quit2(t, tm, dontSave)
}

func TestSidebarKeyboardNavigation(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}, config: autosaveOff})
	tm.WaitFor("# Roadmap")
	_, selected := themeColor("rainbow-dark", theme.SidebarItemSelected)
	tm.Press("ctrl+e")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "Roadmap.md"), selected)
	tm.Press("home")
	tm.ExpectCellBg(treeNameX, treeTop, selected)
	tm.Press("down")
	tm.ExpectCellBg(treeNameX, treeTop+1, selected)
	tm.Press("right")
	expectTree(tm, " ▸ assets", " ▾ journal", "   ▪ 2026-12-01.md", " ▸ projects", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	tm.Press("right")
	tm.ExpectCellBg(treeNameX+2, treeTop+2, selected)
	tm.SnapshotPNG("keyboard-focus")
	tm.Press("left")
	tm.ExpectCellBg(treeNameX, treeTop+1, selected)
	tm.Press("left")
	expectTree(tm, collapsedSampleTree...)
	tm.Press("right", "down", "enter")
	tm.WaitFor("Started the")
	expectTabs(tm, "Roadmap.md", "2026-12-01.md")
	tm.Type("E")
	tm.ExpectText("E# 2026-12-01")
	tm.Press("ctrl+e")
	tm.ExpectCellBg(treeNameX+2, treeTop+2, selected)
	tm.Press("end")
	tm.ExpectCellBg(treeNameX, treeRowOf(t, tm, "Roadmap.md"), selected)
	tm.Press("esc")
	tm.WaitForFunc("tree selection loses the focus colour", func(s *rig.Screen) bool {
		return s.Cell(treeNameX, treeTop+6).Bg != selected
	})
	tm.Type("F")
	tm.ExpectText("EF# 2026-12-01")
	quit2(t, tm, dontSave)
}

func TestSidebarContextMenuNewFileAndFolder(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	rightClickTree(t, tm, "projects")
	tm.ExpectText("New File in Folder…")
	tm.ExpectText("Rename…")
	tm.SnapshotPNG("context-menu")
	tm.ClickText("New File in Folder…")
	tm.WaitFor("Create in projects")
	tm.Type("idea")
	tm.Press("enter")
	expectTabs(tm, "idea.md")
	expectFile(t, filepath.Join(tm.Dir(), "projects", "idea.md"), "")
	expectTree(tm, " ▸ assets", " ▸ journal", " ▾ projects", "   ▪ Budget.md", "   ▪ idea.md", "   ▪ Slides.md", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	tm.Type("first thought")
	rowContains(tm, tabRow, "idea.md "+dirtyGlyph)
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "idea.md "+closeGlyph)
	expectFile(t, filepath.Join(tm.Dir(), "projects", "idea.md"), "first thought\n")

	tm.RightClick(treeNameX+2, 25)
	tm.WaitFor("New Folder…")
	tm.ExpectNoText("Rename…")
	tm.ClickText("New Folder…")
	tm.WaitFor("Create in the top of the notes folder")
	tm.Type("archive")
	tm.Press("enter")
	treeRowOf(t, tm, "archive")
	if info, err := os.Stat(filepath.Join(tm.Dir(), "archive")); err != nil || !info.IsDir() {
		t.Fatalf("archive folder was not created: %v", err)
	}

	rightClickTree(t, tm, "archive")
	tm.ClickText("New File in Folder…")
	tm.WaitFor("Create in archive")
	tm.Type("old.txt")
	tm.Press("enter")
	expectTabs(tm, "idea.md", "old.txt")
	expectFile(t, filepath.Join(tm.Dir(), "archive", "old.txt"), "")
	expectNoFile(t, filepath.Join(tm.Dir(), "archive", "old.txt.md"))
	quit(t, tm)
}

func TestSidebarNewFilePromptRejectsExistingName(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	original := readFile(t, filepath.Join(tm.Dir(), "Roadmap.md"))
	tm.RightClick(treeNameX+2, 25)
	tm.WaitFor("New File in Folder…")
	tm.ClickText("New File in Folder…")
	tm.WaitFor("Create in the top of the notes folder")
	tm.Type("Roadmap.md")
	tm.ExpectText("Roadmap.md already exists")
	tm.Press("enter")
	tm.ExpectText("Create in the top of the notes folder")
	tm.Press("backspace", "backspace", "backspace", "backspace")
	tm.ExpectNoText("already exists")
	tm.Type("p")
	tm.ExpectText("Roadmap.md already exists")
	tm.SnapshotPNG("new-file-exists")
	tm.Press("enter")
	tm.ExpectText("Create in the top of the notes folder")
	tm.Press("esc")
	tm.WaitGone("Create in the top of the notes folder")
	expectFile(t, filepath.Join(tm.Dir(), "Roadmap.md"), original)
	expectTabs(tm, "Welcome")
	quit(t, tm)
}

func TestSidebarRenameNoteRewritesLinksOnDiskAndInOpenBuffers(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md", "README.md"}})
	tm.WaitFor("a wikilink to [[Roadmap]]")
	dir := tm.Dir()
	before := map[string]string{}
	for _, name := range []string{"README.md", "projects/Budget.md", "projects/Slides.md", "journal/2026-12-01.md", "Roadmap.md"} {
		before[name] = readFile(t, filepath.Join(dir, name))
	}
	rightClickTree(t, tm, "Roadmap.md")
	tm.ClickText("Rename…")
	labelY := -1
	prompt := tm.WaitForFunc("rename prompt pre-filled with the current name", func(s *rig.Screen) bool {
		_, y, found := s.Find("New name for Roadmap.md")
		labelY = y
		return found && strings.Contains(s.Line(y+2), "Roadmap.md")
	})
	tm.SnapshotPNG("rename-prompt")
	_, selection := themeColor("rainbow-dark", theme.Selection)
	tm.ExpectCellBg(findOnRow(t, prompt, labelY+2, "Roadmap.md"), labelY+2, selection)
	tm.Type("Plan.md")
	tm.Press("enter")
	tm.WaitFor("Renamed to Plan.md, updated 4 links")
	tm.SnapshotPNG("renamed")
	tm.ExpectText("a wikilink to [[Plan]]")
	tm.ExpectNoText("[[Roadmap]]")
	expectTabs(tm, "Plan.md", "README.md")
	treeRowOf(t, tm, "Plan.md")
	expectNoFile(t, filepath.Join(dir, "Roadmap.md"))
	expectFile(t, filepath.Join(dir, "Plan.md"), before["Roadmap.md"])
	for _, name := range []string{"projects/Budget.md", "projects/Slides.md", "journal/2026-12-01.md"} {
		expectFile(t, filepath.Join(dir, name), strings.ReplaceAll(before[name], "[[Roadmap]]", "[[Plan]]"))
	}
	rowContains(tm, tabRow, "README.md "+closeGlyph)
	expectFile(t, filepath.Join(dir, "README.md"), strings.ReplaceAll(before["README.md"], "[[Roadmap]]", "[[Plan]]"))
	tm.Press("alt+1")
	expectActive(tm, "Plan.md", "# Roadmap")
	tm.Type("X")
	rowContains(tm, tabRow, "Plan.md "+dirtyGlyph)
	tm.Press("ctrl+s")
	tm.ExpectText("Saved Plan.md")
	expectFile(t, filepath.Join(dir, "Plan.md"), "X"+before["Roadmap.md"])
	expectNoFile(t, filepath.Join(dir, "Roadmap.md"))
	quit(t, tm)
}

func TestSidebarRenameKeepsUnsavedEditsOfLinkingBuffer(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"projects/../README.md"}})
	tm.WaitFor("a wikilink to [[Roadmap]]")
	dir := tm.Dir()
	original := readFile(t, filepath.Join(dir, "README.md"))
	tm.Type("draft ")
	rowContains(tm, tabRow, "README.md "+dirtyGlyph)
	rightClickTree(t, tm, "Roadmap.md")
	tm.ClickText("Rename…")
	tm.WaitFor("New name for Roadmap.md")
	tm.Type("Plan.md")
	tm.Press("enter")
	tm.WaitFor("Renamed to Plan.md, updated 4 links")
	tm.ExpectText("a wikilink to [[Plan]]")
	rowContains(tm, tabRow, "README.md "+dirtyGlyph)
	expectFile(t, filepath.Join(dir, "README.md"), original)
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "README.md "+closeGlyph)
	expectFile(t, filepath.Join(dir, "README.md"), "draft "+strings.ReplaceAll(original, "[[Roadmap]]", "[[Plan]]"))
	quit(t, tm)
}

func TestSidebarRenameWithF2KeepsUnrelatedFilesUntouched(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	dir := tm.Dir()
	readme := readFile(t, filepath.Join(dir, "README.md"))
	tm.Press("ctrl+e", "end", "up", "up", "f2")
	tm.WaitFor("New name for Long.md")
	tm.Type("Roadmap.md")
	tm.ExpectText("Roadmap.md already exists")
	tm.Press("enter")
	tm.ExpectText("New name for Long.md")
	tm.Press("ctrl+a")
	tm.Type("Epic.md")
	tm.Press("enter")
	tm.WaitFor("Renamed to Epic.md")
	expectTree(tm, " ▸ assets", " ▸ journal", " ▸ projects", " ▪ Epic.md", " ▪ README.md", " ▪ Roadmap.md")
	expectNoFile(t, filepath.Join(dir, "Long.md"))
	expectFile(t, filepath.Join(dir, "README.md"), readme)
	quit(t, tm)
}

func TestSidebarDeleteAsksAndClosesTab(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md", "Roadmap.md"}})
	tm.WaitFor("# Roadmap")
	file := filepath.Join(tm.Dir(), "Roadmap.md")
	rightClickTree(t, tm, "Roadmap.md")
	tm.ClickText("Delete…")
	tm.WaitFor("Move Roadmap.md to the trash?")
	tm.SnapshotPNG("delete-confirm")
	tm.Press("enter")
	tm.WaitGone("to the trash?")
	expectTabs(tm, "README.md", "Roadmap.md")
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("cancelled delete removed the file: %v", err)
	}
	rightClickTree(t, tm, "Roadmap.md")
	tm.ClickText("Delete…")
	tm.WaitFor("to the trash?")
	tm.ClickText("  Delete  ")
	expectTabs(tm, "README.md")
	expectTree(tm, " ▸ assets", " ▸ journal", " ▸ projects", " ▪ Long.md", " ▪ README.md")
	expectNoFile(t, file)
	expectActive(tm, "README.md", "Markdown Office sample vault")
	quit(t, tm)
}

func TestSidebarDeleteFolderWithKeyboard(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md", "projects/Budget.md"}})
	tm.WaitFor("# Budget")
	tm.Press("ctrl+e", "left", "delete")
	tm.WaitFor("Move the folder projects and everything in it")
	tm.ClickText("  Delete  ")
	expectTree(tm, " ▸ assets", " ▸ journal", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	expectTabs(tm, "README.md")
	expectNoFile(t, filepath.Join(tm.Dir(), "projects"))
	quit(t, tm)
}

func TestSidebarToggleWithKeyAndViewMenu(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}})
	tm.WaitFor("# Roadmap")
	tm.ExpectText("README.md")
	tm.Press("ctrl+\\")
	tm.WaitGone("README.md")
	tm.WaitForFunc("the editor takes the sidebar's room", func(s *rig.Screen) bool {
		x, _, found := s.Find("# Roadmap")
		return found && x <= 8
	})
	sidebarChecked := func(want bool) {
		t.Helper()
		tm.WaitForFunc("View menu open with Sidebar checked="+map[bool]string{true: "yes", false: "no"}[want], func(s *rig.Screen) bool {
			_, y, found := s.Find("Sidebar")
			return found && s.Contains("Appearance") && strings.Contains(s.Line(y), "✓") == want
		})
	}
	tm.Press("alt+v")
	sidebarChecked(false)
	tm.ClickText("Sidebar")
	tm.WaitFor("README.md")
	tm.Press("alt+v")
	sidebarChecked(true)
	tm.Press("esc")
	tm.WaitGone("Word Wrap")
	tm.Press("ctrl+\\")
	tm.WaitGone("README.md")
	quit(t, tm)
	if config := readFile(t, filepath.Join(tm.ConfigDir(), "config.toml")); !strings.Contains(config, "visible = false") {
		t.Fatalf("sidebar visibility was not persisted:\n%s", config)
	}
}

func TestSidebarSplitterDragResizesAndPersists(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := sampleVault(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"Roadmap.md"}})
	tm.WaitFor("# Roadmap")
	from := splitterX(tm.WaitForFunc("splitter drawn", func(s *rig.Screen) bool { return splitterX(s) >= 12 }))
	tm.Drag(from, 20, from+12, 20)
	tm.WaitForFunc("splitter moved 12 columns right", func(s *rig.Screen) bool { return splitterX(s) == from+12 })
	tm.SnapshotPNG("wider")
	waitFileContains(t, filepath.Join(home, ".config", "mdo", "config.toml"), "width = "+itoa(from+13))
	tm.Drag(from+12, 20, 2, 20)
	tm.WaitForFunc("splitter clamps at the minimum width", func(s *rig.Screen) bool { return splitterX(s) == 11 })
	tm.Drag(11, 20, from+4, 20)
	tm.WaitForFunc("splitter moved back", func(s *rig.Screen) bool { return splitterX(s) == from+4 })
	quit(t, tm)
	tm = start(t, launch{home: home, dir: dir})
	tm.WaitFor("# Roadmap")
	tm.WaitForFunc("restored width", func(s *rig.Screen) bool { return splitterX(s) == from+4 })
	quit(t, tm)
}

func TestSidebarShowsFilesCreatedExternally(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	expectTree(tm, collapsedSampleTree...)
	writeFile(t, filepath.Join(tm.Dir(), "External.md"), "made elsewhere\n")
	tm.WaitFor("External.md", slowWait)
	expectTree(tm, " ▸ assets", " ▸ journal", " ▸ projects", " ▪ External.md", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	if err := os.Remove(filepath.Join(tm.Dir(), "Long.md")); err != nil {
		t.Fatal(err)
	}
	tm.WaitForFunc("deleted file leaves the tree", func(s *rig.Screen) bool {
		return !strings.Contains(strings.Join(treeRows(s), "\n"), "Long.md")
	}, slowWait)
	clickTree(t, tm, "External.md")
	tm.WaitFor("made elsewhere")
	quit(t, tm)
}

func TestSidebarRevealsActiveFile(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md", "projects/Slides.md"}})
	tm.WaitFor("A first slide")
	s := expectTree(tm, " ▸ assets", " ▸ journal", " ▾ projects", "   ▪ Budget.md", "   ▪ Slides.md", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	if !s.Cell(treeNameX+2, treeTop+4).Bold || s.Cell(treeNameX+2, treeTop+3).Bold {
		t.Fatalf("the active file is not the emphasised tree row")
	}
	tm.Press("alt+1")
	tm.WaitForFunc("README row emphasised", func(s *rig.Screen) bool {
		return s.Cell(treeNameX, treeTop+6).Bold && !s.Cell(treeNameX+2, treeTop+4).Bold
	})
	quit(t, tm)
}

func TestSidebarRenameFolderRewritesPathLinksAndRebindsOpenTab(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md", "projects/Budget.md"}})
	tm.WaitFor("# Budget")
	dir := tm.Dir()
	roadmap := readFile(t, filepath.Join(dir, "Roadmap.md"))
	readme := readFile(t, filepath.Join(dir, "README.md"))
	budget := readFile(t, filepath.Join(dir, "projects", "Budget.md"))
	tm.Type("draft ")
	rowContains(tm, tabRow, "Budget.md "+dirtyGlyph)
	rightClickTree(t, tm, "projects")
	tm.ClickText("Rename…")
	tm.WaitFor("New name for projects")
	tm.Type("work")
	tm.Press("enter")
	tm.WaitFor("Renamed to work, updated 2 links")
	expectTree(tm, " ▸ assets", " ▸ journal", " ▾ work", "   ▪ Budget.md", "   ▪ Slides.md", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	rowContains(tm, statusRow(tm), "work/Budget.md")
	rowContains(tm, tabRow, "Budget.md "+dirtyGlyph)
	expectNoFile(t, filepath.Join(dir, "projects"))
	expectFile(t, filepath.Join(dir, "work", "Budget.md"), budget)
	expectFile(t, filepath.Join(dir, "Roadmap.md"), strings.ReplaceAll(roadmap, "[[projects/Budget]]", "[[work/Budget]]"))
	expectFile(t, filepath.Join(dir, "README.md"), strings.ReplaceAll(readme, "[[projects/Budget|the budget]]", "[[work/Budget|the budget]]"))
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "Budget.md "+closeGlyph)
	expectFile(t, filepath.Join(dir, "work", "Budget.md"), "draft "+budget)
	expectNoFile(t, filepath.Join(dir, "projects"))
	tm.Press("alt+1")
	tm.WaitFor("[[work/Budget|the budget]]")
	quit(t, tm)
}

func TestSidebarStaysUsableInNarrowWindow(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}, cols: 60, rows: 20})
	tm.WaitFor("# Roadmap")
	if s := rowContains(tm, statusRow(tm), "Ln 1, Col 1"); s.Contains("README.md") {
		t.Fatalf("side dock should collapse below 64 columns:\n%s", s.Text())
	}
	tm.Resize(100, 20)
	tm.WaitFor("README.md")
	clickTree(t, tm, "README.md")
	tm.WaitFor("sample vault")
	quit(t, tm)
}

const dockHeaderRow = 2

func TestDockHeaderShowsEveryPanelAndCyclesWithKeyboardAndMouse(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}})
	tm.WaitFor("# Roadmap")
	s := rowContains(tm, dockHeaderRow, "▤ Files  ≡ Outline  ▭ ")
	x, _, _ := s.Find("▭ ")
	tm.Press("alt+pgdown")
	rowContains(tm, dockHeaderRow, "▤ Files  ≡ Outline  ▭ ")
	tm.WaitFor("Filter headings")
	rowContains(tm, statusRow(tm), "Ln 1, Col 1")
	tm.Press("alt+pgdown")
	s = rowContains(tm, dockHeaderRow, "▤ Files  ≡  ▭ Slides")
	tm.SnapshotPNG("slides-tab")
	if s.Contains("Filter headings") {
		t.Fatalf("the outline is still showing under the Slides tab:\n%s", s.Text())
	}
	tm.Press("alt+pgdown")
	rowContains(tm, dockHeaderRow, "▤ Files  ≡ Outline  ▭ ")
	treeRowOf(t, tm, "README.md")
	tm.Press("alt+pgup")
	rowContains(tm, dockHeaderRow, "▭ Slides")
	tm.Press("alt+pgup")
	tm.WaitFor("Filter headings")
	tm.Click(x, dockHeaderRow)
	rowContains(tm, dockHeaderRow, "▭ Slides")
	tm.ClickText("≡ ")
	tm.WaitFor("Filter headings")
	tm.Type("road")
	tm.Press("alt+pgdown")
	rowContains(tm, dockHeaderRow, "▭ Slides")
	if got := readFile(t, filepath.Join(tm.Dir(), "Roadmap.md")); !strings.HasPrefix(got, "# Roadmap") {
		t.Fatalf("typing in a focused panel reached the document: %q", got)
	}
	quit(t, tm)
}

func TestNarrowWindowOpensDocksAsDrawersBesideTheEditor(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}, cols: 60, rows: 16})
	tm.WaitFor("# Roadmap")
	tm.Press("ctrl+\\")
	s := tm.WaitFor("▪ README.md")
	tm.SnapshotPNG("left-drawer")
	if !strings.Contains(s.Line(dockHeaderRow), "▤ Files") || !strings.Contains(s.Line(dockHeaderRow), "│   1 # Roadmap") || !s.Contains("[[README]]") {
		t.Fatalf("the sidebar opens as a drawer and the document is laid out beside it:\n%s", s.Text())
	}
	tm.Press("alt+b")
	s = tm.WaitFor("Linked mentions")
	tm.SnapshotPNG("right-drawer")
	if s.Contains("▪ README.md") || !strings.Contains(s.Line(dockHeaderRow), "# Roadmap") {
		t.Fatalf("one drawer at a time, the other side shows the document again:\n%s", s.Text())
	}
	tm.Press("esc")
	s = tm.ExpectNoText("Linked mentions")
	if !strings.Contains(s.Line(4), "See [[README]] for the overview and") {
		t.Fatalf("esc closes the drawer and the document did not reflow:\n%s", s.Text())
	}
	tm.Press("ctrl+\\")
	tm.WaitFor("▪ README.md")
	tm.Click(50, 8)
	tm.ExpectNoText("▪ README.md")
	tm.Press("ctrl+\\")
	tm.WaitFor("▪ README.md")
	clickTree(t, tm, "README.md")
	s = tm.WaitFor("title: Sample Vault")
	if s.Contains("▤ Files") {
		t.Fatalf("opening a file from the drawer closes it:\n%s", s.Text())
	}
	tm.Resize(120, 16)
	s = tm.WaitFor("▤ Files")
	if !strings.Contains(s.Line(dockHeaderRow), "│   1 ---") {
		t.Fatalf("with room again the sidebar sits beside the editor:\n%s", s.Text())
	}
	tm.Resize(60, 9)
	tm.ExpectNoText("▤ Files")
	tm.Press("alt+p")
	s = tm.WaitFor("Problems")
	tm.SnapshotPNG("bottom-drawer")
	if !strings.HasPrefix(s.Line(dockHeaderRow), "   1 ---") {
		t.Fatalf("a short window shows the bottom dock as a drawer below the first document rows:\n%s", s.Text())
	}
	tm.Press("alt+p")
	tm.ExpectNoText("Problems")
	quit(t, tm)
}
