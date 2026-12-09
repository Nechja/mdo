package e2e

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
)

const (
	pluginBinary  = "./e2e/cmd/mdo-testplugin"
	decoratedNote = "# Decorations\n\nThis is teh first line with teh typo.\nA TODO item and total = sum(1, 2)\nThis line is FIXME broken\n%% whole line highlight\nIt is very very good.\n\n## Second Heading\n\n- item one\n"
)

func pluginVault(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := sampleVault(t)
	for name, content := range files {
		writeFile(t, filepath.Join(dir, name), content)
	}
	return dir
}

var officePlugins = []string{
	"find", "mdedit", "outline", "links", "spell", "grammar", "mathlines", "deck", "pixels", "diagrams", "themestudio", "settingsui", "export",
}

func withoutOfficePlugins(config string) string {
	for _, id := range officePlugins {
		if !strings.Contains(config, "[plugins."+id+"]") {
			config += "\n[plugins." + id + "]\nenabled = false\n"
		}
	}
	return config
}

func startPlugin(t testing.TB, l launch) *rig.Term {
	t.Helper()
	l.cmd = pluginBinary
	l.config = withoutOfficePlugins(l.config)
	return start(t, l)
}

func pluginDecorated(t testing.TB, l launch) *rig.Term {
	t.Helper()
	l.dir = pluginVault(t, map[string]string{"Deco.md": decoratedNote})
	l.args = []string{"Deco.md"}
	tm := startPlugin(t, l)
	tm.WaitFor("# Decorations")
	return tm
}

func pluginRun(tm *rig.Term, id string) {
	tm.Press("f9")
	tm.WaitFor("Command id")
	tm.Type(id)
	tm.Press("enter")
	tm.WaitGone("Command id")
}

func pluginEvents(tm *rig.Term) {
	tm.Press("f2")
	tm.WaitFor("Events")
}

func pluginColor(c theme.Color) rig.Color {
	r, g, b := c.RGB8()
	return rig.RGB(r, g, b)
}

func pluginTheme() *theme.Theme { return theme.NewRegistry().GetOrDefault("rainbow-dark") }

func pluginFind(t testing.TB, s *rig.Screen, text string) (x, y int) {
	t.Helper()
	x, y, ok := s.Find(text)
	if !ok {
		t.Fatalf("%q is not on the screen:\n%s", text, s.Text())
	}
	return x, y
}

func pluginClickMenu(t testing.TB, tm *rig.Term, title string) {
	t.Helper()
	x := strings.Index(tm.Screen().Line(0), " "+title+" ")
	if x < 0 {
		t.Fatalf("menu %q is not in the menu bar %q", title, tm.Screen().Line(0))
	}
	tm.Click(len([]rune(tm.Screen().Line(0)[:x]))+2, 0)
}

func pluginLog(t testing.TB, tm *rig.Term) string {
	t.Helper()
	return readFile(t, filepath.Join(tm.ConfigDir(), "mdo.log"))
}

func pluginConfig(t testing.TB, tm *rig.Term) string {
	t.Helper()
	return readFile(t, filepath.Join(tm.ConfigDir(), "config.toml"))
}

func pluginWaitFile(t testing.TB, tm *rig.Term, path, want string) {
	t.Helper()
	tm.WaitForFunc("file "+filepath.Base(path)+" to contain "+want, func(*rig.Screen) bool {
		data, err := os.ReadFile(path)
		return err == nil && strings.Contains(string(data), want)
	})
}

func TestPluginCommandKeysScopesAndEnablement(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	tm.Press("f5")
	tm.WaitFor("global 1 editor 0")
	tm.Press("f6")
	tm.WaitFor("global 1 editor 1")

	tm.Press("f3")
	tm.Press("ctrl+shift+right")
	tm.WaitFor("1 selected")
	tm.Press("ctrl+shift+right")
	tm.WaitFor("13 selected")
	tm.Press("f3")
	tm.WaitFor("# DECORATIONS")

	tm.Press("ctrl+e")
	tm.Press("f6", "f5")
	tm.WaitFor("global 2 editor 1")
	tm.Press("esc")

	tm.Press("ctrl+t")
	tm.WaitFor("Ctrl+T …")
	tm.Press("ctrl+g")
	pluginEvents(tm)
	tm.WaitFor("chord command ran")

	pluginRun(tm, "testplugin.describe-commands")
	tm.WaitFor(`commands>100=true undo="Undo" save=Ctrl+S upper-enabled=false`)
	pluginRun(tm, "testplugin.hidden")
	tm.WaitFor("hidden command ran")

	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("Hidden From")
	tm.WaitFor("Hidden From")
	tm.ExpectNoText("Hidden From the Palette")
	tm.Press("ctrl+a")
	tm.Type("Count Globally")
	s := tm.WaitFor("Test: Count Globally")
	_, y := pluginFind(t, s, "Test: Count Globally")
	if !strings.Contains(s.Line(y), "F5") {
		t.Fatalf("the palette row does not show the F5 binding: %q", s.Line(y))
	}
	tm.Press("enter")
	tm.WaitFor("global 3 editor 1")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Deco.md")
	quit(t, tm)
}

func TestPluginRunnerPromptValidatesAndCompletes(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	tm.Press("f9")
	tm.WaitFor("Command id")
	tm.Type("testplugin.nope")
	tm.WaitFor("Unknown command testplugin.nope")
	tm.Press("enter")
	tm.WaitFor("Unknown command testplugin.nope")
	tm.Press("ctrl+a")
	tm.Type("testplugin.global-c")
	tm.Press("tab")
	tm.WaitFor("testplugin.global-count")
	tm.Press("enter")
	tm.WaitFor("global 1 editor 0")
	tm.ExpectNoText("Command id")
	tm.Press("f9")
	tm.WaitFor("Command id")
	tm.Press("esc")
	tm.WaitGone("Command id")
	pluginEvents(tm)
	tm.WaitFor("prompt cancelled")
}

func TestPluginMenusGroupsSubmenusAndChecks(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{cols: 170})
	tm.Press("alt+p")
	tm.WaitFor("Crash in a Menu Action")
	tm.Press("esc")
	tm.WaitGone("Crash in a Menu Action")

	pluginClickMenu(t, tm, "Tools")
	s := tm.WaitFor("Open Settings File")
	_, statistics := pluginFind(t, s, "Document Statistics")
	_, count := pluginFind(t, s, "Count Globally")
	_, upper := pluginFind(t, s, "Upper-case Selection")
	_, settings := pluginFind(t, s, "Open Settings File")
	if !(statistics < count && count < upper && upper < settings) {
		t.Fatalf("Tools menu groups are out of order: statistics=%d count=%d upper=%d settings=%d\n%s", statistics, count, upper, settings, s.Text())
	}
	if !strings.Contains(s.Line(count), "F5") {
		t.Fatalf("the menu row does not show F5: %q", s.Line(count))
	}
	if strings.Contains(s.Line(count-1), "Count") || !strings.Contains(s.Line(count-1), "─") {
		t.Fatalf("no separator between group 50 and group 60: %q", s.Line(count-1))
	}
	disabled := pluginColor(pluginTheme().Style(theme.MenuItemDisabled).FG)
	tm.ExpectStyleAt("Upper-case Selection", func(c rig.Cell) bool { return c.Fg == disabled })
	tm.Press("esc")

	pluginClickMenu(t, tm, "Test")
	s = tm.WaitFor("Size: large")
	tm.SnapshotPNG("menu-test")
	glyphs := icons.New(icons.KindUnicode)
	radio, check := glyphs.Glyph(icons.Radio), glyphs.Glyph(icons.Check)
	lineOf := func(s *rig.Screen, text string) string {
		_, y := pluginFind(t, s, text)
		return s.Line(y)
	}
	if !strings.Contains(lineOf(s, "Size: small"), radio) || strings.Contains(lineOf(s, "Size: large"), radio) {
		t.Fatalf("radio mark is not on Size: small:\n%s", s.Text())
	}
	if strings.Contains(lineOf(s, "Flag"), check) || strings.Contains(lineOf(s, "Loud"), check) {
		t.Fatalf("unchecked items show a check:\n%s", s.Text())
	}
	if !strings.Contains(lineOf(s, "Custom Shortcut Label"), "Shift+Click") {
		t.Fatalf("custom shortcut label missing:\n%s", s.Text())
	}
	tm.ExpectStyleAt("Never Enabled", func(c rig.Cell) bool { return c.Fg == disabled })
	tm.ClickText("Never Enabled")
	tm.ClickText("Size: large")
	tm.WaitGone("Size: large")

	pluginClickMenu(t, tm, "Test")
	s = tm.WaitFor("Size: large")
	if strings.Contains(lineOf(s, "Size: small"), radio) || !strings.Contains(lineOf(s, "Size: large"), radio) {
		t.Fatalf("radio mark did not move to Size: large:\n%s", s.Text())
	}
	tm.ClickText("Flag")
	tm.WaitFor("flag on")
	pluginClickMenu(t, tm, "Test")
	tm.WaitFor("Size: large")
	tm.ClickText("Loud")
	tm.WaitGone("Size: large")
	pluginClickMenu(t, tm, "Test")
	s = tm.WaitFor("Size: large")
	if !strings.Contains(lineOf(s, "Flag"), check) || !strings.Contains(lineOf(s, "Loud"), check) {
		t.Fatalf("checked items do not show a check:\n%s", s.Text())
	}

	tm.ClickText("Dialogs")
	tm.WaitFor("Ask a Question")
	tm.WaitFor("Show Every Toast Level")
	tm.ClickText("Ask a Question")
	tm.WaitFor("Is the plugin API complete?")
	tm.Press("esc")
	tm.WaitGone("Is the plugin API complete?")

	pluginRun(tm, "testplugin.open-roadmap")
	tm.WaitFor("# Roadmap")
	pluginClickMenu(t, tm, "Test")
	tm.WaitFor("Open Documents")
	tm.ClickText("Open Documents")
	s = tm.WaitForFunc("the dynamic submenu to list both documents", func(s *rig.Screen) bool {
		return len(s.FindAll("Deco.md")) == 3 && len(s.FindAll("Roadmap.md")) == 4
	})
	item := rig.Pos{}
	for _, p := range s.FindAll("Deco.md") {
		if p.X > item.X {
			item = p
		}
	}
	tm.SnapshotPNG("menu-dynamic")
	tm.Click(item.X+1, item.Y)
	tm.WaitFor("# Decorations")

	pluginEvents(tm)
	tm.WaitFor("activated Deco.md")
	tm.ExpectNoText("disabled item ran")

	pluginClickMenu(t, tm, "View")
	s = tm.WaitFor("Inspector Panel")
	if !strings.Contains(lineOf(s, "Events Panel"), check) || strings.Contains(lineOf(s, "Inspector Panel"), check) {
		t.Fatalf("View menu does not reflect the panel visibility:\n%s", s.Text())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestPluginContextMenusForEditorTabAndSidebar(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginEvents(tm)
	x, y := pluginFind(t, tm.Screen(), "teh typo")
	tm.RightClick(x+1, y)
	tm.WaitFor("Replace with “the”")
	tm.WaitFor("Log Position 3:30")
	tm.WaitFor("Select All")
	tm.ClickText("Log Position 3:30")
	tm.WaitFor("context at 3:30")
	tm.WaitGone("Log Position")

	x, y = pluginFind(t, tm.Screen(), "first line")
	tm.RightClick(x, y)
	tm.WaitFor("Log Position 3:13")
	tm.ExpectNoText("Replace with")
	tm.Press("esc")
	tm.WaitGone("Log Position")

	x, y = pluginFind(t, tm.Screen(), "teh typo")
	tm.RightClick(x+1, y)
	tm.WaitFor("Replace with “the”")
	tm.ClickText("Replace with “the”")
	tm.WaitFor("with the typo.")

	tm.Press("ctrl+home", "down", "down", "ctrl+right", "ctrl+right", "right", "right")
	tm.WaitFor("Ln 3, Col 10")
	tm.Press("shift+f10")
	tm.WaitFor("Replace with “the”")
	tm.Press("esc")
	tm.WaitGone("Replace with")
	pluginRun(tm, "testplugin.context-at-cursor")
	tm.WaitFor("Log Position 3:10")
	tm.WaitFor("Replace with “the”")
	tm.Press("esc")
	tm.WaitGone("Replace with")

	x, _ = pluginFind(t, tm.Screen(), "Deco.md")
	tm.RightClick(x, 1)
	tm.WaitFor("Log Tab Deco.md")
	tm.WaitFor("Close Other Tabs")
	tm.ClickText("Log Tab Deco.md")
	tm.WaitFor("tab menu Deco.md")

	x, y = pluginFind(t, tm.Screen(), "projects")
	tm.RightClick(x+1, y)
	tm.WaitFor("Log Sidebar Entry")
	tm.ClickText("Log Sidebar Entry")
	tm.WaitFor("sidebar menu folder projects")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Deco.md")
	if got := readFile(t, filepath.Join(tm.Dir(), "Deco.md")); !strings.Contains(got, "This is teh first line with the typo.\n") {
		t.Fatalf("the context menu fix was not saved:\n%s", got)
	}
	quit(t, tm)
}

const (
	pluginTextX     = 33
	pluginFirstRow  = 2
	pluginIdleQuiet = 1500 * time.Millisecond
)

func pluginCells(t testing.TB, s *rig.Screen, text string, count int) []rig.Cell {
	t.Helper()
	x, y := pluginFind(t, s, text)
	cells := make([]rig.Cell, count)
	for i := range cells {
		cells[i] = s.Cell(x+i, y)
	}
	return cells
}

func pluginCounter(t testing.TB, s *rig.Screen, label string) int {
	t.Helper()
	_, rows := s.Size()
	match := regexp.MustCompile(regexp.QuoteMeta(label) + ` (\d+)`).FindStringSubmatch(s.Line(rows - 1))
	if match == nil {
		t.Fatalf("no %q counter in the status bar %q", label, s.Line(rows-1))
	}
	n, _ := strconv.Atoi(match[1])
	return n
}

func TestPluginDecorationsRenderWithThemeStyles(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	th := pluginTheme()
	s := tm.WaitFor("needs fixing")
	tm.SnapshotPNG("decorations")

	spelling := th.Style(theme.DiagSpelling)
	for i, c := range pluginCells(t, s, "teh first", 4) {
		squiggled := c.Underline == rig.UnderlineCurly && c.UnderlineColor == pluginColor(spelling.UnderlineColor)
		if squiggled != (i < 3) {
			t.Fatalf("cell %d of “teh first” has underline %v colour %v; want curly %v only under teh", i, c.Underline, c.UnderlineColor, pluginColor(spelling.UnderlineColor))
		}
	}
	for _, c := range pluginCells(t, s, "TODO", 4) {
		if c.Bg != rig.RGB(255, 200, 0) || c.Fg != rig.RGB(0, 0, 0) || !c.Bold {
			t.Fatalf("TODO cell is %v, want bold black on amber", c)
		}
	}
	muted := pluginColor(th.Style(theme.TextMuted).FG)
	for _, c := range pluginCells(t, s, "values: ", 7) {
		if c.Fg != muted {
			t.Fatalf("inline hint cell is %v, want the muted colour %v", c, muted)
		}
	}
	warning := th.Style(theme.DiagWarning)
	for _, c := range pluginCells(t, s, "needs fixing", 12) {
		if warning.FG.IsSet() && c.Fg != pluginColor(warning.FG) {
			t.Fatalf("annotation cell is %v, want fg %v", c, pluginColor(warning.FG))
		}
		if warning.UnderlineColor.IsSet() && c.Content != " " && c.UnderlineColor != pluginColor(warning.UnderlineColor) {
			t.Fatalf("annotation cell is %v, want underline colour %v", c, pluginColor(warning.UnderlineColor))
		}
	}
	_, fixmeRow := pluginFind(t, s, "FIXME")
	pluginGutterX := len([]rune(strings.SplitN(s.Line(fixmeRow), "!", 2)[0]))
	mark := s.Cell(pluginGutterX, fixmeRow)
	if mark.Content != "!" || mark.Fg != pluginColor(th.Style(theme.GutterWarning).FG) {
		t.Fatalf("gutter mark is %v, want ! in %v", mark, pluginColor(th.Style(theme.GutterWarning).FG))
	}
	if other := s.Cell(pluginGutterX, fixmeRow-1); other.Content == "!" {
		t.Fatalf("gutter mark leaked to another line")
	}
	whole := "%% whole line highlight"
	for i, c := range pluginCells(t, s, whole, len(whole)+1) {
		if highlighted := c.Bg == rig.RGB(40, 60, 120); highlighted != (i < len(whole)) {
			t.Fatalf("cell %d of the whole-line span has bg %v", i, c.Bg)
		}
	}

	tm.Press("down", "down", "down", "end")
	tm.WaitFor("Ln 4, Col 34")
	tm.ExpectCursorAt(pluginTextX+len("A TODO item and total = sum(1, 2)")+len("values: "), pluginFirstRow+3)
	tm.Press("left", "left", "left", "left", "left")
	tm.Type("X")
	s = tm.WaitFor("sum(values: X1, 2)")

	x, y := pluginFind(t, s, "teh first")
	tm.Click(x+3, y)
	tm.Press("backspace", "backspace")
	tm.Type("he")
	s = tm.WaitFor("This is the first line with teh typo.")
	if c := pluginCells(t, s, "the first", 3)[1]; c.Underline != rig.UnderlineNone {
		t.Fatalf("the corrected word is still underlined: %v", c)
	}
	if c := pluginCells(t, s, "teh typo", 3)[1]; c.Underline != rig.UnderlineCurly {
		t.Fatalf("the remaining misspelling lost its squiggle: %v", c)
	}
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Deco.md")
	saved := readFile(t, filepath.Join(tm.Dir(), "Deco.md"))
	if strings.Contains(saved, "values:") || strings.Contains(saved, "needs fixing") {
		t.Fatalf("virtual text leaked into the file:\n%s", saved)
	}
	if !strings.Contains(saved, "sum(X1, 2)") {
		t.Fatalf("typing next to inline text went to the wrong column:\n%s", saved)
	}
	quit(t, tm)
}

func TestPluginKeyInterceptorsRunByPriority(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginEvents(tm)
	tm.Press("ctrl+end", "up", "end")
	tm.WaitFor("Ln 11, Col 11")
	tm.Press("enter")
	tm.WaitFor("list continued")
	tm.WaitFor("Ln 12, Col 3")
	tm.Type("two")
	tm.Press("enter")
	tm.WaitFor("list continued ×2")
	tm.Press("enter")
	tm.WaitFor("list ended")
	tm.WaitFor("Ln 13, Col 1")
	tm.ExpectNoText("unhandled enter reached")
	tm.Type("plain")
	tm.Press("enter")
	tm.WaitFor("unhandled enter reached the low-priority interceptor")
	tm.WaitFor("Ln 14, Col 1")
	tm.Press("up", "up", "home", "right", "right", "right", "enter")
	tm.WaitFor("unhandled enter reached the low-priority interceptor ×2")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Deco.md")
	want := strings.TrimSuffix(decoratedNote, "\n") + "\n- t\nwo\nplain\n\n"
	if got := readFile(t, filepath.Join(tm.Dir(), "Deco.md")); got != want {
		t.Fatalf("file after list editing:\n%q\nwant\n%q", got, want)
	}
	quit(t, tm)
}

func pluginLastLine(tm *rig.Term) (x, y int) {
	s := tm.Screen()
	return s.Cursor.X, s.Cursor.Y
}

func TestPluginCompletionPopup(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	th := pluginTheme()
	pluginEvents(tm)
	tm.Press("ctrl+end")
	tm.WaitFor("Ln 12, Col 1")
	row := pluginFirstRow + 11
	tm.Type("see [[")
	s := tm.WaitFor("Slides")
	for _, note := range []string{"2026-12-01", "Budget", "Deco", "Long", "README", "Roadmap"} {
		pluginFind(t, s, note+" ")
	}
	if corner := s.Cell(pluginTextX+len("see [[")-1, row+1); corner.Content != "╭" {
		t.Fatalf("the popup is not anchored under the completion start: cell is %v\n%s", corner, s.Text())
	}
	tm.Type("ro")
	tm.WaitGone("Slides ")
	tm.WaitGone("README  ")
	s = tm.WaitFor("Roadmap  note")
	tm.SnapshotPNG("completion")
	match := pluginColor(th.Style(theme.PickerMatch).FG)
	for i, c := range pluginCells(t, s, "Roadmap  note", 7) {
		if (c.Fg == match) != (i < 2) {
			t.Fatalf("match highlight is wrong at cell %d of Roadmap: %v (match colour %v)", i, c, match)
		}
	}
	tm.Press("enter")
	tm.WaitFor("see [[Roadmap]]")
	tm.ExpectCursorAt(pluginTextX+len("see [[Roadmap]]"), row)
	tm.ExpectNoText("link completion cancelled")
	tm.ExpectNoText("unhandled enter reached")

	tm.Press("enter")
	tm.Type("[[b")
	tm.WaitFor("Budget  note")
	tm.Press("tab")
	tm.WaitFor("[[Budget]]")
	tm.ExpectCursorAt(pluginTextX+len("[[Budget]]"), row+1)

	tm.Press("enter")
	tm.Type("[[sl")
	tm.WaitFor("Slides  note")
	tm.Press("esc")
	tm.WaitGone("Slides  note")
	tm.WaitFor("link completion cancelled")
	tm.WaitFor("[[sl")

	tm.Press("enter")
	tm.Type("[[")
	tm.WaitFor("2026-12-01  note")
	tm.Press("backspace")
	tm.WaitGone("2026-12-01  note")
	tm.Type("[")
	tm.WaitFor("2026-12-01  note")
	tm.Press("down")
	selected := pluginColor(th.Style(theme.PickerItemSelected).BG)
	tm.ExpectStyleAt("Budget ", func(c rig.Cell) bool { return c.Bg == selected })
	tm.ClickText("Long ")
	tm.WaitFor("[[Long]]")
	tm.WaitGone("2026-12-01  note")

	tm.Press("enter")
	tm.Type("[[#")
	s = tm.WaitFor("Second Heading  heading")
	pluginFind(t, s, "Decorations ")
	tm.Type("sec")
	tm.WaitGone("Decorations    ")
	tm.Press("enter")
	tm.WaitFor("[[#Second Heading]]")

	tm.Press("enter")
	tm.Type("@")
	tm.WaitFor("Loading people…")
	tm.WaitFor("grace  person")
	tm.WaitFor("ada ")
	tm.WaitGone("Loading people…")
	tm.Type("gr")
	tm.WaitGone("alan ")
	tm.Press("enter")
	tm.WaitFor("@grace")
	tm.WaitFor(`mention grace accepted for query "gr"`)
	x, _ := pluginLastLine(tm)
	if want := pluginTextX + len("@grace "); x != want {
		t.Fatalf("cursor column after the custom accept is %d, want %d", x, want)
	}

	tm.Type("@")
	tm.WaitFor("ada ")
	tm.Press("enter")
	tm.WaitFor("@grace @ada")
	tm.ExpectCursorAt(pluginTextX+len("@grace @ada "), row+5)

	tm.Type("[[")
	tm.WaitFor("2026-12-01  note")
	tm.Press("left")
	tm.WaitGone("2026-12-01  note")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Deco.md")
	want := decoratedNote + "see [[Roadmap]]\n[[Budget]]\n[[sl\n[[Long]]\n[[#Second Heading]]\n@grace @ada [[\n"
	if got := readFile(t, filepath.Join(tm.Dir(), "Deco.md")); got != want {
		t.Fatalf("file after completions:\n%q\nwant\n%q", got[len(decoratedNote)-12:], want[len(decoratedNote)-12:])
	}
	quit(t, tm)
}

func TestPluginHoverByMouseAndKeyboard(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	th := pluginTheme()
	x, y := pluginFind(t, tm.Screen(), "teh first")
	tm.MouseMove(x+1, y)
	s := tm.WaitFor("Did you mean “the”?")
	tm.SnapshotPNG("hover")
	pluginFind(t, s, "Spelling")
	tooltip := pluginColor(th.Style(theme.Tooltip).BG)
	tm.ExpectStyleAt("Did you mean “the”?", func(c rig.Cell) bool { return c.Bg == tooltip })
	tm.MouseMove(x+60, y+12)
	tm.WaitGone("Did you mean “the”?")

	tm.Press("down", "down", "ctrl+right", "ctrl+right", "right", "right")
	tm.WaitFor("Ln 3, Col 10")
	tm.Press("alt+k")
	tm.WaitFor("Did you mean “the”?")
	tm.Press("right")
	tm.WaitGone("Did you mean “the”?")
	tm.Press("end", "alt+k")
	tm.WaitFor("Ln 3, Col 38")
	tm.ExpectNoText("Spelling")

	pluginRun(tm, "testplugin.hover-first-heading")
	tm.WaitFor("Shown by ShowHover")
	tm.WaitFor("Pinned")
	tm.Press("down")
	tm.WaitGone("Shown by ShowHover")
	quit(t, tm)
}

func TestPluginClickHandlerReceivesTags(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginEvents(tm)
	x, y := pluginFind(t, tm.Screen(), "teh first")
	tm.Click(x+1, y, rig.Ctrl)
	tm.WaitFor("ctrl+click on misspelling at 3:9")
	wordX, _ := pluginFind(t, tm.Screen(), "first line")
	tm.DoubleClick(wordX+1, y)
	tm.WaitFor("5 selected")
	x, _ = pluginFind(t, tm.Screen(), "teh typo")
	tm.DoubleClick(x+1, y)
	tm.WaitFor("with the typo.")
	tm.WaitFor("double-click fixed misspelling at 3:29")
	lineX, _ := pluginFind(t, tm.Screen(), "line with")
	tm.Click(lineX+1, y, rig.Ctrl)
	tm.WaitFor("Ln 3, Col 20")
	tm.ExpectNoText("ctrl+click on misspelling at 3:9 ×2")
	tm.Press("ctrl+z")
	tm.WaitFor("with teh typo.")
}

func TestPluginDocumentLifecycleEvents(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginEvents(tm)
	tm.WaitFor("opened Deco.md")
	tm.WaitFor("activated Deco.md")
	tm.Type("x")
	tm.WaitFor("1 changes, last: Deco.md lines 1-1 now 1-1")
	tm.Paste("a\nb\nc")
	tm.WaitFor("2 changes, last: Deco.md lines 1-1 now 1-3")
	tm.Press("ctrl+s")
	tm.WaitFor("saved Deco.md")

	pluginRun(tm, "testplugin.clear-events")
	pluginRun(tm, "testplugin.open-roadmap")
	tm.WaitFor("opened Roadmap.md")
	tm.WaitFor("activated Roadmap.md")
	tm.ExpectNoText("activated Deco.md")
	tm.Press("ctrl+w")
	tm.WaitFor("closed Roadmap.md")
	tm.WaitFor("activated Deco.md")

	pluginRun(tm, "testplugin.clear-events")
	pluginRun(tm, "testplugin.rename-active")
	tm.WaitFor("renamed Renamed.md")
	tm.WaitFor("rename updated 0 links")
	tm.WaitFor("▪ Renamed.md ×")
	if _, err := os.Stat(filepath.Join(tm.Dir(), "Deco.md")); err == nil {
		t.Fatal("Deco.md still exists after the rename")
	}
	if got := readFile(t, filepath.Join(tm.Dir(), "Renamed.md")); !strings.HasPrefix(got, "xa\nb\nc# Decorations") {
		t.Fatalf("renamed file content: %q", got)
	}
	quit(t, tm)
}

func TestPluginCursorIdleAndDebounceListeners(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{cols: 170})
	s := tm.WaitStable(pluginIdleQuiet)
	moves := pluginCounter(t, s, "moves")
	tm.Press("right")
	tm.WaitFor("moves " + strconv.Itoa(moves+1))
	tm.Press("shift+right")
	tm.WaitFor("moves " + strconv.Itoa(moves+2))

	s = tm.WaitStable(pluginIdleQuiet)
	idle, debounced := pluginCounter(t, s, "idle"), pluginCounter(t, s, "debounced")
	tm.Type("hello")
	tm.WaitFor("idle " + strconv.Itoa(idle+1))
	tm.WaitFor("debounced " + strconv.Itoa(debounced+1))
	s = tm.WaitStable(pluginIdleQuiet)
	if got := pluginCounter(t, s, "idle"); got != idle+1 {
		t.Fatalf("the idle listener ran %d times after one burst of input", got-idle)
	}
	if got := pluginCounter(t, s, "debounced"); got != debounced+1 {
		t.Fatalf("the debounced function ran %d times after one burst of edits", got-debounced)
	}
}

func pluginSplitterFg(t testing.TB, s *rig.Screen, x, y int) rig.Color {
	t.Helper()
	c := s.Cell(x, y)
	if c.Content != "│" {
		t.Fatalf("cell (%d,%d) is %q, not a dock splitter:\n%s", x, y, c.Content, s.Text())
	}
	return c.Fg
}

func TestPluginPanelsInEveryDock(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := pluginVault(t, map[string]string{"Deco.md": decoratedNote})
	tm := startPlugin(t, launch{home: home, dir: dir, args: []string{"Deco.md"}, cols: 150, rows: 40})
	tm.WaitFor("# Decorations")
	th := pluginTheme()
	pluginEvents(tm)

	tm.Click(pluginFindOnRowX(t, tm.Screen(), 2, "Outline"), 2)
	s := tm.WaitFor("Filter headings")
	tm.WaitFor("outline focused=true")
	tm.SnapshotPNG("outline")
	pluginFind(t, s, "Decorations ")
	pluginFind(t, s, "  Second Heading")
	pluginFind(t, s, "L9")
	tm.ExpectNoText("▸ assets")
	tm.Type("sec")
	tm.WaitGone("L1")
	tm.WaitFor("⌕ sec")
	tm.Press("enter")
	tm.WaitFor("Ln 9, Col 1")
	tm.WaitFor("outline focused=false")
	tm.Type("Z")
	tm.WaitFor("Z## Second Heading")
	tm.Press("backspace")

	pluginRun(tm, "testplugin.clear-events")
	pluginRun(tm, "testplugin.focus-outline")
	tm.WaitFor("outline focused=true")
	tm.Press("ctrl+u")
	tm.WaitFor("Filter headings")
	tm.Paste("Deco")
	tm.WaitFor("⌕ Deco")
	tm.WaitGone("L9")
	tm.Press("ctrl+u")
	s = tm.WaitFor("L9")
	x, y := pluginFind(t, s, "L9")
	tm.Click(x-8, y)
	tm.WaitFor("Ln 9, Col 1")
	x, y = pluginFind(t, tm.Screen(), "L1")
	tm.Click(x-8, y)
	tm.WaitFor("Ln 1, Col 1")

	pluginRun(tm, "testplugin.show-inspector")
	s = tm.WaitFor("Doc: Deco.md")
	tm.WaitFor("Cursor: 1:1")
	tm.WaitFor("Panel is not focused")
	originX, originY := pluginFind(t, s, "Doc: Deco.md")
	originX--
	border := pluginColor(th.Style(theme.Border).FG)
	focusedBorder := pluginColor(th.Style(theme.BorderFocused).FG)
	if got := pluginSplitterFg(t, s, originX-1, originY+10); got != border {
		t.Fatalf("unfocused dock splitter is %v, want %v", got, border)
	}
	tm.Click(originX+7, originY+3)
	tm.WaitFor("Body click: 7,3")
	s = tm.WaitFor("Focused: + and - count")
	tm.SnapshotPNG("inspector-focused")
	if got := pluginSplitterFg(t, s, originX-1, originY+10); got != focusedBorder {
		t.Fatalf("focused dock splitter is %v, want %v", got, focusedBorder)
	}
	tm.Click(originX+5, originY+5)
	tm.WaitFor("Pressed 1")
	tm.WaitFor("Zone click: 4,0")
	tm.ExpectNoText("Body click: 5,5")
	tm.Wheel(originX+5, originY+2, 1)
	tm.WaitFor("Wheel: 1")
	tm.Type("+")
	tm.WaitFor("Pressed 2")
	tm.Type("-z")
	tm.WaitFor("Pressed 1")
	tm.Press("esc")
	tm.WaitFor("Panel is not focused")
	tm.ExpectNoText("z# Decorations")
	tm.Type("q")
	tm.WaitFor("q# Decorations")
	tm.Press("backspace")

	tm.Click(pluginFindOnRowX(t, tm.Screen(), originY-1, "Fragile"), originY-1)
	tm.WaitFor("Fragile panel is intact")
	tm.ExpectNoText("Doc: Deco.md")
	tm.Click(pluginFindOnRowX(t, tm.Screen(), originY-1, "Inspector"), originY-1)
	tm.WaitFor("Doc: Deco.md")

	pluginRun(tm, "testplugin.hide-inspector")
	tm.WaitGone("Doc: Deco.md")
	pluginRun(tm, "testplugin.panel-state")
	tm.WaitFor("panels outline=true inspector=false events=true")
	pluginRun(tm, "testplugin.toggle-inspector")
	tm.WaitFor("Doc: Deco.md")
	pluginRun(tm, "testplugin.toggle-outline")
	tm.WaitGone("Filter headings")
	pluginRun(tm, "testplugin.toggle-outline")
	tm.WaitFor("Filter headings")

	s = tm.Screen()
	splitter := originX - 1
	tm.Drag(splitter, originY+10, splitter-12, originY+10)
	tm.WaitForFunc("the right dock to grow by 12 columns", func(s *rig.Screen) bool {
		x, _, ok := s.Find("Doc: Deco.md")
		return ok && x == originX+1-12
	})
	_, eventsRow := pluginFind(t, tm.Screen(), "─ ◷ Events ─")
	tm.Drag(70, eventsRow, 70, eventsRow-6)
	tm.WaitForFunc("the bottom dock to grow by 6 rows", func(s *rig.Screen) bool {
		_, y, ok := s.Find("─ ◷ Events ─")
		return ok && y == eventsRow-6
	})
	_ = s
	tm.Press("ctrl+s")
	tm.WaitFor("Saved Deco.md")
	quit(t, tm)
	config := readFile(t, filepath.Join(home, ".config", "mdo", "config.toml"))
	for _, want := range []string{`left_panel = "testplugin.outline"`, `right_panel = "testplugin.inspector"`, `bottom_panel = "testplugin.events"`, "right_visible = true", "bottom_visible = true"} {
		if !strings.Contains(config, want) {
			t.Fatalf("config.toml lacks %q:\n%s", want, config)
		}
	}

	again := startPlugin(t, launch{home: home, dir: dir, args: []string{"Deco.md"}, cols: 150, rows: 40})
	s = again.WaitForFunc("every dock to be restored", func(s *rig.Screen) bool {
		return s.Contains("Doc: Deco.md") && s.Contains("Filter headings") && s.Contains("─ ◷ Events ─")
	})
	if x, _ := pluginFind(t, s, "Doc: Deco.md"); x != originX+1-12 {
		t.Fatalf("the right dock width was not restored: panel text at column %d, want %d", x, originX+1-12)
	}
	if _, y := pluginFind(t, s, "─ ◷ Events ─"); y != eventsRow-6 {
		t.Fatalf("the bottom dock height was not restored: header on row %d, want %d", y, eventsRow-6)
	}
	quit(t, again)
}

func pluginFindOnRowX(t testing.TB, s *rig.Screen, row int, text string) int {
	t.Helper()
	for _, p := range s.FindAll(text) {
		if p.Y == row {
			return p.X
		}
	}
	t.Fatalf("%q is not on row %d: %q", text, row, s.Line(row))
	return 0
}

func TestPluginOverlays(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	pluginEvents(tm)
	pluginRun(tm, "testplugin.overlay-modal")
	s := tm.WaitFor("Test Overlay")
	tm.SnapshotPNG("modal")
	tm.WaitFor("Body is 44×5")
	if !s.CursorVisible {
		tm.WaitForFunc("the editor cursor to hide under a modal overlay", func(s *rig.Screen) bool { return !s.CursorVisible })
	}
	tm.Press("space", "space")
	tm.WaitFor("Space pressed 2 times")
	tm.Type("abc")
	tm.Paste("from clipboard")
	tm.WaitFor("Pasted: from clipboard")
	tm.ExpectNoText("abc# Decorations")
	bodyX, bodyY := pluginFind(t, tm.Screen(), "Space pressed")
	bodyX--
	tm.Click(bodyX+9, bodyY+3)
	tm.WaitFor("Click: 9,3")
	tm.Click(2, 20)
	tm.WaitFor("Click: 9,3")
	tm.Type("g")
	tm.WaitFor("Body is 60×9")
	tm.Type("x")
	tm.WaitGone("Test Overlay")
	tm.WaitFor("modal overlay component released")
	tm.WaitFor("modal overlay closed")
	tm.Type("k")
	tm.WaitFor("k# Decorations")
	tm.Press("backspace")
	pluginRun(tm, "testplugin.clear-events")

	pluginRun(tm, "testplugin.overlay-modal")
	tm.WaitFor("Test Overlay")
	tm.Press("esc")
	tm.WaitGone("Test Overlay")
	tm.WaitFor("modal overlay closed")

	tm.Press("down", "down", "end")
	tm.WaitFor("Ln 3, Col 38")
	pluginRun(tm, "testplugin.overlay-cursor")
	s = tm.WaitFor("Anchored at the cursor")
	tm.SnapshotPNG("cursor-overlay")
	cursorX, cursorY := pluginTextX+37, pluginFirstRow+2
	if corner := s.Cell(cursorX, cursorY+1); corner.Content != "╭" {
		t.Fatalf("the overlay is not anchored below the cursor at (%d,%d):\n%s", cursorX, cursorY+1, s.Text())
	}
	tm.ExpectCursorAt(cursorX, cursorY)
	tm.Type("!")
	tm.WaitFor("typo.!")
	tm.WaitFor("Anchored at the cursor")
	tm.Press("esc")
	tm.WaitGone("Anchored at the cursor")
	tm.WaitFor("cursor overlay closed")
	pluginRun(tm, "testplugin.clear-events")
	pluginRun(tm, "testplugin.overlay-cursor")
	tm.WaitFor("Anchored at the cursor")
	tm.Click(pluginTextX+2, pluginFirstRow)
	tm.WaitGone("Anchored at the cursor")
	tm.WaitFor("cursor overlay closed")
	tm.WaitFor("Ln 1, Col 3")

	pluginRun(tm, "testplugin.overlay-point")
	s = tm.WaitFor("Anchored at a point")
	if x, y := pluginFind(t, s, "Anchored at a point"); x != 31 || y != 12 {
		t.Fatalf("the borderless overlay text is at (%d,%d), want (31,12)", x, y)
	}
	tm.Press("esc")
	tm.WaitGone("Anchored at a point")

	pluginRun(tm, "testplugin.overlay-measured")
	s = tm.WaitFor("and is exactly that large.")
	tm.SnapshotPNG("measured")
	x, y := pluginFind(t, s, "This overlay")
	longest := len("and is exactly that large.")
	if left, right := s.Cell(x-2, y).Content, s.Cell(x+longest+1, y).Content; left != "│" || right != "│" {
		t.Fatalf("the measured overlay is not exactly as wide as its content: borders %q %q\n%s", left, right, s.Text())
	}
	if top, bottom := s.Cell(x+longest-1, y-1).Content, s.Cell(x, y+3).Content; top != "─" || bottom != "─" {
		t.Fatalf("the measured overlay is not exactly as tall as its content: borders %q %q\n%s", top, bottom, s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("and is exactly that large.")

	pluginRun(tm, "testplugin.overlay-draft")
	tm.WaitFor("An unsaved draft lives here.")
	tm.Press("esc")
	tm.WaitFor("Press Esc again to discard it.")
	tm.Press("esc")
	tm.WaitGone("An unsaved draft lives here.")
	tm.WaitFor("draft discarded")
}

func TestPluginPickPromptConfirmAndMenus(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	th := pluginTheme()
	pluginEvents(tm)
	pluginRun(tm, "testplugin.pick-static")
	tm.WaitFor("Highlighted Apple")
	s := tm.WaitFor("Pick something to eat")
	tm.SnapshotPNG("pick-sections")
	_, fruit := pluginFind(t, s, "Fruit")
	_, apple := pluginFind(t, s, "Apple  red")
	_, vegetable := pluginFind(t, s, "Vegetable")
	_, carrot := pluginFind(t, s, "Carrot")
	if !(fruit < apple && apple < vegetable && vegetable < carrot) {
		t.Fatalf("sections are out of order:\n%s", s.Text())
	}
	tm.WaitFor("Colour: red")
	tm.Press("down")
	tm.WaitFor("Colour: yellow")
	tm.WaitFor("Highlighted Banana")
	tm.Type("lee")
	tm.WaitGone("Banana")
	tm.WaitFor("Colour: green")
	tm.Type("zzz")
	tm.WaitFor("Nothing edible matches")
	tm.Press("backspace", "backspace", "backspace")
	tm.WaitFor("Colour: green")
	tm.Press("enter")
	tm.WaitFor("Picked Leek")
	tm.WaitGone("Pick something to eat")
	pluginRun(tm, "testplugin.pick-static")
	tm.WaitFor("Pick something to eat")
	tm.Press("esc")
	tm.WaitGone("Pick something to eat")
	tm.WaitFor("pick cancelled")

	pluginRun(tm, "testplugin.pick-async")
	tm.WaitFor("Type to search")
	tm.Type("ab")
	tm.WaitFor("ab result 3")
	tm.SnapshotPNG("pick-async")
	tm.ExpectNoText("a result 1")
	tm.Press("down", "enter")
	tm.WaitFor(`slow search accepted "ab result 2"`)

	pluginRun(tm, "testplugin.prompt-name")
	tm.WaitFor("A name without spaces")
	tm.Press("tab")
	tm.WaitFor("alice")
	tm.Type(" x")
	tm.WaitFor("Names cannot contain spaces")
	tm.SnapshotPNG("prompt-invalid")
	tm.Press("enter")
	tm.WaitFor("Names cannot contain spaces")
	tm.Press("backspace", "backspace", "enter")
	tm.WaitFor(`prompt accepted "alice"`)
	tm.WaitGone("A name without spaces")

	pluginRun(tm, "testplugin.confirm")
	tm.WaitFor("Is the plugin API complete?")
	tm.SnapshotPNG("confirm")
	tm.Press("right", "enter")
	tm.WaitFor("confirm choice 1")
	pluginRun(tm, "testplugin.confirm")
	tm.WaitFor("Is the plugin API complete?")
	tm.Press("enter")
	tm.WaitFor("confirm choice 0")
	pluginRun(tm, "testplugin.confirm")
	tm.WaitFor("Is the plugin API complete?")
	tm.ClickText("Maybe")
	tm.WaitFor("confirm choice 2")
	pluginRun(tm, "testplugin.confirm")
	tm.WaitFor("Is the plugin API complete?")
	tm.Press("esc")
	tm.WaitFor("confirm choice -1")

	pluginRun(tm, "testplugin.popup")
	s = tm.WaitFor("Popup Action")
	if x, y := pluginFind(t, s, "Popup Action"); y != pluginFirstRow+2 || x < pluginTextX {
		t.Fatalf("the popup menu is not below the cursor: item at (%d,%d)", x, y)
	}
	tm.ClickText("Popup Action")
	tm.WaitFor("popup action ran")
	tm.WaitGone("Popup Action")
	pluginRun(tm, "testplugin.popup")
	tm.WaitFor("Popup Action")
	tm.Press("up", "right")
	tm.WaitFor("Nested Popup Action")
	tm.Press("enter")
	tm.WaitFor("nested popup action ran")

	toastColours := map[string]theme.Role{
		"Info toast": theme.ToastInfo, "Success toast": theme.ToastSuccess, "Warning toast": theme.ToastWarn, "Error toast": theme.ToastError,
	}
	expectToast := func(text string) {
		want := pluginColor(th.Style(toastColours[text]).BG)
		tm.ExpectStyleAt(text, func(c rig.Cell) bool { return c.Bg == want })
	}
	pluginRun(tm, "testplugin.toasts")
	tm.WaitFor("Error toast")
	tm.SnapshotPNG("toasts")
	expectToast("Warning toast")
	expectToast("Error toast")
	tm.ClickText("Error toast")
	tm.WaitGone("Error toast")
	tm.ClickText("Warning toast")
	tm.WaitGone("Warning toast")
	pluginRun(tm, "testplugin.calm-toasts")
	tm.WaitFor("Success toast")
	expectToast("Info toast")
	expectToast("Success toast")
	tm.WaitGone("Info toast", 15*time.Second)
	tm.WaitGone("Success toast", 15*time.Second)
	quit(t, tm)
}

func TestPluginStatusSegmentsOrderRolesAndClicks(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{cols: 170})
	th := pluginTheme()
	s := tm.WaitFor("clicks 0")
	row := 35
	order := []string{"Deco.md", "clicks 0", "global 0 editor 0", "panic plugin alive", "moves", "idle", "Markdown", "Rainbow Dark", "words", "Ln 1, Col 1"}
	last := -1
	for _, text := range order {
		x := pluginFindOnRowX(t, s, row, text)
		if x <= last {
			t.Fatalf("status segment %q is out of priority order: %q", text, s.Line(row))
		}
		last = x
	}
	accent := pluginColor(th.Style(theme.StatusAccent).BG)
	tm.ExpectStyleAt("clicks 0", func(c rig.Cell) bool { return c.Bg == accent })
	bar := pluginColor(th.Style(theme.StatusBar).BG)
	tm.ExpectStyleAt("global 0 editor 0", func(c rig.Cell) bool { return c.Bg == bar })
	tm.ExpectNoText("flag on")
	tm.Click(pluginFindOnRowX(t, s, row, "clicks 0")+2, row)
	tm.WaitFor("clicks 1")
	tm.Click(pluginFindOnRowX(t, s, row, "global 0")+2, row)
	tm.Click(pluginFindOnRowX(t, s, row, "clicks")+2, row)
	tm.WaitFor("clicks 2")
	pluginRun(tm, "testplugin.toggle-flag")
	s = tm.WaitFor("flag on")
	if flag, moves := pluginFindOnRowX(t, s, row, "flag on"), pluginFindOnRowX(t, s, row, "moves"); flag > moves {
		t.Fatalf("the lowest-priority right segment is not the leftmost: %q", s.Line(row))
	}
	tm.Resize(100, 36)
	s = tm.WaitForFunc("low-priority segments to drop out at 100 columns", func(s *rig.Screen) bool {
		line := s.Line(35)
		return strings.Contains(line, "Ln 1, Col 1") && !strings.Contains(line, "flag on") && !strings.Contains(line, "moves")
	})
	quit(t, tm)
}

func TestPluginIconsFollowTheIconSet(t *testing.T) {
	t.Parallel()
	for kind, glyph := range map[string]string{icons.KindASCII: icons.New(icons.KindASCII).Glyph(icons.Plugin), icons.KindUnicode: icons.New(icons.KindUnicode).Glyph(icons.Plugin)} {
		tm := startPlugin(t, launch{env: []string{"MDO_ICONS=" + kind}, args: []string{"README.md"}})
		tm.WaitFor(glyph + " clicks 0")
		quit(t, tm)
	}
}

func TestPluginDocumentServices(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{cols: 150})
	pluginEvents(tm)
	pluginRun(tm, "testplugin.open-roadmap")
	tm.WaitFor("# Roadmap")
	tm.WaitFor("▪ Roadmap.md ×")
	pluginRun(tm, "testplugin.open-long-at-200")
	tm.WaitFor("Ln 200, Col 3")
	tm.WaitFor("▪ Long.md ×")
	pluginRun(tm, "testplugin.new-document")
	tm.WaitFor("Made by the test plugin.")
	tm.WaitFor("# Scratch")
	pluginRun(tm, "testplugin.workbench-state")
	tm.WaitFor("tabs=4 active=3 screen=150x36 zen=false")
	pluginRun(tm, "testplugin.open-missing")
	tm.WaitFor("▪ nowhere.md ×")
	tm.WaitFor("missing/nowhere.md")
	tm.Press("ctrl+w")
	tm.WaitGone("▪ nowhere.md ×")
	pluginRun(tm, "testplugin.activate-first")
	tm.WaitFor("# Decorations")

	pluginRun(tm, "testplugin.reveal-line-3")
	tm.WaitFor("Ln 3, Col 2")
	pluginRun(tm, "testplugin.reveal-first-misspelling")
	tm.WaitFor("3 selected")
	tm.WaitFor("Ln 3, Col 12")
	pluginRun(tm, "testplugin.replace-first-line")
	tm.WaitFor("# Replaced by the test plugin")
	pluginRun(tm, "testplugin.save-active")
	tm.WaitFor("Saved Deco.md")
	want := "# Replaced by the test plugin\n\n" + strings.TrimPrefix(decoratedNote, "# Decorations\n")
	if got := readFile(t, filepath.Join(tm.Dir(), "Deco.md")); got != want {
		t.Fatalf("file after ReplaceLines and SaveDocument:\n%q\nwant\n%q", got, want)
	}
	pluginRun(tm, "testplugin.save-copy")
	tm.WaitFor("▪ Copy.md ×")
	tm.WaitFor("renamed Copy.md")
	if got := readFile(t, filepath.Join(tm.Dir(), "Copy.md")); got != want {
		t.Fatalf("Copy.md written by SaveDocumentAs:\n%q", got)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("# Decorations")
	tm.ExpectNoText("# Replaced by the test plugin")

	tm.Press("ctrl+home")
	pluginRun(tm, "testplugin.editor-action")
	tm.WaitFor("editor action ran=true unknown=false")
	tm.WaitForFunc("the first line to be duplicated", func(s *rig.Screen) bool { return len(s.FindAll("# Decorations")) == 2 })

	writeFile(t, filepath.Join(tm.Dir(), "Copy.md"), "# Rewritten outside\n")
	pluginRun(tm, "testplugin.reload-active")
	tm.WaitFor("# Rewritten outside")
	pluginRun(tm, "testplugin.close-active")
	tm.WaitGone("Copy.md ×")
	tm.WaitFor("closed Copy.md")

	tm.Press("alt+1")
	tm.WaitFor("# Roadmap")
	pluginRun(tm, "testplugin.backlinks")
	tm.WaitFor("Backlinks of Roadmap.md")
	tm.WaitFor("projects/Budget.md")
	tm.SnapshotPNG("backlinks")
	tm.Type("budget")
	tm.Press("enter")
	tm.WaitFor("Back to [[Roadmap]].")
	tm.WaitFor("Ln 3, Col 9")
}

func TestPluginEnvironmentServices(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := pluginVault(t, nil)
	settings := "[plugins.testplugin]\ngreeting = \"hello\"\n"
	tm := startPlugin(t, launch{home: home, dir: dir, args: []string{"README.md"}, config: settings})
	tm.WaitFor("Markdown Office sample vault")
	pluginEvents(tm)
	configPath := filepath.Join(home, ".config", "mdo", "config.toml")

	pluginRun(tm, "testplugin.count-option")
	tm.WaitFor("Counter is now I")
	pluginRun(tm, "testplugin.count-option")
	tm.WaitFor("Counter is now II")
	pluginWaitFile(t, tm, configPath, "counter = 2")
	config := readFile(t, configPath)
	section := config[strings.Index(config, "[plugins.testplugin]"):]
	if end := strings.Index(section[1:], "\n["); end >= 0 {
		section = section[:end+1]
	}
	if !strings.Contains(section, "counter = 2") || !strings.Contains(section, `greeting = "hello"`) {
		t.Fatalf("the [plugins.testplugin] section is wrong:\n%s", config)
	}
	pluginRun(tm, "testplugin.read-options")
	tm.WaitFor("option greeting=hello counter=2 missing=false")

	pluginRun(tm, "testplugin.wrap-off")
	tm.WaitFor("settings wrap=false")
	pluginWaitFile(t, tm, configPath, "soft_wrap = false")

	dark, light := theme.NewRegistry().GetOrDefault("rainbow-dark"), theme.NewRegistry().GetOrDefault("rainbow-light")
	preview := theme.NewRegistry().GetOrDefault("trans-dark")
	tm.ExpectCellBg(pluginTextX+60, 10, pluginColor(dark.Style(theme.EditorBG).BG))
	pluginRun(tm, "testplugin.theme-preview")
	tm.ExpectCellBg(pluginTextX+60, 10, pluginColor(preview.Style(theme.EditorBG).BG))
	pluginRun(tm, "testplugin.theme-name")
	tm.WaitFor("theme is trans-dark accent-set=true")
	pluginRun(tm, "testplugin.theme-preview-end")
	tm.ExpectCellBg(pluginTextX+60, 10, pluginColor(dark.Style(theme.EditorBG).BG))
	pluginRun(tm, "testplugin.theme-alternate")
	tm.WaitFor("theme rainbow-light")
	tm.ExpectCellBg(pluginTextX+60, 10, pluginColor(light.Style(theme.EditorBG).BG))
	pluginWaitFile(t, tm, configPath, `theme = "rainbow-light"`)
	pluginRun(tm, "testplugin.theme-unknown")
	tm.WaitFor("Theme: unknown theme no-such-theme")

	pluginRun(tm, "testplugin.copy-name")
	tm.ExpectClipboard("README.md")
	tm.SetClipboard("shouted")
	pluginRun(tm, "testplugin.copy-name")
	tm.Press("ctrl+home")
	pluginRun(tm, "testplugin.paste-upper")
	tm.WaitFor("README.MD---")

	pluginRun(tm, "testplugin.write-file")
	tm.WaitFor("# Generated")
	tm.WaitFor("by-plugin.md ×")
	if got := readFile(t, filepath.Join(dir, "generated", "by-plugin.md")); got != "# Generated\n" {
		t.Fatalf("file written through the FS port: %q", got)
	}
	pluginRun(tm, "testplugin.list-files")
	tm.WaitFor("8 files; root: assets/ generated/ journal/ projects/ Long.md README.md Roadmap.md")
	pluginRun(tm, "testplugin.paths")
	tm.WaitFor("settings=config.toml state-set=true version-set=true")
	pluginRun(tm, "testplugin.log-line")
	tm.WaitForFunc("the plugin's line in the log file", func(*rig.Screen) bool {
		data, err := os.ReadFile(filepath.Join(home, ".config", "mdo", "mdo.log"))
		return err == nil && strings.Contains(string(data), "[testplugin] hello from testplugin")
	})
	tm.Press("alt+1", "ctrl+z")
	tm.WaitGone("README.MD---")
	quit(t, tm)

	again := startPlugin(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	again.WaitFor("Markdown Office sample vault")
	again.ExpectCellBg(pluginTextX+60, 10, pluginColor(light.Style(theme.EditorBG).BG))
	again.WaitFor("Events")
	pluginRun(again, "testplugin.read-options")
	again.WaitFor("option greeting=hello counter=2 missing=false")
	quit(t, again)
}

func TestPluginAsyncWorkTimersAndPosts(t *testing.T) {
	t.Parallel()
	tm := pluginDecorated(t, launch{})
	th := pluginTheme()
	pluginEvents(tm)
	pluginRun(tm, "testplugin.grammar-check")
	tm.WaitFor("Checking grammar")
	tm.Press("f5")
	s := tm.WaitFor("global 1 editor 0")
	if !strings.Contains(s.Text(), "Checking grammar") {
		t.Fatalf("the busy label disappeared before the work finished, or the UI was blocked:\n%s", s.Text())
	}
	tm.WaitFor("Grammar: 1 issue")
	tm.WaitGone("Checking grammar")
	s = tm.WaitFor("repeated word")
	tm.SnapshotPNG("grammar")
	grammar := th.Style(theme.DiagGrammar)
	for i, c := range pluginCells(t, s, "very very good", 10) {
		marked := c.Underline != rig.UnderlineNone && c.UnderlineColor == pluginColor(grammar.UnderlineColor)
		if marked != (i < 9) {
			t.Fatalf("cell %d of “very very good” is %v; want the grammar underline %v only under the repeated words", i, c, pluginColor(grammar.UnderlineColor))
		}
	}
	tm.Press("ctrl+end")
	tm.Type("x")
	tm.WaitGone("repeated word")

	pluginRun(tm, "testplugin.post-from-goroutine")
	tm.WaitFor("posted from a goroutine")
	pluginRun(tm, "testplugin.tea-command")
	tm.WaitFor("tea command delivered")
	pluginRun(tm, "testplugin.timers")
	tm.WaitFor("timer fired")
	tm.WaitStable(500 * time.Millisecond)
	tm.ExpectNoText("cancelled timer fired")
}

func TestPluginHostServicesDuringActivate(t *testing.T) {
	t.Parallel()
	tm := startPlugin(t, launch{args: []string{"README.md"}, config: "[plugins.testplugin]\nactivation_demo = true\n"})
	tm.WaitFor("Picked during Activate")
	tm.WaitFor("Toast during Activate")
	tm.WaitFor("Second choice")
	tm.SnapshotPNG("activate")
	tm.Press("down", "enter")
	tm.WaitFor("startup pick Second choice")
	tm.WaitFor("timer from Activate fired")
	tm.WaitFor("async from Activate finished")
	tm.WaitFor("post from Activate ran")
	tm.WaitFor("Markdown Office sample vault")
	tm.Type("typed after the startup picker")
	tm.WaitFor("typed after the startup picker")
}

func TestPluginEnablementFromConfig(t *testing.T) {
	t.Parallel()
	tm := startPlugin(t, launch{args: []string{"README.md"}, config: "[plugins.testplugin]\nenabled = false\n\n[plugins.testoptional]\nenabled = true\n"})
	s := tm.WaitFor("optional plugin on")
	tm.WaitFor("panic plugin alive")
	if menus := s.Line(0); strings.Contains(menus, " Test ") || !strings.Contains(menus, " Panic ") || !strings.Contains(menus, " Optional ") {
		t.Fatalf("menu bar with testplugin disabled and testoptional enabled: %q", menus)
	}
	if strings.Contains(s.Text(), "clicks 0") || strings.Contains(s.Text(), "Outline") {
		t.Fatalf("a disabled plugin still contributes to the screen:\n%s", s.Text())
	}
	tm.Press("f9", "f5", "f2")
	tm.Type("still an editor")
	tm.WaitFor("still an editor")
	tm.ExpectNoText("Command id")
	tm.ExpectNoText("Events")
	tm.Press("alt+o")
	tm.WaitFor("Optional Action")
	tm.Press("enter")
	tm.WaitFor("Optional action ran")

	defaults := startPlugin(t, launch{args: []string{"README.md"}})
	s = defaults.WaitFor("clicks 0")
	if strings.Contains(s.Text(), "optional plugin on") || strings.Contains(s.Line(0), " Optional ") {
		t.Fatalf("a DisabledByDefault plugin is active without being enabled:\n%s", s.Text())
	}
	quit(t, defaults)
}
