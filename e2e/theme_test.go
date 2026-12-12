package e2e

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	themeEmptyX   = 100
	themeEmptyRow = 3
)

func luminance(c rig.Color) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

func themeApplied(t testing.TB, tm *rig.Term, id string) *rig.Screen {
	t.Helper()
	th, ok := theme.NewRegistry().Get(id)
	if !ok {
		t.Fatalf("no theme %s", id)
	}
	chromeStatusHas(tm, "◐ "+th.Name+"  ")
	tm.ExpectCellBg(themeEmptyX, themeEmptyRow, chromeBg(id, theme.EditorBG))
	heading := chromeFg(id, theme.MDHeading1)
	tm.ExpectStyleAt("Long file", func(c rig.Cell) bool { return c.Fg == heading && c.Bold })
	menuBar := chromeBg(id, theme.StatusBar)
	return tm.ExpectStyleAt("Format", func(c rig.Cell) bool { return c.Bg == menuBar })
}

func TestThemeF8CyclesAndKeepPersists(t *testing.T) {
	t.Parallel()
	themes := theme.NewRegistry()
	next, previous := themes.Next(chromeDark), themes.Prev(chromeDark)
	if next.ID == chromeDark || previous.ID == chromeDark || next.ID == previous.ID {
		t.Fatalf("need three distinct themes, got next %s previous %s", next.ID, previous.ID)
	}
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	themeApplied(t, tm, chromeDark)
	tm.Press("f8")
	themeApplied(t, tm, next.ID)
	chromeStatusHas(tm, "Theme: "+next.Name)
	tm.Press("alt+shift+a")
	chromeWaitConfig(t, tm, `theme = "`+next.ID+`"`)
	tm.Press("shift+f8")
	themeApplied(t, tm, chromeDark)
	tm.Press("shift+f8")
	themeApplied(t, tm, previous.ID)
	tm.Press("alt+shift+a")
	chromeWaitConfig(t, tm, `theme = "`+previous.ID+`"`)
	quit(t, tm)

	again := start(t, launch{home: tm.Home(), dir: tm.Dir(), args: []string{"Long.md"}})
	again.WaitFor("# Long file")
	themeApplied(t, again, previous.ID)
}

func themePickerHighlight(tm *rig.Term, id string) *rig.Screen {
	th, _ := theme.NewRegistry().Get(id)
	selected := chromeBg(id, theme.PickerItemSelected)
	dialog := chromeBg(id, theme.Dialog)
	return tm.WaitForFunc("theme picker previews "+id, func(s *rig.Screen) bool {
		x, y, ok := s.Find(th.Name + "  " + id)
		if !ok || s.Cell(x, y).Bg != selected {
			return false
		}
		tx, ty, ok := s.Find("Color Theme")
		return ok && s.Cell(tx, ty).Bg == dialog
	})
}

func TestThemePickerPreviewsLiveAndEscRestores(t *testing.T) {
	t.Parallel()
	themes := theme.NewRegistry()
	second := themes.Next(chromeDark)
	tm := start(t, launch{args: []string{"Long.md"}})
	scr := chromeStatusSettled(tm, "Rainbow Dark")
	row := statusRow(tm)
	tm.Click(chromeFindOnRow(t, scr, row, "Rainbow Dark")+3, row)
	tm.WaitFor("Pick a theme")
	themePickerHighlight(tm, chromeDark)
	tm.Press("down")
	themePickerHighlight(tm, second.ID)
	tm.SnapshotPNG("theme-picker-preview")
	if strings.Contains(chromeConfig(t, tm), second.ID) {
		t.Fatalf("a preview must not be persisted:\n%s", chromeConfig(t, tm))
	}
	tm.Type("paper")
	scr = themePickerHighlight(tm, chromeLight)
	tm.SnapshotPNG("theme-picker-light-preview")
	if bg := scr.Cell(themeEmptyX, 30).Bg; luminance(bg) < 0.5 {
		t.Fatalf("the screen behind the picker previews the light theme, got %s", bg)
	}
	tm.Press("esc")
	tm.ExpectNoText("Pick a theme")
	themeApplied(t, tm, chromeDark)
	if strings.Contains(chromeConfig(t, tm), chromeLight) {
		t.Fatalf("a cancelled preview must not be persisted:\n%s", chromeConfig(t, tm))
	}
}

func TestThemePickerFromMenuAppliesAndPersists(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{home: chromeHome(t, "theme = \"midnight\"\n"), args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	themeApplied(t, tm, "midnight")
	tm.Click(chromeFindOnRow(t, tm.Screen(), 0, "Preferences"), 0)
	tm.WaitFor("Theme")
	tm.ClickText("Theme")
	tm.WaitFor("Color Theme…")
	tm.ClickText("Color Theme…")
	tm.WaitFor("Pick a theme")
	scr := themePickerHighlight(tm, "midnight")
	if !scr.Contains("Classic") {
		t.Fatalf("themes are grouped into collections, midnight under Classic:\n%s", scr.Text())
	}
	tm.Type("trans light")
	themePickerHighlight(tm, "trans-light")
	tm.Press("enter")
	tm.ExpectNoText("Pick a theme")
	themeApplied(t, tm, "trans-light")
	chromeWaitConfig(t, tm, `theme = "trans-light"`)
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("color theme")
	tm.Press("enter")
	tm.WaitFor("Pick a theme")
	themePickerHighlight(tm, "trans-light")
	tm.Click(2, 30)
	tm.ExpectNoText("Pick a theme")
	themeApplied(t, tm, "trans-light")
}

func TestThemeLightThemeRendersLight(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"--theme", "rainbow-light", "Long.md"}})
	tm.WaitFor("# Long file")
	scr := themeApplied(t, tm, "rainbow-light")
	cols, rows := scr.Size()
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			c := scr.Cell(x, y)
			if c.Width > 0 && (c.Bg.Default || (c.Fg.Default && strings.TrimSpace(c.Content) != "")) {
				t.Fatalf("cell (%d,%d) has no explicit colours: %s", x, y, c)
			}
		}
	}
	for name, p := range map[string]rig.Pos{"menu bar": {X: 60, Y: 0}, "tab bar": {X: 60, Y: 1}, "sidebar": {X: 10, Y: 20}, "editor": {X: 80, Y: 20}, "status bar": {X: 40, Y: rows - 1}} {
		if bg := scr.Cell(p.X, p.Y).Bg; luminance(bg) < 0.75 {
			t.Fatalf("%s background of a light theme must be light, got %s", name, bg)
		}
	}
	x, y, _ := scr.Find("Line 1: the quick")
	if fg := scr.Cell(x, y).Fg; luminance(fg) > 0.35 {
		t.Fatalf("body text on a light theme must be dark, got %s", fg)
	}
	tm.Press("f1")
	scr = tm.WaitFor(palettePrompt)
	tm.SnapshotPNG("light-palette")
	x, y, _ = scr.Find("Command Palette")
	if bg := scr.Cell(x, y+3).Bg; luminance(bg) < 0.75 {
		t.Fatalf("dialogs on a light theme are light, got %s", bg)
	}
}

func TestThemeUserThemeFileIsListedAndSelectable(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "mdo", "themes", "sunset.toml"), strings.Join([]string{
		`id = "sunset"`,
		`name = "Sunset Test"`,
		`base = "midnight"`,
		`[roles.editor]`,
		`bg = "#102030"`,
		`[roles.md.h1]`,
		`fg = "#ff8800"`,
		``,
	}, "\n"))
	tm := start(t, launch{home: home, args: []string{"Long.md"}})
	scr := chromeStatusSettled(tm, "Rainbow Dark")
	row := statusRow(tm)
	tm.Click(chromeFindOnRow(t, scr, row, "Rainbow Dark"), row)
	tm.WaitFor("Pick a theme")
	tm.Type("sunset")
	tm.WaitFor("Sunset Test  sunset")
	tm.Press("enter")
	tm.ExpectNoText("Pick a theme")
	chromeStatusHas(tm, "Sunset Test")
	tm.ExpectCellBg(themeEmptyX, themeEmptyRow, rig.Hex("#102030"))
	tm.ExpectStyleAt("Long file", func(c rig.Cell) bool { return c.Fg == rig.Hex("#ff8800") })
	midnight := chromeBg("midnight", theme.StatusBar)
	tm.ExpectStyleAt("Format", func(c rig.Cell) bool { return c.Bg == midnight })
	chromeWaitConfig(t, tm, `theme = "sunset"`)
	quit(t, tm)

	again := start(t, launch{home: home, dir: tm.Dir(), args: []string{"Long.md"}})
	again.WaitFor("# Long file")
	chromeStatusHas(again, "Sunset Test")
	again.ExpectCellBg(themeEmptyX, themeEmptyRow, rig.Hex("#102030"))
}

func TestThemeNoColorIsMonochromeButUsable(t *testing.T) {
	t.Parallel()
	dir := sampleVault(t)
	tm := start(t, launch{dir: dir, args: []string{"Long.md"}, env: []string{"NO_COLOR=1"}})
	tm.WaitFor("# Long file")
	colourless := func(what string) *rig.Screen {
		t.Helper()
		return tm.WaitForFunc(what+" has no colours", func(s *rig.Screen) bool {
			cols, rows := s.Size()
			for y := 0; y < rows; y++ {
				for x := 0; x < cols; x++ {
					if c := s.Cell(x, y); !c.Fg.Default || !c.Bg.Default {
						return false
					}
				}
			}
			return true
		})
	}
	scr := colourless("the editor")
	x, y, _ := scr.Find("Long file")
	if !scr.Cell(x, y).Bold {
		t.Fatalf("attributes survive without colours, the heading must stay bold: %s", scr.Cell(x, y))
	}
	tm.Press("f10")
	tm.WaitFor("Open Recent")
	scr = tm.ExpectStyleAt("New ", func(c rig.Cell) bool { return c.Reverse })
	if x, y, _ := scr.Find("Open File…"); scr.Cell(x, y).Reverse {
		t.Fatalf("only the highlighted menu item is reversed")
	}
	colourless("the open menu")
	tm.Press("down")
	tm.ExpectStyleAt("Open File…", func(c rig.Cell) bool { return c.Reverse })
	tm.Press("esc")
	tm.ExpectNoText("Open Recent")
	tm.Type("mono ")
	tm.ExpectText("mono # Long file")
	tm.Press("shift+left", "shift+left")
	tm.WaitForFunc("the selection is reversed", func(s *rig.Screen) bool {
		x, y, ok := s.Find("mono # Long")
		return ok && s.Cell(x+3, y).Reverse && s.Cell(x+4, y).Reverse && !s.Cell(x+2, y).Reverse && !s.Cell(x+5, y).Reverse
	})
	tm.Press("f1")
	tm.WaitFor(palettePrompt)
	tm.Type("save all")
	tm.ExpectStyleAt("File: Save All", func(c rig.Cell) bool { return c.Reverse })
	colourless("the palette")
	tm.Press("enter")
	tm.ExpectNoText(palettePrompt)
	chromeStatusLacks(tm, "●")
	if got := readFile(t, filepath.Join(dir, "Long.md")); !strings.HasPrefix(got, "mono # Long file\n") {
		t.Fatalf("typing and saving work without colours, file starts with %q", got[:30])
	}
	quit(t, tm)
}

func TestThemeDownsamplesTo256Colours(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"Long.md"}, env: []string{"COLORTERM=", "TERM=xterm-256color"}})
	tm.WaitFor("# Long file")
	chromeStatusHas(tm, "Rainbow Dark")
	const tolerance = 48
	want := map[string]rig.Color{"editor": chromeBg(chromeDark, theme.EditorBG), "heading": chromeFg(chromeDark, theme.MDHeading1), "text": chromeFg(chromeDark, theme.Text)}
	scr := tm.WaitForFunc("colours are close to the theme", func(s *rig.Screen) bool {
		hx, hy, ok := s.Find("Long file")
		tx, ty, ok2 := s.Find("Line 1: the quick")
		return ok && ok2 && s.Cell(themeEmptyX, themeEmptyRow).Bg.Near(want["editor"], tolerance) &&
			s.Cell(hx, hy).Fg.Near(want["heading"], tolerance) && s.Cell(tx, ty).Fg.Near(want["text"], tolerance)
	})
	exact := 0
	cols, rows := scr.Size()
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if c := scr.Cell(x, y); !paletteColour(c.Bg) || !paletteColour(c.Fg) {
				exact++
			}
		}
	}
	if exact > 0 {
		t.Fatalf("%d cells still use colours outside the 256-colour palette", exact)
	}
	tm.Press("f8")
	chromeStatusHas(tm, theme.NewRegistry().Next(chromeDark).Name)
	tm.Press("f10")
	tm.WaitFor("Open Recent")
	tm.Press("esc")
	tm.Type("works")
	tm.ExpectText("works# Long file")
}

func paletteColour(c rig.Color) bool {
	if c.Default {
		return true
	}
	cube := func(v uint8) bool {
		for _, level := range []uint8{0, 95, 135, 175, 215, 255} {
			if v == level {
				return true
			}
		}
		return false
	}
	if cube(c.R) && cube(c.G) && cube(c.B) {
		return true
	}
	gray := c.R == c.G && c.G == c.B && c.R >= 8 && (c.R-8)%10 == 0
	return gray || basicColour(c)
}

func basicColour(c rig.Color) bool {
	for _, v := range []uint8{c.R, c.G, c.B} {
		if v != 0 && v != 128 && v != 192 && v != 255 && v != 205 && v != 229 && v != 127 && v != 92 && v != 238 {
			return false
		}
	}
	return true
}

func TestThemeSixteenColourTerminalStillRenders(t *testing.T) {
	t.Parallel()
	dir := sampleVault(t)
	tm := start(t, launch{dir: dir, args: []string{"Long.md"}, env: []string{"COLORTERM=", "TERM=xterm"}})
	tm.WaitFor("# Long file")
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("f10")
	tm.WaitFor("Open Recent")
	tm.Press("esc")
	tm.ExpectNoText("Open Recent")
	tm.Press("f8", "f8")
	tm.Type("sixteen ")
	tm.ExpectText("sixteen # Long file")
	tm.Press("ctrl+s")
	tm.ExpectText("Saved Long.md")
	if got := readFile(t, filepath.Join(dir, "Long.md")); !strings.HasPrefix(got, "sixteen # Long file\n") {
		t.Fatalf("file starts with %q", got[:30])
	}
	quit(t, tm)
}
