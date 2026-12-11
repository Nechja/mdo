package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func twoModified(t *testing.T) (*rig.Term, string) {
	t.Helper()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md"}, config: autosaveOff})
	tm.WaitFor("bravo")
	tm.Type("B")
	rowContains(tm, tabRow, "b.md "+dirtyGlyph)
	tm.Press("alt+1")
	expectActive(tm, "a.md", "alpha")
	tm.Type("A")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	return tm, dir
}

func expectExit(t testing.TB, tm *rig.Term, want int) {
	t.Helper()
	if code := tm.WaitExit(); code != want {
		t.Fatalf("exit code %d, want %d", code, want)
	}
	if tm.Screen().AltScreen {
		t.Fatalf("the terminal was left on the alternate screen")
	}
}

func buttonX(t testing.TB, tm *rig.Term, label string) (x, y int) {
	t.Helper()
	s := tm.WaitForFunc("all three buttons drawn", func(s *rig.Screen) bool {
		_, row, found := s.Find("Don't Save")
		return found && strings.Contains(s.Line(row), "Cancel")
	})
	_, y, _ = s.Find("Don't Save")
	for _, p := range s.FindAll(label) {
		if p.Y == y && (label != "Save" || s.Cell(p.X-1, y).Content == " " && s.Cell(p.X-2, y).Content == " ") {
			return p.X, y
		}
	}
	t.Fatalf("button %q not found on row %d: %q", label, y, s.Line(y))
	return 0, 0
}

func TestLifecycleQuitWithNothingUnsavedExitsZero(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("ctrl+q")
	expectExit(t, tm, 0)
	s := tm.Screen()
	if s.Mouse != rig.MouseOff || s.BracketedPaste {
		t.Fatalf("terminal modes were not restored: mouse=%v paste=%v", s.Mouse, s.BracketedPaste)
	}
}

func TestLifecycleQuitAsksPerModifiedFileWithMnemonics(t *testing.T) {
	t.Parallel()
	tm, dir := twoModified(t)
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Type("r")
	tm.WaitFor("Save changes to a.md?")
	tm.Type("s")
	tm.WaitFor("Save changes to b.md?")
	expectActive(tm, "b.md", "Bbravo")
	tm.ClickText(dontSave)
	expectExit(t, tm, 0)
	expectFile(t, filepath.Join(dir, "a.md"), "Aalpha\n")
	expectFile(t, filepath.Join(dir, "b.md"), "bravo\n")
}

func TestLifecycleQuitAnsweredWithTabArrowsAndEnter(t *testing.T) {
	t.Parallel()
	tm, dir := twoModified(t)
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Press("left", "left", "enter")
	tm.WaitFor("Save changes to a.md?")
	tm.Press("tab", "shift+tab", "enter")
	tm.WaitFor("Save changes to b.md?")
	tm.Press("right", "enter")
	expectExit(t, tm, 0)
	expectFile(t, filepath.Join(dir, "a.md"), "Aalpha\n")
	expectFile(t, filepath.Join(dir, "b.md"), "bravo\n")
}

func TestLifecycleQuitAnsweredWithMouse(t *testing.T) {
	t.Parallel()
	tm, dir := twoModified(t)
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	x, y := buttonX(t, tm, "Review Each")
	tm.Click(x+len("Review Each")-1, y)
	tm.WaitFor("Save changes to a.md?")
	x, y = buttonX(t, tm, "Save")
	tm.Click(x, y)
	tm.WaitFor("Save changes to b.md?")
	x, y = buttonX(t, tm, "Don't Save")
	tm.Click(x+3, y)
	expectExit(t, tm, 0)
	expectFile(t, filepath.Join(dir, "a.md"), "Aalpha\n")
	expectFile(t, filepath.Join(dir, "b.md"), "bravo\n")
}

func TestLifecycleQuitCancelKeepsRunningWithBothTabs(t *testing.T) {
	t.Parallel()
	tm, dir := twoModified(t)
	stillOpen := func() {
		t.Helper()
		tm.WaitGone("Unsaved changes")
		expectTabs(tm, "a.md", "b.md")
		rowContains(tm, tabRow, "a.md "+dirtyGlyph)
		rowContains(tm, tabRow, "b.md "+dirtyGlyph)
		expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
		expectFile(t, filepath.Join(dir, "b.md"), "bravo\n")
	}
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Type("c")
	stillOpen()
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Press("esc")
	stillOpen()
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Press("enter")
	stillOpen()
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	x, y := buttonX(t, tm, "Cancel")
	tm.Click(x, y)
	stillOpen()
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Type("r")
	tm.WaitFor("Save changes to a.md?")
	tm.Press("esc")
	stillOpen()
	tm.Type("Z")
	tm.ExpectText("AZalpha")
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Type("r")
	tm.WaitFor("Save changes to a.md?")
	tm.ClickText(dontSave)
	tm.WaitFor("Save changes to b.md?")
	tm.Press("esc")
	tm.WaitGone("Unsaved changes")
	expectTabs(tm, "a.md", "b.md")
	expectActive(tm, "b.md", "Bbravo")
	expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
	quit2(t, tm, "s")
	expectFile(t, filepath.Join(dir, "a.md"), "AZalpha\n")
	expectFile(t, filepath.Join(dir, "b.md"), "Bbravo\n")
}

func TestLifecycleQuitFromMenu(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("f10")
	tm.WaitFor("Quit")
	tm.ClickText("Quit")
	expectExit(t, tm, 0)
}

func recoveryFiles(t testing.TB, home string) []string {
	t.Helper()
	var found []string
	for _, pattern := range []string{
		filepath.Join(home, ".config", "mdo", "recovery", "*.md"),
		filepath.Join(home, ".local", "state", "mdoffice", "recovery", "*.md"),
	} {
		matches, _ := filepath.Glob(pattern)
		found = append(found, matches...)
	}
	return found
}

func crashWithUnsavedEdit(t *testing.T) (home, dir string) {
	t.Helper()
	home = t.TempDir()
	dir = vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md"}, env: []string{"MDO_DEBUG_COMMANDS=1"}, crash: true, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Type("unsaved ")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("crash")
	tm.WaitFor("Debug: Crash the Shell")
	tm.Press("enter")
	if code := tm.WaitExit(); code == 0 {
		t.Fatalf("a crash must not exit with code 0")
	}
	s := tm.Screen()
	if s.AltScreen || s.Mouse != rig.MouseOff {
		t.Fatalf("terminal not restored after the crash: alt=%v mouse=%v", s.AltScreen, s.Mouse)
	}
	if !strings.Contains(tm.Output(), "Unsaved changes were kept") {
		t.Fatalf("the crash report does not mention the kept changes:\n%s", s.Text())
	}
	files := recoveryFiles(t, home)
	if len(files) != 1 {
		t.Fatalf("want one recovery file, found %v", files)
	}
	if !strings.Contains(tm.Output(), filepath.Base(files[0])) {
		t.Fatalf("the crash report does not name %s", files[0])
	}
	expectFile(t, files[0], "unsaved alpha\n")
	expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
	return home, dir
}

func TestLifecycleCrashKeepsUnsavedChangesAndRestoreBringsThemBack(t *testing.T) {
	t.Parallel()
	home, dir := crashWithUnsavedEdit(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md"}})
	tm.WaitFor("Recover unsaved changes?")
	tm.SnapshotPNG("recover")
	tm.Press("enter")
	tm.WaitFor("unsaved alpha")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
	tm.Press("ctrl+s")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	expectFile(t, filepath.Join(dir, "a.md"), "unsaved alpha\n")
	quit(t, tm)
	if left := recoveryFiles(t, home); len(left) != 0 {
		t.Fatalf("recovery files survive a restore and save: %v", left)
	}
}

func TestLifecycleCrashRecoveryDiscard(t *testing.T) {
	t.Parallel()
	home, dir := crashWithUnsavedEdit(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md"}})
	tm.WaitFor("Recover unsaved changes?")
	tm.ClickText("Discard")
	tm.WaitGone("Recover unsaved changes?")
	tm.ExpectNoText("unsaved alpha")
	tm.ExpectText("alpha")
	rowContains(tm, tabRow, "a.md "+closeGlyph)
	quit(t, tm)
	if left := recoveryFiles(t, home); len(left) != 0 {
		t.Fatalf("discarded recovery files are still there: %v", left)
	}
	tm = start(t, launch{home: home, dir: dir, args: []string{"a.md"}})
	tm.WaitFor("alpha")
	tm.ExpectNoText("Recover unsaved changes?")
	quit(t, tm)
}

func TestLifecycleCrashRecoveryOfferedWhenSessionRestoresTheFile(t *testing.T) {
	t.Parallel()
	home, dir := crashWithUnsavedEdit(t)
	tm := start(t, launch{home: home, dir: dir, config: autosaveOff})
	tm.WaitFor("Start")
	tm.Press("ctrl+o")
	tm.WaitFor("Open File")
	tm.Type("a.md")
	tm.Press("enter")
	tm.WaitFor("Recover unsaved changes?")
	tm.Type("r")
	tm.WaitFor("unsaved alpha")
	tm.ExpectText("Restored unsaved changes to a.md")
	quit2(t, tm, dontSave)
}

func TestLifecycleCrashOfUntitledDocumentIsRestored(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := sampleVault(t)
	tm := start(t, launch{home: home, dir: dir, env: []string{"MDO_DEBUG_COMMANDS=1"}, crash: true})
	tm.WaitFor("Start")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("never saved")
	rowContains(tm, tabRow, "Untitled-1 "+dirtyGlyph)
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("crash")
	tm.WaitFor("Debug: Crash the Shell")
	tm.Press("enter")
	if code := tm.WaitExit(); code == 0 {
		t.Fatalf("a crash must not exit with code 0")
	}
	tm = start(t, launch{home: home, dir: dir})
	tm.WaitFor("never saved")
	tm.ExpectText("Restored unsaved documents")
	rowContains(tm, tabRow, dirtyGlyph)
	quit2(t, tm, dontSave)
}

func TestLifecycleWelcomeTabKeyboardAndLogo(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	expectTabs(tm, "Welcome")
	tm.ExpectText("Notes, letters and reports")
	s := tm.WaitFor("Color Theme…")
	x, y, _ := s.Find("New File")
	_, selected := themeColor("rainbow-dark", theme.PickerItemSelected)
	tm.ExpectCellBg(x, y, selected)
	tm.Press("down")
	tm.ExpectCellBg(x, y+1, selected)
	if tm.Screen().Cell(x, y).Bg == selected {
		t.Fatalf("two welcome rows are selected")
	}
	tm.Press("up", "enter")
	expectTabs(tm, "Untitled-1")
	tm.ExpectNoText("Start")
	tm.Type("text")
	clickTitleMark(tm)
	tm.WaitFor("Start")
	expectTabs(tm, "Untitled-1", "Welcome")
	tm.Press("end", "up")
	px, py, _ := tm.Screen().Find("Command Palette")
	tm.ExpectCellBg(px, py, selected)
	tm.Press("enter")
	tm.WaitFor("Type a command")
	tm.Press("esc")
	tm.WaitGone("Type a command")
	tm.ClickText("Open File…")
	tm.WaitFor("Path inside this folder")
	tm.Press("esc")
	quit2(t, tm, dontSave)
}

func TestLifecycleWelcomeShowsNoStaleRecents(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{empty: true})
	tm.WaitFor("Start")
	if s := rowContains(tm, statusRow(tm), "Rainbow Dark"); s.Contains("Recent") {
		t.Fatalf("a first run has no recent files:\n%s", s.Text())
	}
	tm.ExpectText("This folder is empty")
	if entries, _ := os.ReadDir(tm.Dir()); len(entries) != 0 {
		t.Fatalf("starting in an empty folder wrote %d entries into it", len(entries))
	}
	quit(t, tm)
}

func TestLifecycleQuitSavingUntitledAsksForNameThenExits(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("draft")
	rowContains(tm, tabRow, "Untitled-1 "+dirtyGlyph)
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.Type("s")
	tm.WaitFor("Save As")
	tm.Press("esc")
	tm.WaitGone("Save As")
	rowContains(tm, tabRow, "Untitled-1 "+dirtyGlyph)
	tm.Type(" two")
	tm.ExpectText("draft two")
	tm.Press("ctrl+q")
	tm.WaitFor("Unsaved changes")
	tm.Type("s")
	tm.WaitFor("Save As")
	tm.Type("kept.md")
	tm.Press("enter")
	expectExit(t, tm, 0)
	expectFile(t, filepath.Join(tm.Dir(), "kept.md"), "draft two\n")
}

func TestLifecycleQuitKeyIsIgnoredWhileADialogIsOpen(t *testing.T) {
	t.Parallel()
	tm, dir := twoModified(t)
	tm.Press("ctrl+q")
	tm.WaitFor("Save them before quitting?")
	tm.Press("ctrl+q", "ctrl+w", "ctrl+s")
	tm.Type("x")
	tm.Press("esc")
	tm.WaitGone("Unsaved changes")
	expectTabs(tm, "a.md", "b.md")
	tm.ExpectNoText("xAalpha")
	expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
	quit2(t, tm, dontSave)
}

func TestLifecycleResizeBelowMinimumAndBackKeepsDocument(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Roadmap.md"}, config: autosaveOff})
	tm.WaitFor("# Roadmap")
	tm.Type("kept ")
	tm.WaitFor("kept # Roadmap")
	tm.Resize(20, 4)
	tm.WaitFor("too small")
	tm.Resize(120, 36)
	tm.WaitFor("kept # Roadmap")
	rowContains(tm, tabRow, "Roadmap.md "+dirtyGlyph)
	quit2(t, tm, dontSave)
}

func TestLifecycleWelcomeListsTheFourAppsAndCreatesWithKeyboardAndMouse(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{120, 36}, {80, 24}, {60, 16}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{cols: size[0], rows: size[1]})
			s := tm.WaitFor("Color Theme…")
			tm.SnapshotPNG("welcome")
			_, first, _ := s.Find("¶ Write")
			x := -1
			for i, app := range []string{"¶ Write", "▦ Mathlines", "▭ Deck", "▚ Pixels"} {
				ax, ay, ok := s.Find(app)
				if !ok || ay != first+i || (x >= 0 && ax != x) {
					t.Fatalf("the apps are listed in one aligned column, %q is at (%d,%d):\n%s", app, ax, ay, s.Text())
				}
				x = ax
			}
			right := -1
			hints := []string{"Ctrl+N", "New Spreadsheet…", "New Presentation", "New Picture…"}
			if size[0] < 100 {
				hints = hints[:1]
				if !s.Contains("Spreadsheets with formulas") {
					t.Fatalf("narrow Welcome keeps the descriptions whole and drops the command names:\n%s", s.Text())
				}
			}
			for i, hint := range hints {
				hx := findOnRow(t, s, first+i, hint) + len([]rune(hint))
				if right >= 0 && hx != right {
					t.Fatalf("the hint %q ends at column %d, the one above at %d:\n%s", hint, hx, right, s.Text())
				}
				right = hx
			}
			if cols, _ := s.Size(); right > cols-2 {
				t.Fatalf("the welcome block touches the right edge:\n%s", s.Text())
			}
			tm.Press("enter")
			expectTabs(tm, "Untitled-1")
			clickTitleMark(tm)
			tm.WaitFor("Color Theme…")
			tm.Press("down", "down", "enter")
			tm.WaitFor("# Presentation title")
			clickTitleMark(tm)
			tm.WaitFor("Color Theme…")
			tm.ClickText("Spreadsheets wit")
			tm.WaitFor("What kind of sheet?")
			tm.Press("enter")
			tm.WaitFor("Cell A1")
			clickTitleMark(tm)
			tm.WaitFor("Color Theme…")
			tm.Press("end", "home", "down", "down", "down", "enter")
			tm.WaitFor("Picture name")
		})
	}
}
