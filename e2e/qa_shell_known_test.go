package e2e

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func qaStatusX(s *rig.Screen, text string) int {
	_, rows := s.Size()
	x, _, ok := s.Region(0, rows-1, len([]rune(s.Line(rows-1))), 1).Find(text)
	if !ok {
		return -1
	}
	return x
}

func TestQAStatusSegmentsKeepTheirPlaceWhileCountsArrive(t *testing.T) {
	t.Parallel()
	files := map[string]string{"target.md": "one two teh thre\n", "linker.md": "see [[target]]\n", "clean.md": "plain words here\n"}
	for i := range 300 {
		files["bulk/n"+itoa(i)+".md"] = "filler [[clean]] text\n"
	}
	dir := statusVault(t, files)
	tm := start(t, launch{dir: dir, args: []string{"clean.md", "target.md"}, cols: 130, rows: 20})
	seen := map[string]map[int]bool{}
	anchors := []string{"Grammar: off", "◐ Rainbow Dark", "Spelling:", "words"}
	tm.WaitForFunc("the counts of target.md", func(s *rig.Screen) bool {
		if !strings.Contains(statusLine(s), "target.md") {
			return false
		}
		for _, anchor := range anchors {
			if x := qaStatusX(s, anchor); x >= 0 {
				if seen[anchor] == nil {
					seen[anchor] = map[int]bool{}
				}
				seen[anchor][x] = true
			}
		}
		return strings.Contains(statusLine(s), "Spelling: 2") && strings.Contains(statusLine(s), "1 backlink ")
	})
	for _, anchor := range anchors {
		if len(seen[anchor]) != 1 {
			t.Fatalf("%q moved while the counts arrived, it was drawn at columns %v", anchor, seen[anchor])
		}
	}
	settled := tm.Screen()
	tm.Press("ctrl+pgup")
	other := tm.WaitForFunc("the counts of clean.md", func(s *rig.Screen) bool {
		return strings.Contains(statusLine(s), "clean.md") && strings.Contains(statusLine(s), "300 backlinks") && strings.Contains(statusLine(s), "Spelling: OK")
	})
	if a, b := qaStatusX(settled, "Spelling:"), qaStatusX(other, "Spelling:"); a != b {
		t.Fatalf("the spelling slot sits at column %d for one document and %d for the other", a, b)
	}
	x := qaStatusX(other, "◐ Rainbow Dark")
	tm.Click(x+1, chromeLastRow(tm))
	tm.WaitFor("Pick a theme")
}

func TestQAStatusKeepsTheSelectionSizeAt60Columns(t *testing.T) {
	t.Parallel()
	dir := statusVault(t, map[string]string{"notes/deep/plan.md": "héllo wörld\nsecond line\nthird\n"})
	tm := start(t, launch{dir: dir, args: []string{".", "notes/deep/plan.md"}, cols: 60, rows: 16})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("shift+end", "shift+down")
	scr := chromeStatusHas(tm, "23 selected")
	line := statusFits(t, scr, 60)
	if !strings.Contains(line, "words") || !strings.Contains(line, "Ln 2, Col 12") {
		t.Fatalf("a multi-line selection keeps the word count and the cursor at 60 columns: %q", line)
	}
	tm.Resize(100, 16)
	chromeStatusHas(tm, "2 lines, 23 chars selected  Ln 2, Col 12")
}

func TestQADrawerToggledShutStaysHiddenWhenTheWindowWidens(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}, cols: 60, rows: 16})
	tm.WaitFor("# Roadmap")
	tm.Press("ctrl+\\")
	tm.WaitFor("▪ README.md")
	tm.Press("ctrl+\\")
	tm.ExpectNoText("▪ README.md")
	chromeWaitConfigFunc(t, tm, "the sidebar is stored as hidden", func(config string) bool {
		_, sidebar, _ := strings.Cut(config, "[sidebar]")
		return strings.Contains(sidebar, "visible = false")
	})
	tm.Resize(120, 16)
	scr := tm.WaitForFunc("the wide window", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		return cols == 120 && strings.Contains(statusLine(s), "Ln 1, Col 1")
	})
	if scr.Contains("▤ Files") {
		t.Fatalf("a drawer toggled shut must not come back as a dock:\n%s", scr.Text())
	}
	tm.Resize(60, 16)
	tm.Press("alt+b")
	tm.WaitFor("Linked mentions")
	tm.Press("esc")
	tm.ExpectNoText("Linked mentions")
	tm.Resize(120, 16)
	scr = tm.WaitForFunc("the wide window again", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		return cols == 120 && strings.Contains(statusLine(s), "Ln 1, Col 1")
	})
	if scr.Contains("Linked mentions") {
		t.Fatalf("a peeked drawer of a hidden dock must not become a dock:\n%s", scr.Text())
	}
	tm.Press("ctrl+\\")
	tm.WaitFor("▤ Files")
	tm.Resize(60, 16)
	tm.ExpectNoText("▤ Files")
	tm.Press("ctrl+\\")
	tm.WaitFor("▤ Files")
	tm.Press("esc")
	tm.ExpectNoText("▤ Files")
	tm.Resize(120, 16)
	tm.WaitFor("▤ Files")
}

func TestQABottomPanelLeavesAUsableEditorInAShortTerminal(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, cols: 100, rows: 16})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("alt+p")
	scr := tm.WaitFor("Problems")
	header := -1
	for y := 2; y < 15; y++ {
		if strings.Contains(scr.Line(y), "Problems") && strings.Contains(scr.Line(y), "─") {
			header = y
		}
	}
	if header < 9 {
		t.Fatalf("the bottom panel takes at most half of a 13-row body, its header is on row %d:\n%s", header, scr.Text())
	}
	if header > 11 {
		t.Fatalf("the bottom panel still shows a few rows, its header is on row %d:\n%s", header, scr.Text())
	}
	tm.Drag(50, header, 50, 2)
	scr = tm.WaitStable(0)
	for y := 2; y < 9; y++ {
		if strings.Contains(scr.Line(y), "Problems") && strings.Contains(scr.Line(y), "─") {
			t.Fatalf("dragging the panel up cannot squeeze the editor below half the body:\n%s", scr.Text())
		}
	}
}

func TestQAPreferencesAndThemeStudioLiveInOneMenuEach(t *testing.T) {
	t.Parallel()
	tm := menuSuite(t, 150, 60, "")
	w := menuWalkAll(t, tm)
	places := map[string][]string{}
	for _, path := range w.order {
		for _, row := range w.listing[path] {
			if row.title == "Preferences…" || row.title == "Theme Studio…" || strings.HasPrefix(row.title, "Toggle Dark/Light") {
				places[row.title] = append(places[row.title], path)
			}
		}
	}
	for title, want := range map[string]string{"Preferences…": "File", "Theme Studio…": "View", "Toggle Dark/Light Theme": "View"} {
		if got := places[title]; len(got) != 1 || got[0] != want {
			t.Errorf("%s belongs in %s only, found in %v", title, want, got)
		}
	}
	if len(places) != 3 {
		t.Errorf("unexpected theme or preferences entries: %v", places)
	}
}

func TestQACommandTitlesFollowTheEllipsisAndPrefixRules(t *testing.T) {
	t.Parallel()
	tm := menuSuite(t, 120, 40, "")
	tm.Press("alt+e")
	menuTitleOpen(t, tm, "Edit")
	shortcuts := menuShortcuts(t, tm.Screen())
	for _, title := range []string{"Find…", "Replace…"} {
		if _, ok := shortcuts[title]; !ok {
			t.Fatalf("%s opens the find bar and needs more input, the Edit menu lists %v", title, shortcuts)
		}
	}
	tm.Press("esc")
	menuClosed(tm)
	paletteQuery(tm, "crash the shell")
	tm.ExpectNoText("Debug:")
	tm.Press("esc")
	quit(t, tm)

	debug := start(t, launch{env: []string{"MDO_DEBUG_COMMANDS=1"}})
	debug.WaitFor("Start")
	paletteQuery(debug, "crash")
	scr := debug.WaitFor("Debug: Crash the Shell")
	if scr.Contains("Debug: Debug:") {
		t.Fatalf("the category is repeated in the title:\n%s", scr.Text())
	}
}

func TestQAMathlinesMenuHasAMnemonicAndEditMenuDrivesTheGrid(t *testing.T) {
	t.Parallel()
	tm := menuSuite(t, 120, 40, "")
	tm.Press("alt+a")
	scr := menuBarShows(tm, "Mathlines")
	for _, title := range menuBarTitles(scr) {
		if menuBarMnemonic(t, scr, title) == "" {
			t.Fatalf("the %s menu has no mnemonic:\n%s", title, scr.Line(0))
		}
	}
	letter := menuBarMnemonic(t, scr, "Mathlines")
	tm.Press("alt+" + letter)
	menuTitleOpen(t, tm, "Mathlines")
	tm.Press("esc")
	menuClosed(tm)

	tm.Press("down")
	tm.Type("Quill")
	tm.Press("enter")
	tm.WaitFor("Quill")
	tm.Press("alt+e")
	menuTitleOpen(t, tm, "Edit")
	shortcuts := menuShortcuts(t, tm.Screen())
	for item, key := range map[string]string{"Undo": "Ctrl+Z", "Redo": "Ctrl+Y", "Cut": "Ctrl+X", "Copy": "Ctrl+C", "Paste": "Ctrl+V"} {
		if shortcuts[item] != key {
			t.Fatalf("Edit ▸ %s shows %q in the grid, want %q", item, shortcuts[item], key)
		}
	}
	tm.ClickText("Undo")
	menuClosed(tm)
	tm.ExpectNoText("Quill")
	tm.WaitFor("Pen")
	tm.Press("alt+e")
	menuTitleOpen(t, tm, "Edit")
	tm.ClickText("Redo")
	tm.WaitFor("Quill")
	tm.Press("ctrl+e")
	menuBarLacks(tm, "Mathlines")
	tm.Press("alt+m")
	tm.WaitFor("Go to Heading")
}

func TestQACrashRecoveryAsksOnceForAllFiles(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "beta\n", "c.md": "gamma\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md", "b.md", "c.md"}, env: []string{"MDO_DEBUG_COMMANDS=1"}, crash: true})
	tm.WaitFor("gamma")
	tm.Type("3 ")
	tm.Press("ctrl+pgup")
	tm.WaitFor("beta")
	tm.Type("2 ")
	tm.Press("ctrl+pgup")
	tm.WaitFor("alpha")
	tm.Type("1 ")
	tm.WaitFor("1 alpha")
	paletteQuery(tm, "crash")
	tm.WaitFor("Debug: Crash the Shell")
	tm.Press("enter")
	if code := tm.WaitExit(); code == 0 {
		t.Fatalf("a crash must not exit with code 0")
	}
	if files := recoveryFiles(t, home); len(files) != 3 {
		t.Fatalf("want three recovery files, found %v", files)
	}
	tm = start(t, launch{home: home, dir: dir, args: []string{"a.md", "b.md", "c.md"}})
	scr := tm.WaitFor("Recover unsaved changes?")
	for _, name := range []string{"a.md", "b.md", "c.md", "Restore All", "Discard All"} {
		if !scr.Contains("  " + name) {
			t.Fatalf("the one recovery dialog lists %s:\n%s", name, scr.Text())
		}
	}
	if n := len(scr.FindAll("Recover unsaved changes?")); n != 1 {
		t.Fatalf("%d recovery dialogs are stacked:\n%s", n, scr.Text())
	}
	tm.Press("enter")
	scr = tm.WaitFor("Restored unsaved changes to 3 files")
	if scr.Contains("Recover unsaved changes?") {
		t.Fatalf("one answer settles every file:\n%s", scr.Text())
	}
	tm.WaitFor("3 gamma")
	tm.Press("ctrl+pgup")
	tm.WaitFor("2 beta")
	tm.Press("ctrl+pgup")
	tm.WaitFor("1 alpha")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	left := recoveryFiles(t, home)
	if len(left) != 3 {
		t.Fatalf("the restored, still unsaved text of each file needs its recovery copy: %v", left)
	}
	for _, want := range []string{"1 alpha", "2 beta", "3 gamma"} {
		if !slices.ContainsFunc(left, func(f string) bool { data, _ := os.ReadFile(f); return strings.Contains(string(data), want) }) {
			t.Fatalf("no recovery copy holds %q: %v", want, left)
		}
	}
	tm.Press("ctrl+alt+s")
	tm.WaitForFunc("every tab saved", func(sc *rig.Screen) bool { return !strings.Contains(sc.Line(tabRow), dirtyGlyph) })
	expectFile(t, filepath.Join(dir, "b.md"), "2 beta\n")
	quit(t, tm)
	if left := recoveryFiles(t, home); len(left) != 0 {
		t.Fatalf("recovery files survive the restore and save: %v", left)
	}
}

func TestQAFoldersCreatedOutsideTheAppShowInTheTree(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{".", "a.md"}})
	tm.WaitFor("▪ a.md")
	if err := os.MkdirAll(filepath.Join(dir, "empty", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".hidden"), 0o755); err != nil {
		t.Fatal(err)
	}
	scr := tm.WaitFor("▸ empty", slowWait)
	if scr.Contains(".hidden") {
		t.Fatalf("dot folders stay hidden:\n%s", scr.Text())
	}
	clickTree(t, tm, "empty")
	tm.WaitFor("▸ nested")
	tm.Press("delete")
	tm.WaitFor("everything in it")
	tm.ClickText("  Delete  ")
	scr = tm.ExpectNoText("empty")
	if !scr.Contains("▸ assets") || !scr.Contains("▪ a.md") {
		t.Fatalf("only the chosen folder goes:\n%s", scr.Text())
	}
	expectNoFile(t, filepath.Join(dir, "empty"))
}

func TestQASavingAReadOnlyFileNamesTheFileNotATempPath(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores file permissions")
	}
	dir := vaultWith(t, map[string]string{"sub/locked.md": "alpha\n"})
	outside := t.TempDir()
	locked := filepath.Join(dir, "sub", "locked.md")
	if err := os.Chmod(locked, 0o444); err != nil {
		t.Fatal(err)
	}
	tm := start(t, launch{dir: dir, args: []string{".", "sub/locked.md"}})
	tm.WaitFor("alpha")
	tm.Type("kept ")
	tm.Press("ctrl+s")
	scr := tm.WaitFor("Could not save locked.md: permission denied")
	if scr.Contains(".tmp") || !scr.Contains("Save As (F12)") {
		t.Fatalf("the error names the file, the reason and the way out:\n%s", scr.Text())
	}
	expectFile(t, locked, "alpha\n")
	rowContains(tm, tabRow, "locked.md "+dirtyGlyph)
	tm.Press("f12")
	tm.WaitFor("Save As")
	tm.Press("ctrl+a")
	target := filepath.Join(outside, "copy.md")
	tm.Type(target)
	tm.Press("enter")
	scr = tm.WaitFor("Saved outside the notes folder")
	if !scr.Contains("/copy.md") || !showsPath(statusLine(scr), target) {
		t.Fatalf("the notice and the status bar spell out the real path %s:\n%s", target, scr.Text())
	}
	expectFile(t, target, "kept alpha\n")
	expectFile(t, locked, "alpha\n")
}

func TestQASaveWritesInPlaceWhenOnlyTheFolderIsReadOnly(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := vaultWith(t, map[string]string{"sub/a.md": "alpha\n", "real/target.md": "linked\n"})
	if err := os.Symlink(filepath.Join(dir, "real", "target.md"), filepath.Join(dir, "link.md")); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(dir, "sub")
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o755) })
	tm := start(t, launch{dir: dir, args: []string{".", "link.md", "sub/a.md"}})
	tm.WaitFor("alpha")
	tm.Type("kept ")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved a.md")
	expectFile(t, filepath.Join(folder, "a.md"), "kept alpha\n")
	tm.Press("ctrl+pgup")
	tm.WaitFor("linked")
	tm.Type("through ")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved link.md")
	expectFile(t, filepath.Join(dir, "real", "target.md"), "through linked\n")
	if info, err := os.Lstat(filepath.Join(dir, "link.md")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("saving through a symlink must keep the link: %v %v", info, err)
	}
}

func showsPath(line, target string) bool {
	for _, field := range strings.Fields(line) {
		head, tail, cut := strings.Cut(field, "…")
		if field == target || cut && len(head) > 1 && strings.HasPrefix(target, head) && strings.HasSuffix(target, tail) && strings.HasSuffix(tail, "/"+filepath.Base(target)) {
			return true
		}
	}
	return false
}
