package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func TestKeysUserOverridesReplaceDefaults(t *testing.T) {
	t.Parallel()
	dir := statusVault(t, map[string]string{"keys.md": "body\n"})
	tm := start(t, launch{dir: dir, args: []string{"keys.md"}, keyboard: rig.KeyboardLegacy, config: strings.Join([]string{
		`[keybindings]`,
		`"file.save" = ["ctrl+t"]`,
		`"file.new" = []`,
		`"view.zen" = ["Control+Y", "f11"]`,
		``,
	}, "\n")})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Type("a")
	chromeStatusHas(tm, "keys.md ●")
	tm.Press("ctrl+s")
	tm.Type("b")
	scr := chromeStatusHas(tm, "Ln 1, Col 3")
	if !strings.Contains(statusLine(scr), "●") || strings.Contains(statusLine(scr), "Saved") {
		t.Fatalf("ctrl+s is unbound by the override, the document must stay modified: %q", statusLine(scr))
	}
	if got := readFile(t, filepath.Join(dir, "keys.md")); got != "body\n" {
		t.Fatalf("ctrl+s must not save any more, file is %q", got)
	}
	tm.Press("ctrl+t")
	tm.ExpectText("Saved keys.md")
	if got := readFile(t, filepath.Join(dir, "keys.md")); got != "abbody\n" {
		t.Fatalf("ctrl+t saves, file is %q", got)
	}
	tm.Press("ctrl+n")
	tm.Type("c")
	scr = chromeStatusHas(tm, "Ln 1, Col 4")
	if strings.Contains(scr.Line(1), "Untitled") {
		t.Fatalf("an empty binding list unbinds ctrl+n: %q", scr.Line(1))
	}
	tm.Press("alt+f")
	file := menuShortcuts(t, menuTitleOpen(t, tm, "File"))
	if file["Save"] != "Ctrl+T" {
		t.Fatalf("the File menu shows the overridden key, got %q in %v", file["Save"], file)
	}
	if key := menuSubmenuShortcuts(t, tm, "New")["Note"]; key != "" {
		t.Fatalf("an unbound command shows no shortcut, got %q", key)
	}
	tm.Press("esc")
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("ctrl+y")
	tm.ExpectNoText("Selection")
	tm.Press("f11")
	tm.ExpectText("Selection")
	tm.Press("alt+enter")
	tm.Type("d")
	scr = chromeStatusHas(tm, "Ln 1, Col 5")
	if !scr.Contains("Selection") {
		t.Fatalf("alt+enter is no longer bound to zen mode after the override:\n%s", scr.Text())
	}
}

func TestKeysChordShadowsItsPrefixAndResolves(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, keyboard: rig.KeyboardLegacy, config: "[keybindings]\n\"view.toggle-wrap\" = [\"ctrl+k w\"]\n"})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("ctrl+k")
	scr := chromeStatusHas(tm, "Ctrl+K …")
	if scr.Contains("Command Palette") {
		t.Fatalf("ctrl+k starts the chord, it must not open the palette:\n%s", scr.Text())
	}
	accent := chromeBg(chromeDark, theme.StatusAccent)
	if c := scr.Cell(1, chromeLastRow(tm)); c.Bg != accent || c.Content != "C" {
		t.Fatalf("pending keys show at the left of the status bar in the accent colour: %s", c)
	}
	tm.Type("w")
	chromeStatusLacks(tm, "Ctrl+K")
	chromeWaitConfig(t, tm, "soft_wrap = false")
	scr = tm.Screen()
	if scr.Contains("w# Long file") {
		t.Fatalf("the chord's second key is not typed into the document")
	}
	tm.Press("ctrl+k")
	chromeStatusHas(tm, "Ctrl+K …")
	tm.Type("x")
	chromeStatusLacks(tm, "Ctrl+K")
	tm.Type("y")
	tm.ExpectText("y# Long file")
	if strings.Contains(tm.Screen().Text(), "xy#") {
		t.Fatalf("an unknown second key cancels the chord and is swallowed")
	}
	tm.Press("ctrl+k")
	chromeStatusHas(tm, "Ctrl+K …")
	tm.Press("esc")
	chromeStatusLacks(tm, "Ctrl+K")

	tm.Press("alt+v")
	view := menuShortcuts(t, menuTitleOpen(t, tm, "View"))
	if view["Word Wrap"] != "Ctrl+K W" || view["Command Palette…"] != "F1" {
		t.Fatalf("the menu shows the chord and a palette key that still works: %v", view)
	}
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("f1")
	paletteOpen(tm)
	tm.Press("esc")
	paletteClosed(tm)
}

func TestKeysPendingChordTimesOut(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, config: "[keybindings]\n\"view.toggle-wrap\" = [\"ctrl+k w\"]\n"})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("ctrl+k")
	chromeStatusHas(tm, "Ctrl+K …")
	began := time.Now()
	tm.WaitForFunc("the pending chord times out", func(s *rig.Screen) bool {
		return !strings.Contains(statusLine(s), "Ctrl+K")
	}, 10*time.Second)
	if elapsed := time.Since(began); elapsed < 2*time.Second {
		t.Fatalf("the chord must wait a few seconds for its second key, it gave up after %s", elapsed)
	}
	tm.Type("w")
	tm.ExpectText("w# Long file")
	if strings.Contains(chromeConfig(t, tm), "soft_wrap = false") {
		t.Fatalf("after the timeout w is plain text, word wrap must not toggle")
	}
}

func TestKeysEscClosesTheTopmostThingFirst(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, config: autosaveOff})
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("shift+right", "shift+right", "shift+right")
	chromeStatusHas(tm, "3 selected")
	tm.Press("alt+v")
	menuTitleOpen(t, tm, "View")
	menuGoTo(t, tm, "Appearance")
	tm.Press("right")
	tm.WaitFor("Icon Set…")
	tm.Press("esc")
	tm.ExpectNoText("Icon Set…")
	menuTitleOpen(t, tm, "View")
	tm.Press("esc")
	menuClosed(tm)
	chromeStatusHas(tm, "3 selected")

	tm.RightClick(80, 20)
	tm.WaitFor("Select All")
	tm.Press("esc")
	tm.ExpectNoText("Select All")

	tm.Press("home", "shift+right", "shift+right")
	chromeStatusHas(tm, "2 selected")
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("go to line")
	pickerRowSelected(tm, "Go: Go to Line…")
	tm.Press("enter")
	tm.WaitFor("Line 1–")
	tm.Type("77")
	tm.Press("esc")
	tm.ExpectNoText("Line 1–")
	chromeStatusHas(tm, "2 selected")
	tm.Press("f1")
	paletteOpen(tm)
	tm.Press("esc")
	paletteClosed(tm)
	chromeStatusHas(tm, "2 selected")

	tm.Type("Q")
	chromeStatusHas(tm, "Long.md ●")
	tm.Press("shift+left")
	chromeStatusHas(tm, "1 selected")
	tm.Press("ctrl+w")
	tm.WaitFor("Unsaved changes")
	tm.Press("esc")
	tm.ExpectNoText("Unsaved changes")
	chromeStatusHas(tm, "1 selected")
	tm.Press("esc")
	chromeStatusLacks(tm, "selected")
	chromeStatusHas(tm, "Long.md ●")
	tm.Press("esc")
	tm.Type("z")
	tm.ExpectText("zQ")
}

func TestKeysMouseReportingFollowsTheSetting(t *testing.T) {
	t.Parallel()
	on := start(t, launch{args: []string{"Long.md"}})
	on.WaitFor("# Long file")
	on.WaitForFunc("mouse reporting is on by default", func(s *rig.Screen) bool { return s.Mouse == rig.MouseAllMotion && s.MouseSGR })

	off := start(t, launch{args: []string{"Long.md"}, config: "[editor]\nmouse = false\n"})
	scr := off.WaitFor("# Long file")
	chromeStatusHas(off, "Ln 1, Col 1")
	if scr = off.Screen(); scr.Mouse != rig.MouseOff {
		t.Fatalf("[editor] mouse = false must leave mouse reporting off, mode is %s", scr.Mouse)
	}
	off.Press("f10")
	menuTitleOpen(t, off, "File")
	off.Press("esc")
	menuClosed(off)
	off.Press("down", "down")
	scr = chromeStatusHas(off, "Ln 3, Col 1")
	if scr.Mouse != rig.MouseOff {
		t.Fatalf("mouse reporting stays off, mode is %s", scr.Mouse)
	}
}

func toastBox(t testing.TB, s *rig.Screen, text string, bg rig.Color) (left, top, right, bottom int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("no toast with %q:\n%s", text, s.Text())
	}
	cols, rows := s.Size()
	left, right, top, bottom = x, x, y, y
	for left > 0 && s.Cell(left-1, y).Bg == bg {
		left--
	}
	for right < cols-1 && s.Cell(right+1, y).Bg == bg {
		right++
	}
	for top > 0 && s.Cell(left, top-1).Bg == bg {
		top--
	}
	for bottom < rows-1 && s.Cell(left, bottom+1).Bg == bg {
		bottom++
	}
	return left, top, right, bottom
}

const failedSave = "Could not save doc.md"

func startWithUnsavableFile(t testing.TB, l launch) *rig.Term {
	t.Helper()
	dir := statusVault(t, map[string]string{"sub/doc.md": "text\n"})
	l.dir, l.args = dir, []string{"README.md", "sub/doc.md"}
	l.config += autosaveOff
	tm := start(t, l)
	chromeStatusHas(tm, "sub/doc.md")
	chromeStatusHas(tm, "Ln 1, Col 1")
	if err := os.RemoveAll(filepath.Join(dir, "sub")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(dir, "sub"), "now a file, so nothing can be saved below it")
	return tm
}

func failedSaveToast(tm *rig.Term) *rig.Screen {
	tm.Type("x")
	tm.Press("ctrl+s")
	return tm.WaitFor(failedSave)
}

func TestKeysErrorToastShowsAtBottomRightAndExpires(t *testing.T) {
	t.Parallel()
	tm := startWithUnsavableFile(t, launch{})
	began := time.Now()
	scr := failedSaveToast(tm)
	style := theme.NewRegistry().GetOrDefault(chromeDark).Style(theme.ToastError)
	fg, bg := chromeColor(style.FG), chromeColor(style.BG)
	left, top, right, bottom := toastBox(t, scr, failedSave, bg)
	tm.SnapshotPNG("error-toast")
	cols, rows := scr.Size()
	if right != cols-2 || bottom != rows-3 || left < cols/2 || top < rows/2 {
		t.Fatalf("the toast sits at the bottom right above the status bar with a one-cell margin: box (%d,%d)-(%d,%d) on %dx%d", left, top, right, bottom, cols, rows)
	}
	if c := scr.Cell(left+1, top); c.Content != "✖" || c.Fg != fg || c.Bg != bg {
		t.Fatalf("an error toast starts with the error icon in the toast.error colours: %s", c)
	}
	if !strings.Contains(scr.Line(rows-1), "Ln 1, Col 2") {
		t.Fatalf("the toast must not cover the status bar: %q", scr.Line(rows-1))
	}
	tm.Type("still typing")
	tm.ExpectText("xstill typingtext")
	tm.WaitGone(failedSave, 15*time.Second)
	if elapsed := time.Since(began); elapsed < 5*time.Second {
		t.Fatalf("an error toast stays long enough to read, it vanished after %s", elapsed)
	}
	scr = tm.Screen()
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if scr.Cell(x, y).Bg == bg {
				t.Fatalf("toast colours left behind at (%d,%d)", x, y)
			}
		}
	}
}

func TestKeysToastClickDismissesIt(t *testing.T) {
	t.Parallel()
	tm := startWithUnsavableFile(t, launch{})
	scr := failedSaveToast(tm)
	x, y, _ := scr.Find(failedSave)
	tm.Click(x, y)
	tm.WaitGone(failedSave, 3*time.Second)
	chromeStatusHas(tm, "Ln 1, Col 2")
}

func TestKeysToastSlidesInAndOutWithMotion(t *testing.T) {
	t.Parallel()
	tm := startWithUnsavableFile(t, launch{motion: true})
	failedSaveToast(tm)
	bg := chromeBg(chromeDark, theme.ToastError)
	scr := tm.WaitForFunc("the toast has slid fully into view", func(s *rig.Screen) bool {
		cols, rows := s.Size()
		x, y, ok := s.Find(failedSave)
		return ok && y <= rows-3 && s.Cell(x, y).Bg == bg && s.Cell(cols-2, y).Bg == bg && s.Cell(cols-1, y).Bg != bg
	})
	_, _, right, bottom := toastBox(t, scr, failedSave, bg)
	cols, rows := scr.Size()
	if right != cols-2 || bottom != rows-3 {
		t.Fatalf("after the slide the toast rests at the bottom right: right %d bottom %d on %dx%d", right, bottom, cols, rows)
	}
	tm.Press("f1")
	paletteOpen(tm)
	tm.Press("esc")
	paletteClosed(tm)
	tm.WaitGone(failedSave, 15*time.Second)
	tm.WaitForFunc("no toast cells remain after the slide out", func(s *rig.Screen) bool {
		for y := 0; y < rows; y++ {
			for x := 0; x < cols; x++ {
				if s.Cell(x, y).Bg == bg {
					return false
				}
			}
		}
		return true
	})
	tm.Type("after toast")
	tm.ExpectText("xafter toasttext")
}

func noUnicodeIcons(t testing.TB, s *rig.Screen, what string) {
	t.Helper()
	cols, rows := s.Size()
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			for _, r := range s.Cell(x, y).Content {
				if r > unicode.MaxASCII {
					t.Fatalf("%s: non-ASCII cell %q at (%d,%d) with MDO_ICONS=ascii:\n%s", what, s.Cell(x, y).Content, x, y, s.Text())
				}
			}
		}
	}
}

func TestKeysAsciiIconSetHasNoUnicodeIcons(t *testing.T) {
	t.Parallel()
	tm := startWithUnsavableFile(t, launch{env: []string{"MDO_ICONS=ascii"}})
	tm.Type("x")
	scr := chromeStatusHas(tm, "sub/doc.md *")
	noUnicodeIcons(t, scr, "editor")
	if !strings.Contains(scr.Line(1), "# README.md x") || !strings.Contains(scr.Line(1), "# doc.md *") {
		t.Fatalf("tabs use ASCII file, close and modified marks: %q", scr.Line(1))
	}
	for _, want := range []string{"= Files", "+ assets", "# Roadmap.md", "& Rainbow Dark"} {
		if !scr.Contains(want) {
			t.Fatalf("expected %q with the ASCII icon set:\n%s", want, scr.Text())
		}
	}
	tm.ClickText("+ projects")
	scr = tm.WaitFor("- projects")
	noUnicodeIcons(t, scr, "expanded folder")
	tm.Press("alt+v")
	scr = menuTitleOpen(t, tm, "View")
	noUnicodeIcons(t, scr, "view menu")
	if !scr.Contains("| x Sidebar") || !scr.Contains("Appearance") || !scr.Contains(" > |") || !scr.Contains("+---") {
		t.Fatalf("menus use x for checks, > for submenus and ASCII borders:\n%s", scr.Text())
	}
	tm.Press("esc")
	menuClosed(tm)
	tm.Press("f1")
	scr = paletteOpen(tm)
	noUnicodeIcons(t, scr, "palette")
	if !scr.Contains("? Type a command") {
		t.Fatalf("the palette prompt uses an ASCII search mark:\n%s", scr.Text())
	}
	tm.Press("esc")
	paletteClosed(tm)
	tm.Press("ctrl+s")
	scr = tm.WaitFor(failedSave)
	noUnicodeIcons(t, scr, "toast")
	if !scr.Contains("X " + failedSave) {
		t.Fatalf("the error toast uses an ASCII icon:\n%s", scr.Text())
	}
	tm.Press("ctrl+o")
	scr = tm.WaitFor("Open File")
	noUnicodeIcons(t, scr, "prompt")
	tm.Type("Long.md")
	tm.Press("enter")
	scr = chromeStatusHas(tm, "Long.md  ")
	noUnicodeIcons(t, scr, "long document with a scrollbar")
	cols, _ := scr.Size()
	if thumb := scr.Cell(cols-1, 2); thumb.Content != "#" {
		t.Fatalf("the scrollbar thumb is drawn in ASCII: %s", thumb)
	}
	if !strings.HasSuffix(scr.Line(0), " |||||| MDO") {
		t.Fatalf("the logo stripes are drawn in ASCII: %q", scr.Line(0))
	}
	tm.Press("alt+p")
	scr = tm.WaitFor("Problems")
	noUnicodeIcons(t, scr, "bottom dock")
	tm.Press("alt+p")
	tm.Press("ctrl+end")
	tm.Type("[[Road")
	scr = tm.WaitForFunc("completion popup", func(s *rig.Screen) bool { return len(s.FindAll("Roadmap")) >= 2 })
	noUnicodeIcons(t, scr, "completion popup")
	tm.Press("esc")
	tm.Press("ctrl+w")
	scr = tm.WaitFor("Don't Save")
	noUnicodeIcons(t, scr, "dialog")
	if !scr.Contains("+-") || !scr.Contains("-+") {
		t.Fatalf("dialog borders are drawn in ASCII:\n%s", scr.Text())
	}
	tm.Press("esc")
	tm.ExpectNoText("Don't Save")
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type("line")
	scr = tm.WaitFor("Go to Line...")
	noUnicodeIcons(t, scr, "palette results")
	tm.Press("esc")
	paletteClosed(tm)
	tm.Resize(30, 5)
	scr = tm.WaitFor("needs 24x6")
	noUnicodeIcons(t, scr, "too small")
}

func TestKeysNerdIconSetKeepsTheLayoutAligned(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md", "Long.md"}, config: "icons = \"nerd\"\n"})
	scr := chromeStatusHas(tm, "Ln 1, Col 1")
	if scr.Contains("▪") || scr.Contains("▸") || scr.Contains("◐") {
		t.Fatalf("the nerd icon set replaces the unicode icons:\n%s", scr.Text())
	}
	cols, rows := scr.Size()
	divider := -1
	for y := 2; y < rows-1; y++ {
		x := -1
		for i := 0; i < cols; i++ {
			if scr.Cell(i, y).Content == "│" {
				x = i
				break
			}
		}
		if divider >= 0 && x != divider {
			t.Fatalf("the sidebar divider must be one straight column, row %d has it at %d, others at %d:\n%s", y, x, divider, scr.Text())
		}
		divider = x
	}
	if divider != 27 {
		t.Fatalf("the sidebar is 28 cells wide with its divider at column 27, got %d", divider)
	}
	if last := scr.Cell(cols-2, rows-1); last.Content != "1" {
		t.Fatalf("the status bar still ends flush right: %q", scr.Line(rows-1))
	}
	x, y, ok := scr.Find("Long.md")
	if !ok || y != 1 || scr.Cell(x-1, 1).Content != " " || scr.Cell(x-2, 1).Width != 1 {
		t.Fatalf("a nerd tab icon takes one cell followed by a space: %q", scr.Line(1))
	}
	tm.Press("alt+v")
	scr = menuTitleOpen(t, tm, "View")
	left, top, right, bottom := menuBox(t, scr)
	for y := top + 1; y < bottom; y++ {
		if scr.Cell(left, y).Content != "│" || scr.Cell(right, y).Content != "│" {
			t.Fatalf("menu row %d is misaligned with nerd icons:\n%s", y, scr.Text())
		}
	}
	x, y, _ = scr.Find("Sidebar")
	if check := scr.Cell(x-2, y); check.Content == " " || check.Content == checkGlyph || check.Width != 1 {
		t.Fatalf("the check mark is a one-cell nerd glyph: %s", check)
	}
}
