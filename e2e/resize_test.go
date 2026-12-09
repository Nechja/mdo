package e2e

import (
	"strconv"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

type termSize struct{ cols, rows int }

var resizeLadder = []termSize{{100, 30}, {80, 24}, {60, 20}, {44, 12}, {40, 10}, {30, 8}, {24, 6}, {20, 5}, {10, 3}, {1, 1}, {24, 6}, {64, 14}, {120, 36}}

func (s termSize) String() string { return strconv.Itoa(s.cols) + "x" + strconv.Itoa(s.rows) }

func (s termSize) tooSmall() bool { return s.cols < 24 || s.rows < 6 }

func resizeTo(tm *rig.Term, size termSize, what string, ok func(s *rig.Screen) bool) *rig.Screen {
	tm.Resize(size.cols, size.rows)
	return tm.WaitForFunc(what+" at "+size.String(), func(s *rig.Screen) bool {
		cols, rows := s.Size()
		return cols == size.cols && rows == size.rows && ok(s)
	})
}

func resizeFresh(tm *rig.Term, size termSize, what string, ok func(s *rig.Screen) bool) *rig.Screen {
	tm.Resize(1, 1)
	tm.Resize(size.cols, size.rows)
	return tm.WaitForFunc(what+" repainted at "+size.String(), func(s *rig.Screen) bool {
		cols, rows := s.Size()
		return cols == size.cols && rows == size.rows && !s.Cell(cols-1, rows-1).Bg.Default && !s.Cell(0, 0).Bg.Default && ok(s)
	})
}

func tooSmallShown(size termSize) func(s *rig.Screen) bool {
	return func(s *rig.Screen) bool {
		text := s.Text()
		switch {
		case size.cols >= 18:
			return strings.Contains(text, "Terminal too small") && !strings.Contains(text, "File")
		case size.cols >= 4 && size.rows >= 2:
			return strings.Contains(text, "Ter") && !strings.Contains(text, "File")
		}
		return !strings.Contains(text, "File")
	}
}

func chromeIntact(size termSize, editorText string) func(s *rig.Screen) bool {
	return func(s *rig.Screen) bool {
		if !strings.Contains(s.Line(0), "File") || !strings.Contains(s.Line(size.rows-1), "Ln ") {
			return false
		}
		if sidebar := strings.Contains(s.Text(), "▤ Files"); sidebar != (size.cols >= 64) {
			return false
		}
		if !strings.Contains(s.Text(), editorText) {
			return false
		}
		for y := 0; y < size.rows; y++ {
			if len([]rune(s.Line(y))) > size.cols {
				return false
			}
		}
		return s.CursorVisible && s.Cursor.X >= 0 && s.Cursor.X < size.cols && s.Cursor.Y >= 2 && s.Cursor.Y < size.rows-1
	}
}

func TestResizeEditorKeepsItsInvariantsAtEverySize(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitForFunc("initial layout", chromeIntact(termSize{120, 36}, "# Long file"))
	for _, size := range resizeLadder {
		if size.tooSmall() {
			resizeTo(tm, size, "too small message", tooSmallShown(size))
			continue
		}
		scr := resizeTo(tm, size, "chrome", chromeIntact(size, "# Long file"))
		bar := scr.Line(0)
		named := strings.Contains(bar, "MDO")
		everyMenu := strings.Contains(bar, "Help") && !strings.Contains(bar, "…")
		switch {
		case named && !everyMenu:
			t.Fatalf("the product name must never push a menu out of the bar, at %s row 0 is %q", size, bar)
		case size.cols >= 80 && !named:
			t.Fatalf("the product name shows once it fits beside every menu, at %s row 0 is %q", size, bar)
		case size.cols >= 80 && !everyMenu:
			t.Fatalf("every menu title fits from 80 columns up, at %s row 0 is %q", size, bar)
		case size.cols < 62 && !strings.Contains(bar, "…"):
			t.Fatalf("a bar too narrow for every menu marks the overflow, at %s row 0 is %q", size, bar)
		}
	}
	tm.Type("after resizing ")
	tm.ExpectText("after resizing # Long file")
	chromeStatusHas(tm, "Ln 1, Col 16")
}

func TestResizeKeepsTheCursorVisibleDeepInTheFile(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md", "+200"}})
	chromeStatusHas(tm, "Ln 200, Col 1")
	for _, size := range resizeLadder {
		if size.tooSmall() {
			resizeTo(tm, size, "too small message", tooSmallShown(size))
			continue
		}
		scr := resizeTo(tm, size, "chrome", chromeIntact(size, "Line 1"))
		if !strings.Contains(scr.Line(size.rows-1), "Ln 200, Col 1") {
			t.Fatalf("resizing must not move the cursor, status at %s: %q", size, scr.Line(size.rows-1))
		}
		row := scr.Line(scr.Cursor.Y)
		if !strings.Contains(row, "200 ") {
			t.Fatalf("the cursor row at %s must show buffer line 200: %q", size, row)
		}
	}
}

func boxOnScreen(s *rig.Screen) bool {
	opens, closes := s.FindAll("╭"), s.FindAll("╯")
	if len(opens) != 1 || len(closes) != 1 {
		return false
	}
	return opens[0].X < closes[0].X && opens[0].Y < closes[0].Y
}

func TestResizeWithMenuOpen(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	tm.Press("alt+v")
	tm.WaitFor("Appearance")
	menuGoTo(t, tm, "Appearance")
	tm.Press("right")
	tm.WaitFor("Icon Set…")
	for _, size := range resizeLadder {
		if size.tooSmall() {
			resizeTo(tm, size, "too small message", tooSmallShown(size))
			continue
		}
		scr := resizeFresh(tm, size, "open menu", func(s *rig.Screen) bool {
			return len(s.FindAll("╯")) >= 1 && strings.Contains(s.Line(0), "File")
		})
		if top := scr.FindAll("╭")[0]; top.Y != 1 {
			t.Fatalf("the dropdown hangs below the menu bar at %s, its top is on row %d", size, top.Y)
		}
		if size.rows >= 20 && size.cols >= 60 && (!scr.Contains("Command Palette…") || !scr.Contains("Icon Set…")) {
			t.Fatalf("menu and submenu stay open and readable at %s:\n%s", size, scr.Text())
		}
		if size.rows >= 20 && size.cols >= 60 && len(scr.FindAll("╭")) != 2 {
			t.Fatalf("both menu levels stay open at %s:\n%s", size, scr.Text())
		}
	}
	tm.Press("up")
	menuSelected(tm, "Reduced Motion")
	tm.Press("esc", "esc")
	menuClosed(tm)
}

func TestResizeWithPaletteOpen(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	tm.Press("f1")
	scr := paletteOpen(tm)
	open, _, _ := scr.Find("╭")
	closeX, _, _ := scr.Find("╮")
	if closeX-open+1 != 74 {
		t.Fatalf("the palette is 74 columns wide on a big screen, got %d", closeX-open+1)
	}
	tm.Type("zen")
	tm.WaitFor("View: Zen Mode")
	for _, size := range resizeLadder {
		if size.tooSmall() {
			resizeTo(tm, size, "too small message", tooSmallShown(size))
			continue
		}
		scr := resizeFresh(tm, size, "palette", func(s *rig.Screen) bool {
			return boxOnScreen(s) && strings.Contains(s.Text(), "zen")
		})
		left, _, _ := scr.Find("╭")
		right, _, _ := scr.Find("╮")
		if left < 0 || right >= size.cols || right-left+1 > 74 {
			t.Fatalf("the palette must shrink into the screen at %s: columns %d-%d", size, left, right)
		}
		if size.cols >= 30 && size.rows >= 8 && !scr.Contains("View: Zen Mode") {
			t.Fatalf("the filtered result stays visible at %s:\n%s", size, scr.Text())
		}
		if scr.Cursor.X <= left || scr.Cursor.X >= right {
			t.Fatalf("the input cursor stays inside the palette at %s: cursor %v box %d-%d", size, scr.Cursor, left, right)
		}
	}
	tm.Press("enter")
	paletteClosed(tm)
	tm.ExpectNoText("Selection")
	tm.Press("f11")
	tm.ExpectText("Selection")
}

func TestResizeWithConfirmDialogOpen(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, config: autosaveOff})
	tm.WaitFor("# Long file")
	tm.Type("x")
	chromeStatusHas(tm, "Long.md ●")
	tm.Press("ctrl+w")
	tm.WaitFor("Unsaved changes")
	for _, size := range resizeLadder {
		if size.tooSmall() {
			resizeTo(tm, size, "too small message", tooSmallShown(size))
			continue
		}
		scr := resizeFresh(tm, size, "confirm dialog", boxOnScreen)
		if size.cols >= 44 && size.rows >= 10 && (!scr.Contains("Unsaved changes") || !scr.Contains("Cancel")) {
			t.Fatalf("the confirm dialog stays usable at %s:\n%s", size, scr.Text())
		}
	}
	tm.Press("esc")
	tm.ExpectNoText("Unsaved changes")
	chromeStatusHas(tm, "Long.md ●")
}

func TestResizeZenModeCentresTheEditor(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, cols: 140, rows: 30})
	scr := tm.WaitFor("# Long file")
	normalX, normalY, _ := scr.Find("# Long file")
	tm.Press("f11")
	scr = tm.WaitForFunc("zen mode hides the chrome", func(s *rig.Screen) bool {
		return !strings.Contains(s.Text(), "Selection") && !strings.Contains(s.Text(), "Ln 1, Col 1") && !strings.Contains(s.Text(), "▤ Files")
	})
	x, y, _ := scr.Find("# Long file")
	if y != 0 {
		t.Fatalf("zen mode uses the whole height, the first line is on row %d (was %d)", y, normalY)
	}
	gutter := x - (140-105)/2
	if gutter < 2 || gutter > 8 {
		t.Fatalf("on a 140 column screen the 105 column editor (three quarters) is centred: text starts at %d", x)
	}
	tm.SnapshotPNG("zen")
	if strings.TrimSpace(scr.Line(29)) == "" || strings.Contains(scr.Line(29), "Ln ") {
		t.Fatalf("the last row belongs to the editor in zen mode: %q", scr.Line(29))
	}
	tm.Type("zen ")
	tm.ExpectText("zen # Long file")
	for _, size := range []termSize{{88, 30}, {80, 24}, {44, 12}, {24, 6}} {
		scr = resizeFresh(tm, size, "zen editor", func(s *rig.Screen) bool {
			return strings.Contains(s.Line(0), "zen # Long") && !strings.Contains(s.Text(), "File ")
		})
		if x, _, _ := scr.Find("zen # Long"); x > 8 {
			t.Fatalf("up to 88 columns the zen editor spans the whole width, text starts at %d on %s", x, size)
		}
	}
	resizeTo(tm, termSize{20, 5}, "too small", tooSmallShown(termSize{20, 5}))
	resizeFresh(tm, termSize{140, 30}, "zen editor", func(s *rig.Screen) bool { return strings.Contains(s.Line(0), "zen # Long") })
	tm.Press("f1")
	paletteOpen(tm)
	tm.Press("esc")
	paletteClosed(tm)
	tm.Press("f11")
	scr = tm.WaitFor("Selection")
	x, y, _ = scr.Find("zen # Long file")
	if x != normalX || y != normalY {
		t.Fatalf("leaving zen mode restores the layout: text at (%d,%d), was (%d,%d)", x, y, normalX, normalY)
	}
	chromeStatusHas(tm, "Ln 1, Col 5")
	tm.Press("alt+enter")
	tm.ExpectNoText("Selection")
	tm.Press("alt+enter")
	tm.ExpectText("Selection")
}

func TestResizeStartsTinyAndGrows(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, cols: 20, rows: 5})
	tm.WaitForFunc("too small from the start", tooSmallShown(termSize{20, 5}))
	for _, size := range []termSize{{24, 6}, {40, 10}, {64, 16}, {120, 36}} {
		resizeTo(tm, size, "chrome", chromeIntact(size, "# Long file"))
	}
	resizeTo(tm, termSize{10, 2}, "too small again", tooSmallShown(termSize{10, 2}))
	tm.Type("ignored")
	tm.Press("f10", "enter")
	tm.Press("ctrl+q")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("ctrl+q quits even when the terminal is too small, exit code %d", code)
	}
}
