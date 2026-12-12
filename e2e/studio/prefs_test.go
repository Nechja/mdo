package studio

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const (
	prefsFooterHint  = "Open as Text"
	prefsPlaceholder = "Search settings, shortcuts and plugins"
)

func prefsStart(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	if l.Args == nil {
		l.Args = []string{"README.md"}
	}
	tm := start(t, l)
	tm.WaitFor("README.md")
	return tm
}

func prefsShow(tm *rig.Term) {
	tm.Press("shift+f9")
	tm.WaitFor(prefsPlaceholder)
}

func prefsOpen(t testing.TB, l harness.Launch) *rig.Term {
	t.Helper()
	tm := prefsStart(t, l)
	prefsShow(tm)
	return tm
}

func prefsSearch(tm *rig.Term, query, expect string) {
	tm.Press("ctrl+f", "ctrl+a")
	tm.Type(query)
	tm.WaitFor(expect)
	tm.Press("enter")
}

func prefsClose(tm *rig.Term) {
	tm.Press("ctrl+f", "ctrl+a", "backspace")
	tm.WaitFor(prefsPlaceholder)
	tm.Press("esc")
	tm.WaitGone(prefsFooterHint)
}

func prefsPage(tm *rig.Term, title, expect string) {
	tm.ClickText(title)
	tm.WaitFor(expect)
}

func prefsKeyboardPage(t testing.TB, tm *rig.Term) (firstRow string) {
	t.Helper()
	tm.ClickText("Keyboard")
	tm.WaitForFunc("the Keyboard page's command rows", func(s *rig.Screen) bool {
		_, y, ok := s.Find("Appearance")
		if !ok {
			return false
		}
		if !strings.Contains(s.Line(y), "Keymap preset") {
			return false
		}
		parts := strings.Split(s.Line(y+1), "│")
		for i, part := range parts {
			if strings.Contains(part, "Editor") && i+1 < len(parts) {
				firstRow = strings.TrimSpace(parts[i+1])
				if cut := strings.Index(firstRow, "  "); cut > 0 {
					firstRow = firstRow[:cut]
				}
				return strings.Contains(firstRow, ": ")
			}
		}
		return false
	})
	return firstRow
}

func prefsRowHas(tm *rig.Term, label, value string) {
	tm.WaitForFunc(label+" to show "+value, func(s *rig.Screen) bool {
		for _, line := range s.Lines() {
			if strings.Contains(line, label) && strings.Contains(line, value) {
				return true
			}
		}
		return false
	})
}

func prefsWaitConfig(tm *rig.Term, want string) {
	waitFile(tm, filepath.Join(tm.ConfigDir(), "config.toml"), want)
}

func TestPrefsOpensFromKeyTheFileMenuAndPalette(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	tm.ExpectText("Preferences")
	tm.ExpectText("Colour theme")
	tm.Press("esc")
	tm.WaitGone(prefsFooterHint)

	clickMenu(t, tm, "Preferences")
	s := tm.WaitFor("Preferences…")
	_, y := find(t, s, "Preferences…")
	key := "Shift+F9"
	if s.KittyKeyboard != 0 {
		key = "Ctrl+,"
	}
	if !strings.Contains(s.Line(y), key) {
		t.Fatalf("the File menu does not show %s: %q", key, s.Line(y))
	}
	tm.ClickText("Preferences…")
	tm.WaitFor(prefsPlaceholder)
	tm.ClickText("Close")
	tm.WaitGone(prefsFooterHint)
	for menu, last := range map[string]string{"Edit": "Change Indentation", "Tools": "Document Statistics"} {
		clickMenu(t, tm, menu)
		if s := tm.WaitFor(last); s.Contains("Preferences…") {
			t.Fatalf("Preferences… lives in the File menu only, the %s menu repeats it:\n%s", menu, s.Text())
		}
		tm.Press("esc")
		tm.WaitGone(last)
	}

	runFromPalette(tm, "Preferences")
	tm.WaitFor(prefsPlaceholder)
	tm.Press("tab", "tab", "tab")
	tm.Press("right", "right", "enter")
	tm.WaitGone(prefsFooterHint)
	harness.Quit(t, tm)
}

func TestPrefsOpensWithCtrlCommaOnKitty(t *testing.T) {
	t.Parallel()
	tm := prefsStart(t, harness.Launch{Keyboard: rig.KeyboardKitty})
	tm.Press("ctrl+,")
	tm.WaitFor(prefsPlaceholder)
	tm.Press("esc")
	tm.WaitGone(prefsFooterHint)
	clickMenu(t, tm, "Preferences")
	s := tm.WaitFor("Preferences…")
	_, y := find(t, s, "Preferences…")
	if !strings.Contains(s.Line(y), "Shift+F9") {
		t.Fatalf("File menu should lead with the key every terminal sends: %q", s.Line(y))
	}
}

func TestPrefsToggleAppliesLiveAndKeepsUnknownKeys(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[editor]\nfuture_knob = \"keep me\"\n\n[custom]\nfoo = \"bar\"\n"})
	tm.ExpectText("1  ---")
	prefsSearch(tm, "line_numbers", "Line numbers")
	prefsRowHas(tm, "Line numbers", "[✓]")
	tm.Press("space")
	prefsRowHas(tm, "Line numbers", "[ ]")
	tm.WaitGone("1  ---")
	prefsWaitConfig(tm, "line_numbers = false")
	config := configFile(t, tm)
	for _, kept := range []string{`future_knob = "keep me"`, "[custom]", `foo = "bar"`} {
		if !strings.Contains(config, kept) {
			t.Fatalf("unknown key %q was lost:\n%s", kept, config)
		}
	}

	s := tm.Screen()
	x, y := find(t, s, "[ ]")
	tm.Click(x+1, y)
	prefsRowHas(tm, "Line numbers", "[✓]")
	tm.WaitFor("1  ---")
	prefsWaitConfig(tm, "line_numbers = true")

	tm.Press("enter")
	prefsRowHas(tm, "Line numbers", "[ ]")
	prefsClose(tm)
	tm.ExpectNoText("1  ---")
	harness.Quit(t, tm)
	if config := configFile(t, tm); !strings.Contains(config, `foo = "bar"`) || !strings.Contains(config, "line_numbers = false") {
		t.Fatalf("config after quit:\n%s", config)
	}
}

func TestPrefsNumberStepperClampsTypesAndPersists(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	before, _ := find(t, tm.Screen(), "1  ---")
	prefsSearch(tm, "sidebar.width", "Sidebar width")
	prefsRowHas(tm, "Sidebar width", "‹ 28 ›")
	tm.Press("right", "right")
	prefsRowHas(tm, "Sidebar width", "‹ 30 ›")
	prefsWaitConfig(tm, "width = 30")
	tm.WaitForFunc("the sidebar to grow by two columns", func(s *rig.Screen) bool {
		x, _, ok := s.Find("1  ---")
		return ok && x == before+2
	})
	tm.Press("left")
	prefsRowHas(tm, "Sidebar width", "‹ 29 ›")

	prefsSearch(tm, "tab_width", "Tab width")
	for range 6 {
		tm.Press("left")
	}
	prefsRowHas(tm, "Tab width", "‹ 1 ›")
	prefsWaitConfig(tm, "tab_width = 1")

	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("abc")
	tm.Press("enter")
	tm.WaitFor("Enter a whole number")
	tm.Press("ctrl+a")
	tm.Type("99")
	tm.Press("enter")
	tm.WaitFor("editor.tab_width = 99 is out of range 1..16; using 16")
	prefsRowHas(tm, "Tab width", "‹ 16 ›")
	prefsWaitConfig(tm, "tab_width = 16")

	s := tm.Screen()
	x, y := find(t, s, "‹ 16 ›")
	tm.Click(x, y)
	prefsRowHas(tm, "Tab width", "‹ 15 ›")
	tm.Click(x+5, y)
	tm.Click(x+5, y)
	prefsRowHas(tm, "Tab width", "‹ 16 ›")
	tm.ExpectText("Spaces: 16")

	prefsSearch(tm, "wrap_column", "Wrap column")
	prefsRowHas(tm, "Wrap column", "‹ 0 ›")
	tm.Press("right")
	prefsRowHas(tm, "Wrap column", "‹ 20 ›")
	tm.Press("left")
	prefsRowHas(tm, "Wrap column", "‹ 0 ›")
	prefsWaitConfig(tm, "wrap_column = 0")
}

func TestPrefsEnumDropdownCyclesAndAppliesTheme(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	tm.ExpectText("▤ Files")
	prefsSearch(tm, "ui.icons", "Icon set")
	tm.Press("enter")
	tm.WaitFor("Nerd Font")
	tm.Press("esc")
	tm.WaitGone("  Nerd Font")
	tm.ExpectText("▤ Files")
	tm.Press("enter")
	tm.WaitFor("Nerd Font")
	tm.Press("down", "down", "enter")
	tm.WaitFor("= Files")
	prefsRowHas(tm, "Icon set", "ASCII v")
	prefsWaitConfig(tm, `icons = "ascii"`)
	tm.Press("right")
	tm.WaitFor("▤ Files")
	prefsRowHas(tm, "Icon set", "Unicode")
	prefsWaitConfig(tm, `icons = "unicode"`)

	prefsSearch(tm, "colour theme", "Colour theme")
	tm.Press("enter")
	tm.WaitFor("Trans Light")
	tm.ClickText("Trans Light")
	prefsRowHas(tm, "Colour theme", "Trans Light")
	prefsWaitConfig(tm, `theme = "trans-light"`)
	light := builtinTheme("trans-light")
	x, y := find(t, tm.Screen(), "Colour theme")
	tm.ExpectCellBg(x, y, rigColor(light.Style(theme.PickerItemSelected).BG))
	tm.ExpectCellFg(x, y, rigColor(light.Style(theme.PickerItemSelected).FG))
	tm.Press("left")
	tm.WaitForFunc("the previous theme", func(s *rig.Screen) bool { return !strings.Contains(s.Text(), "Trans Light  ") })
}

func TestPrefsTextFieldValidatesAndDrivesInsertDate(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsSearch(tm, "date_format", "Date format")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("zzz")
	tm.Press("esc")
	prefsRowHas(tm, "Date format", "YYYY-MM-DD")
	tm.ExpectNoText("zzz")

	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("nonsense")
	tm.Press("enter")
	tm.WaitFor("Not a date format. Try YYYY-MM-DD")
	tm.Press("esc")
	prefsRowHas(tm, "Date format", "YYYY-MM-DD")

	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("02.01.2006 [x]")
	tm.Press("enter")
	prefsRowHas(tm, "Date format", "02.01.2006 [x]")
	prefsWaitConfig(tm, `date_format = "02.01.2006 [x]"`)
	tm.ExpectText("Default: YYYY-MM-DD")
	prefsClose(tm)
	tm.Press("alt+d")
	tm.WaitFor(time.Now().Format("02.01.2006 [x]") + "---")
}

func TestPrefsPathFieldCompletesInsideTheVault(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsSearch(tm, "notes.folder", "Folder for new notes")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("jo")
	tm.Press("tab")
	tm.WaitFor("journal")
	tm.Press("enter")
	prefsWaitConfig(tm, `folder = "journal"`)

	prefsSearch(tm, "notes.template", "Note template")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("R")
	tm.Press("tab")
	tm.WaitFor("README.md  Roadmap.md")
	tm.Type("o")
	tm.Press("tab", "enter")
	prefsWaitConfig(tm, `template = "Roadmap.md"`)

	prefsSearch(tm, "vault.ignore", "Folders and files to skip")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("drafts/**, , *.tmp")
	tm.Press("enter")
	prefsWaitConfig(tm, `ignore = ["drafts/**", "*.tmp"]`)
}

func TestPrefsResetSettingAndResetPage(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[editor]\ntab_width = 8\nsoft_wrap = false\nshow_whitespace = true\n"})
	tm.ExpectText("Spaces: 8")
	prefsSearch(tm, "tab_width", "Tab width")
	prefsRowHas(tm, "● Tab width", "‹ 8 ›")
	tm.ExpectText("Default: 4")
	tm.Press("ctrl+r")
	prefsRowHas(tm, "Tab width", "‹ 4 ›")
	tm.ExpectNoText("● Tab width")
	prefsWaitConfig(tm, "tab_width = 4")
	tm.ExpectNoText("Spaces: 8")

	prefsSearch(tm, "soft_wrap", "Word wrap")
	prefsRowHas(tm, "● Word wrap", "[ ]")
	tm.ClickText("Reset to default")
	prefsRowHas(tm, "Word wrap", "[✓]")
	prefsWaitConfig(tm, "soft_wrap = true")

	tm.Press("ctrl+f", "ctrl+a", "backspace")
	tm.WaitFor(prefsPlaceholder)
	prefsPage(tm, "Editor", "Show whitespace")
	prefsRowHas(tm, "● Show whitespace", "[✓]")
	tm.ClickText("Reset page")
	tm.WaitFor("Return every setting on the Editor page to its default?")
	tm.Press("esc")
	tm.WaitGone("Return every setting")
	prefsRowHas(tm, "● Show whitespace", "[✓]")
	tm.ClickText("Reset page")
	tm.WaitFor("Return every setting on the Editor page to its default?")
	tm.Press("left", "enter")
	prefsRowHas(tm, "Show whitespace", "[ ]")
	tm.ExpectNoText("● Show whitespace")
	prefsWaitConfig(tm, "show_whitespace = false")
}

func TestPrefsSearchFiltersAcrossPages(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	tm.Type("wrap")
	s := tm.WaitFor("View: Word Wrap")
	for _, want := range []string{"Editor", "Word wrap", "Wrap column", "Keyboard", "Alt+Z"} {
		if !s.Contains(want) {
			t.Fatalf("search results lack %q:\n%s", want, s.Text())
		}
	}
	if s.Contains("Tab width") || s.Contains("Reset page") {
		t.Fatalf("search shows unrelated rows:\n%s", s.Text())
	}
	tm.Type("zzzz")
	tm.WaitFor("Nothing matches “wrapzzzz”")
	tm.Press("esc")
	tm.WaitFor(prefsPlaceholder)
	tm.ExpectText("Colour theme")
	tm.ExpectText("Reset page")

	tm.Type("reading time")
	tm.WaitFor("Word Count")
	tm.Press("down")
	tm.WaitFor("Changes apply after a restart")
	tm.Paste("x")
	tm.WaitFor("Nothing matches “reading timex”")
	tm.Press("esc", "esc")
	tm.WaitGone(prefsFooterHint)
}

func TestPrefsOpenConfigButtonOpensTheFile(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	tm.ClickText("Open as Text")
	tm.WaitGone(prefsPlaceholder)
	tm.WaitFor("config.toml ×")
	tm.ExpectText("reduced_motion = true")

	prefsShow(tm)
	prefsPage(tm, "Files & Autosave", "Autosave delay")
	tm.ExpectText(filepath.ToSlash(filepath.Join(tm.ConfigDir(), "config.toml"))[:20])
	tm.Press("right", "end", "enter")
	tm.WaitGone(prefsPlaceholder)
	harness.Quit(t, tm)
}

func TestPrefsAutosaveModeSavesAfterTheDelay(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[autosave]\nmode = \"off\"\n"})
	prefsPage(tm, "Files & Autosave", "Autosave delay")
	tm.Press("right")
	tm.Press("right")
	prefsRowHas(tm, "Autosave", "After a delay")
	tm.Press("down")
	for range 5 {
		tm.Press("left")
	}
	prefsRowHas(tm, "Autosave delay", "‹ 250 ›")
	prefsWaitConfig(tm, `mode = "after-delay"`)
	prefsWaitConfig(tm, "delay_ms = 250")
	prefsClose(tm)
	tm.Type("autosaved words ")
	waitFile(tm, filepath.Join(tm.Dir(), "README.md"), "autosaved words ")
}

func TestPrefsTinyTerminalAndResizeWhileOpen(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Cols: 60, Rows: 16})
	s := tm.Screen()
	for _, want := range []string{"Appearance", "Plugins", "Colour theme", "Close", "Reset page"} {
		if !s.Contains(want) {
			t.Fatalf("60x16 dialog lacks %q:\n%s", want, s.Text())
		}
	}
	tm.SnapshotPNG("tiny")
	tm.Press("right", "down", "down", "down", "down")
	tm.WaitFor("Blink the editor cursor")
	tm.Press("space")
	prefsWaitConfig(tm, "cursor_blink = false")
	tm.Press("down", "down", "down", "down", "down", "down", "down", "down")
	tm.WaitFor("Open Theme Studio…")
	tm.SnapshotPNG("tiny-scrolled")

	tm.Resize(120, 36)
	tm.WaitFor("Tab areas")
	tm.ExpectText("Open Theme Studio…")
	tm.Resize(44, 12)
	tm.WaitForFunc("the dialog to shrink", func(s *rig.Screen) bool {
		cols, _ := s.Size()
		return cols == 44 && s.Contains("Close") && s.Contains("Appearance")
	})
	tm.SnapshotPNG("smallest")
	tm.Resize(60, 16)
	tm.WaitFor("Reset page")
	tm.Press("esc")
	tm.WaitGone("Reset page")
	harness.Quit(t, tm)
}

func TestPrefsLightThemeAsciiIconsAndCellColours(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "theme = \"lesbian-light\"\n\n[ui]\n", Env: []string{"MDO_ICONS=ascii"}})
	light := builtinTheme("lesbian-light")
	s := tm.Screen()
	if strings.ContainsAny(s.Region(12, 3, 96, 30).Text(), "✓●‹›⌄▤◐") {
		t.Fatalf("ascii icons leaked unicode glyphs:\n%s", s.Text())
	}
	x, y := find(t, s, "Appearance")
	tm.ExpectCellBg(x, y, rigColor(light.Style(theme.PickerItemSelected).BG))
	tm.ExpectCellFg(x, y, rigColor(light.Style(theme.PickerItemSelected).FG))
	x, y = find(t, s, "Icon set")
	tm.ExpectCellBg(x, y, rigColor(light.Style(theme.PickerItem).BG))
	tm.ExpectCellFg(x, y, rigColor(light.Style(theme.PickerItem).FG))

	tm.Press("right", "down", "down", "down", "down")
	tm.WaitFor("Blink the editor cursor")
	s = tm.Screen()
	x, y = find(t, s, "Blinking cursor")
	tm.ExpectCellBg(x, y, rigColor(light.Style(theme.PickerItemSelected).BG))
	bx, by := find(t, s.Region(0, y, 120, 1), "[x]")
	check := tm.Screen().Cell(bx+1, y+by)
	if check.Fg != rigColor(light.Style(theme.PickerMatch).FG) || !check.Bold {
		t.Fatalf("check mark is %v bold=%v, want the picker match colour in bold", check.Fg, check.Bold)
	}
	x, y = find(t, s, "Appearance")
	tm.ExpectCellBg(x, y, rigColor(light.Style(theme.Selection).BG))
	tm.SnapshotPNG("light-ascii")

	prefsSearch(tm, "date_format", "Date format")
	s = tm.Screen()
	x, y = find(t, s, "YYYY-MM-DD")
	tm.ExpectCellBg(x, y, rigColor(light.Style(theme.Input).BG))
	tm.Press("tab")
	s = tm.WaitFor("Reset to default")
	x, y = find(t, s, "Reset to default")
	tm.ExpectCellBg(x, y, rigColor(light.Style(theme.ButtonFocused).BG))
}

func TestPrefsMouseDrivesEveryControl(t *testing.T) {
	t.Parallel()
	tm := prefsStart(t, harness.Launch{})
	clickMenu(t, tm, "Preferences")
	tm.WaitFor("Preferences…")
	tm.ClickText("Preferences…")
	tm.WaitFor(prefsPlaceholder)

	prefsPage(tm, "Editor", "Tab width")
	x, y := find(t, tm.Screen(), "Word wrap")
	tm.DoubleClick(x, y)
	prefsRowHas(tm, "Word wrap", "[ ]")
	prefsWaitConfig(tm, "soft_wrap = false")

	prefsPage(tm, "Appearance", "Cursor shape")
	s := tm.Screen()
	_, y = find(t, s, "Cursor shape")
	x, _ = find(t, s.Region(0, y, 120, 1), "Bar")
	tm.Click(x, y)
	tm.WaitFor("Underline")
	tm.ClickText("Block")
	prefsRowHas(tm, "Cursor shape", "Block")
	prefsWaitConfig(tm, `cursor_shape = "block"`)
	tm.Click(x, y)
	tm.WaitFor("Underline")
	cx, cy := find(t, tm.Screen(), "Colour theme")
	tm.Click(cx, cy)
	tm.WaitGone("Underline")
	prefsRowHas(tm, "Cursor shape", "Block")

	prefsPage(tm, "Editor", "Date format")
	s = tm.Screen()
	x, y = find(t, s, "YYYY-MM-DD")
	tm.Click(x, y)
	tm.WaitFor("Enter save")
	tm.Press("ctrl+a")
	tm.Type("2006/01/02")
	tx, ty := find(t, tm.Screen(), "Tab width")
	tm.Click(tx, ty)
	prefsRowHas(tm, "Date format", "2006/01/02")
	prefsWaitConfig(tm, `date_format = "2006/01/02"`)

	first := prefsKeyboardPage(t, tm)
	tm.ExpectNoText("View: Zen Mode")
	lx, ly := find(t, tm.Screen(), first)
	tm.Wheel(lx, ly, 200)
	tm.WaitFor("View: Zen Mode")
	tm.ExpectNoText(first)
	tm.Wheel(lx, ly, -200)
	tm.WaitFor(first)
	ax, ay := find(t, tm.Screen(), "Appearance")
	tm.Wheel(ax, ay, 1)
	tm.WaitFor("Plugins")
	tm.WaitFor("Word Count")

	tm.ClickText("Close")
	tm.WaitGone(prefsFooterHint)
}
