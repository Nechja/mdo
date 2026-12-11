package e2e

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const palettePrompt = "Type a command"

func paletteOpen(tm *rig.Term) *rig.Screen {
	tm.WaitFor("Command Palette")
	return tm.WaitFor(palettePrompt)
}

func paletteClosed(tm *rig.Term) *rig.Screen {
	return tm.ExpectNoText("Command Palette")
}

func pickerRowSelected(tm *rig.Term, label string) *rig.Screen {
	selected := chromeBg(chromeDark, theme.PickerItemSelected)
	return tm.WaitForFunc("picker row "+label+" is highlighted", func(s *rig.Screen) bool {
		x, y, ok := s.Find(label)
		return ok && s.Cell(x, y).Bg == selected && s.Cell(x-1, y).Bg == selected
	})
}

func pickerFirstRow(t testing.TB, s *rig.Screen) int {
	t.Helper()
	for _, p := range s.FindAll("├") {
		return p.Y + 1
	}
	_, y, ok := s.Find("⌕")
	if !ok {
		t.Fatalf("no picker on screen:\n%s", s.Text())
	}
	return y + 2
}

func TestPaletteOpensFromEveryLegacyBinding(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}, keyboard: rig.KeyboardLegacy})
	tm.WaitFor("Markdown Office sample vault")
	for _, key := range []string{"f1", "ctrl+k"} {
		tm.Press(key)
		paletteOpen(tm)
		tm.Press("esc")
		paletteClosed(tm)
	}
	tm.Type("still editing")
	tm.ExpectText("still editing")
}

func TestPaletteOpensWithCtrlShiftPOnKitty(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}, keyboard: rig.KeyboardKitty})
	tm.WaitFor("Markdown Office sample vault")
	for _, key := range []string{"ctrl+shift+p", "f1", "ctrl+k"} {
		tm.Press(key)
		paletteOpen(tm)
		tm.Type("save as")
		scr := pickerRowSelected(tm, "File: Save As…")
		if _, y, _ := scr.Find("File: Save As…"); !strings.Contains(scr.Line(y), "  Ctrl+Shift+S │") {
			t.Fatalf("with the Kitty keyboard the palette shows the enhanced binding: %q", scr.Line(y))
		}
		tm.Press("esc")
		paletteClosed(tm)
	}
}

func TestPaletteListsCommandsWithCategoryAndKey(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}, keyboard: rig.KeyboardLegacy})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("f1")
	scr := paletteOpen(tm)
	first := pickerFirstRow(t, scr)
	if got := scr.Line(first); !strings.Contains(got, "│ Commands ") {
		t.Fatalf("the first list row is the section header, got %q", scr.Line(first))
	}
	edge := -1
	for label, key := range map[string]string{"Editor: Copy": "Ctrl+C", "Editor: Cursor Word Left": "Ctrl+←", "Editor: Cursor to Line End": "End"} {
		tm.Press("ctrl+a")
		tm.Type(strings.ToLower(label))
		pickerRowSelected(tm, label)
		scr = tm.WaitStable(150 * time.Millisecond)
		x, y, _ := scr.Find(label)
		line := []rune(strings.TrimRight(strings.TrimRight(scr.Line(y), " "), "│▐ "))
		if !strings.HasSuffix(string(line), "  "+key) {
			t.Fatalf("%q must show %q at the right edge: %q", label, key, string(line))
		}
		if edge >= 0 && len(line) != edge {
			t.Fatalf("key hints must share one right edge: %d vs %d", len(line), edge)
		}
		edge = len(line)
		_ = x
	}
	tm.Press("ctrl+a")
	tm.Type("save")
	tm.WaitFor("⌕ save")
	scr = tm.WaitFor("File: Save As…")
	if !strings.Contains(scr.Line(pickerFirstRow(t, scr)), "File: Save") {
		t.Fatalf("typing save ranks File: Save first: %q", scr.Line(pickerFirstRow(t, scr)))
	}
	for label, key := range map[string]string{"File: Save As…": "F12", "File: Save All": "Ctrl+Alt+S"} {
		_, y, _ := scr.Find(label)
		if !strings.Contains(scr.Line(y), key) {
			t.Fatalf("%q must show the legacy binding %q: %q", label, key, scr.Line(y))
		}
	}
	tm.ExpectNoText("Editor: Copy")
}

func TestPaletteFuzzyFilterHighlightsAndRuns(t *testing.T) {
	t.Parallel()
	dir := sampleVault(t)
	tm := start(t, launch{dir: dir, args: []string{"Roadmap.md"}})
	tm.WaitFor("Ln 1, Col 1")
	before := readFile(t, filepath.Join(dir, "Roadmap.md"))
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("theme")
	tm.WaitFor("⌕ theme")
	scr := pickerRowSelected(tm, "View: Next Theme")
	tm.SnapshotPNG("palette-filtering")
	match := chromeFg(chromeDark, theme.PickerMatch)
	for _, label := range []string{"View: Next Theme", "View: Color Theme…", "View: Previous Theme"} {
		x, y, ok := scr.Find(label)
		if !ok {
			t.Fatalf("%q must match the query theme:\n%s", label, scr.Text())
		}
		start := x + strings.Index(label, "Theme")
		for i := 0; i < len("Theme"); i++ {
			if c := scr.Cell(start+i, y); c.Fg != match {
				t.Fatalf("matched letter %q of %q must use picker.match: %s", c.Content, label, c)
			}
		}
		if c := scr.Cell(x, y); c.Fg == match {
			t.Fatalf("unmatched letters of %q keep the item colour: %s", label, c)
		}
	}
	tm.Press("ctrl+a", "backspace")
	tm.WaitFor(palettePrompt)
	tm.Type("zzqqzz")
	tm.ExpectText("No matching commands")
	tm.Press("enter")
	tm.ExpectText("No matching commands")
	tm.Press("ctrl+a")
	tm.Type("hrule")
	pickerRowSelected(tm, "Insert: Insert Horizontal Rule")
	tm.Press("enter")
	paletteClosed(tm)
	chromeStatusHas(tm, "Roadmap.md ●")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved Roadmap.md")
	after := readFile(t, filepath.Join(dir, "Roadmap.md"))
	firstLine, rest, _ := strings.Cut(before, "\n")
	if want := firstLine + "\n---\n\n" + rest; after != want {
		t.Fatalf("Insert Horizontal Rule must add a rule and a fresh line after the first line:\n got %q\nwant %q", after, want)
	}
}

func TestPaletteMouseClickOutsideClosesAndClickRuns(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("f1")
	paletteOpen(tm)
	tm.Click(3, 30)
	paletteClosed(tm)
	tm.ExpectText("Roadmap.md")
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("sidebar")
	tm.WaitFor("⌕ sidebar")
	scr := tm.WaitFor("View: Sidebar")
	x, y, _ := scr.Find("View: Sidebar")
	tm.Click(x+30, y)
	paletteClosed(tm)
	tm.ExpectNoText("Roadmap.md")
}

func TestPaletteRemembersRecentCommandsAcrossRestarts(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), sampleVault(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("f1")
	scr := paletteOpen(tm)
	if scr.Contains("Recently used") {
		t.Fatalf("a fresh profile has no recent commands:\n%s", scr.Text())
	}
	tm.Type("current line")
	pickerRowSelected(tm, "View: Highlight Current Line")
	tm.Press("enter")
	paletteClosed(tm)
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("line numbers")
	pickerRowSelected(tm, "View: Line Numbers")
	tm.Press("enter")
	paletteClosed(tm)
	expectRecents := func(tm *rig.Term) {
		t.Helper()
		tm.Press("f1")
		scr := paletteOpen(tm)
		first := pickerFirstRow(t, scr)
		want := []string{"Recently used", "View: Line Numbers", "View: Highlight Current Line", "Commands"}
		for i, text := range want {
			if !strings.Contains(scr.Line(first+i), text) {
				t.Fatalf("palette row %d must be %q, got %q", i, text, scr.Line(first+i))
			}
		}
		if n := len(scr.FindAll("View: Line Numbers")); n != 1 {
			t.Fatalf("a recent command is listed once, found %d", n)
		}
		pickerRowSelected(tm, "View: Line Numbers")
		tm.Press("esc")
		paletteClosed(tm)
	}
	expectRecents(tm)
	waitSessionHolds(t, tm, home, `key = "recent_commands"`, `value = ["view.toggle-line-numbers", "view.toggle-current-line"]`)
	quit(t, tm)
	if config := chromeConfig(t, tm); strings.Contains(config, "recent_commands") {
		t.Fatalf("recent commands belong in session.toml, not config.toml:\n%s", config)
	}

	again := start(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	again.WaitFor("Markdown Office sample vault")
	chromeStatusHas(again, "README.md")
	expectRecents(again)
}

func TestPaletteGreysDisabledCommands(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("save")
	tm.ExpectText("File: Save All")
	tm.ExpectNoText("File: Save As…")
	tm.Press("ctrl+a")
	tm.Type("statistics")
	tm.ExpectText("No matching commands")
	tm.Press("ctrl+a")
	tm.Type("new file")
	pickerRowSelected(tm, "File: New File")
	tm.Press("enter")
	paletteClosed(tm)
	chromeRowHas(tm, 1, "Untitled-1")
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("undo")
	tm.WaitForFunc("the palette filtered by undo shows the disabled Undo greyed with its reason", func(s *rig.Screen) bool {
		return s.Contains("⌕ undo") && s.Contains("Editor: Undo") && s.Contains("Nothing to undo")
	})
	tm.Press("esc")
	paletteClosed(tm)
	tm.Type("x")
	chromeStatusHas(tm, "Untitled-1 ●")
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("undo")
	pickerRowSelected(tm, "Editor: Undo")
	tm.Press("ctrl+a")
	tm.Type("statistics")
	pickerRowSelected(tm, "Tools: Document Statistics")
	tm.Press("ctrl+a")
	tm.Type("save")
	pickerRowSelected(tm, "File: Save")
}

func TestPaletteKeyboardShortcutsListsEveryBinding(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, keyboard: rig.KeyboardLegacy})
	tm.WaitFor("# Long file")
	tm.Press("alt+h")
	menuTitleOpen(t, tm, "Help")
	tm.Type("k")
	tm.WaitFor("Keyboard Shortcuts")
	tm.Press("enter")
	scr := tm.WaitFor("Search commands and keys")
	tm.SnapshotPNG("keyboard-shortcuts")
	first := pickerFirstRow(t, scr)
	x, _, _ := scr.Find("⌕")
	header, _, _ := strings.Cut(strings.TrimSpace(string([]rune(scr.Line(first))[x:])), "  ")
	if header == "" || !scr.Cell(x, first).Bold {
		t.Fatalf("shortcuts are grouped by category under bold section headers, the first list row is %q", scr.Line(first))
	}
	tm.Type("copy")
	scr = tm.WaitFor("Ctrl+C  Ctrl+Ins")
	_, y, _ := scr.Find("Ctrl+C  Ctrl+Ins")
	if !strings.Contains(scr.Line(y), "Copy") {
		t.Fatalf("Copy must list all its bindings:\n%s", scr.Text())
	}
	tm.Press("ctrl+a")
	tm.Type("palette")
	scr = pickerRowSelected(tm, "Command Palette…")
	_, y, _ = scr.Find("Command Palette…")
	if !strings.Contains(scr.Line(y), "F1  Ctrl+K") || strings.Contains(scr.Line(y), "Ctrl+Shift+P") {
		t.Fatalf("every binding this terminal can send is listed, and only those: %q", scr.Line(y))
	}
	tm.Press("ctrl+a")
	tm.Type("ctrl+g")
	pickerRowSelected(tm, "Go to Line…")
	tm.Press("ctrl+a")
	tm.Type("f11")
	pickerRowSelected(tm, "Zen Mode")
	tm.Press("ctrl+a")
	tm.Type("ctrl+g")
	pickerRowSelected(tm, "Go to Line…")
	tm.Press("enter")
	tm.ExpectNoText("Search commands and keys")
	tm.ExpectText("Go to Line")
	tm.Type("3")
	tm.Press("enter")
	chromeStatusHas(tm, "Ln 3, Col 1")
}

func gotoLine(tm *rig.Term, input string) {
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type(input)
	tm.WaitFor(input)
	tm.Press("enter")
	tm.ExpectNoText("Go to Line")
}

func TestPaletteGoToLineAcceptsLineColumnAndNegative(t *testing.T) {
	t.Parallel()
	dir := sampleVault(t)
	lines := strings.Count(readFile(t, filepath.Join(dir, "Long.md")), "\n") + 1
	tm := start(t, launch{dir: dir, args: []string{"Long.md"}})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("ctrl+g")
	scr := tm.WaitFor("Go to Line")
	if !scr.Contains("Line 1–" + strconv.Itoa(lines)) {
		t.Fatalf("the prompt states the valid range 1–%d:\n%s", lines, scr.Text())
	}
	tm.Type("12")
	tm.Press("enter")
	tm.ExpectNoText("Go to Line")
	chromeStatusHas(tm, "Ln 12, Col 1")
	scr = tm.ExpectText("Line 10: the quick")
	_, y, _ := scr.Find("Line 10: the quick")
	if scr.Cursor.Y != y {
		t.Fatalf("the cursor must sit on the row of buffer line 12 (row %d), it is on %d", y, scr.Cursor.Y)
	}
	gotoLine(tm, "12:5")
	chromeStatusHas(tm, "Ln 12, Col 5")
	gotoLine(tm, "-1")
	chromeStatusHas(tm, "Ln "+strconv.Itoa(lines)+", Col 1")
	gotoLine(tm, "-"+strconv.Itoa(lines-2))
	chromeStatusHas(tm, "Ln 3, Col 1")
	gotoLine(tm, "99999")
	chromeStatusHas(tm, "Ln "+strconv.Itoa(lines)+", Col 1")
	gotoLine(tm, "3:999")
	chromeStatusHas(tm, "Ln 3, Col 53")
	tm.Type("!")
	tm.ExpectText("lazy dog.!")
}

func TestPaletteGoToLineRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("down", "down")
	chromeStatusHas(tm, "Ln 3, Col 1")
	tm.Press("ctrl+g")
	tm.WaitFor("Go to Line")
	tm.Type("abc")
	problem := chromeFg(chromeDark, theme.GutterError)
	tm.ExpectStyleAt("Enter a line number, for example 42 or 42:7", func(c rig.Cell) bool { return c.Fg == problem })
	tm.SnapshotPNG("goto-error")
	tm.Press("enter")
	tm.ExpectText("Enter a line number, for example 42 or 42:7")
	tm.ExpectText("Go to Line")
	tm.Press("backspace", "backspace", "backspace")
	tm.Type("7")
	tm.ExpectNoText("Enter a line number")
	tm.Type("x")
	tm.ExpectText("Enter a line number")
	tm.Press("esc")
	tm.ExpectNoText("Go to Line")
	chromeStatusHas(tm, "Ln 3, Col 1")
	tm.Type("typed")
	tm.ExpectText("typedLine 1:")
}

func TestPaletteGoToLineOpensFromStatusSegment(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	scr := chromeStatusHas(tm, "Ln 1, Col 1")
	row := chromeLastRow(tm)
	tm.Click(chromeFindOnRow(t, scr, row, "Ln 1, Col 1")+2, row)
	tm.WaitFor("Go to Line")
	tm.Type("40:3")
	tm.Press("enter")
	chromeStatusHas(tm, "Ln 40, Col 3")
}
