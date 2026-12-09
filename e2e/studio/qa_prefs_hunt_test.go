package studio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func qaPrefsConfigPath(tm *rig.Term) string { return filepath.Join(tm.ConfigDir(), "config.toml") }

func TestQAPrefsPluginOptionsAreEditableAndApplyLive(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsPage(tm, "Editor", "Auto-pair brackets and quotes")
	prefsRowHas(tm, "Auto-pair brackets and quotes", "[✓]")
	x, y := find(t, tm.Screen(), "Auto-pair brackets and quotes")
	tm.DoubleClick(x, y)
	prefsRowHas(tm, "● Auto-pair brackets and quotes", "[ ]")
	prefsWaitConfig(tm, "[plugins.mdedit]\nauto_pair = false\nenabled = true")

	prefsPage(tm, "Plugins", "Plugin options")
	tm.Press("right")
	prefsSearch(tm, "plugins.mathlines.max_decimals", "Mathlines: Decimal places")
	prefsRowHas(tm, "Mathlines: Decimal places", "‹ 2 ›")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("99")
	tm.Press("enter")
	tm.WaitFor("plugins.mathlines.max_decimals = 99 is out of range 0..10; using 10")
	prefsRowHas(tm, "● Mathlines: Decimal places", "‹ 10 ›")
	prefsWaitConfig(tm, "max_decimals = 10")
	tm.Press("right")
	prefsRowHas(tm, "Mathlines: Decimal places", "‹ 10 ›")
	tm.Press("ctrl+r")
	prefsRowHas(tm, "Mathlines: Decimal places", "‹ 2 ›")
	qaPrefsConfigLacks(t, tm, "max_decimals")

	prefsSearch(tm, "plugins.export.link_extension", "Export: Wikilink target")
	tm.Press("right")
	prefsRowHas(tm, "● Export: Wikilink target", "md")
	prefsWaitConfig(tm, `link_extension = "md"`)

	prefsSearch(tm, "plugins.grammar.detect", "Servers to detect")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("Local=http://127.0.0.1:9/v1, Other=http://127.0.0.1:8/v1")
	tm.Press("enter")
	prefsWaitConfig(tm, `detect = ["Local=http://127.0.0.1:9/v1", "Other=http://127.0.0.1:8/v1"]`)
	prefsClose(tm)

	tm.Type("(")
	tm.WaitFor("(---")
	tm.ExpectNoText("()---")
	config := configFile(t, tm)
	for _, kept := range []string{"auto_pair = false", `link_extension = "md"`, "Local=http://127.0.0.1:9/v1"} {
		if !strings.Contains(config, kept) {
			t.Fatalf("plugin option %q was lost by a later save:\n%s", kept, config)
		}
	}
}

func TestQAPrefsPluginOptionsReadHandWrittenValues(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[plugins.find]\nwrap = false\nhistory = 7\nfuture = \"kept\"\n\n[plugins.export]\nwrap = 60\n"})
	prefsPage(tm, "Plugins", "Plugin options")
	tm.Press("right")
	prefsSearch(tm, "plugins.find", "Find & Replace: Wrap around")
	prefsRowHas(tm, "● Find & Replace: Wrap around", "[ ]")
	prefsRowHas(tm, "● Find & Replace: History size", "‹ 7 ›")
	prefsRowHas(tm, "Find & Replace: Seed from cursor", "[✓]")
	tm.Press("space")
	prefsRowHas(tm, "Find & Replace: Wrap around", "[✓]")
	qaPrefsConfigLacks(t, tm, "wrap = false")
	config := configFile(t, tm)
	for _, kept := range []string{`future = "kept"`, "history = 7", "wrap = 60"} {
		if !strings.Contains(config, kept) {
			t.Fatalf("%q was lost when a sibling option changed:\n%s", kept, config)
		}
	}
}

func TestQAPrefsResetIsUndoableAndResetPageAsksFirst(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "date_format = \"02.01.2006\"\n\n[ui]\n\n[grammar]\napi_key = \"sk-secret\"\n\n[keybindings]\n\"edit.insert-date\" = [\"f4\"]\n"})
	prefsSearch(tm, "grammar.api_key", "API key")
	prefsRowHas(tm, "● API key", "*********")
	tm.Press("ctrl+r")
	tm.WaitFor("Back to the default. Ctrl+Z undoes this.")
	prefsRowHas(tm, "API key", "not set")
	qaPrefsConfigLacks(t, tm, "sk-secret")
	tm.Press("ctrl+z")
	tm.WaitFor("Restored the value from before the reset.")
	prefsRowHas(tm, "● API key", "*********")
	prefsWaitConfig(tm, `api_key = "sk-secret"`)

	prefsDateBinding(tm)
	prefsRowHas(tm, "● "+prefsDateRow, "F4")
	tm.ClickText("Reset")
	prefsRowHas(tm, prefsDateRow, "Alt+D")
	tm.Press("ctrl+z")
	prefsRowHas(tm, "● "+prefsDateRow, "F4")
	prefsWaitConfig(tm, `"edit.insert-date" = ["f4"]`)

	tm.Press("esc")
	tm.WaitFor(prefsPlaceholder)
	prefsPage(tm, "Editor", "Date format")
	tm.Press("tab", "tab", "tab")
	tm.WaitFor("Left/Right button")
	tm.Press("left", "left", "enter")
	tm.WaitFor("Return every setting on the Editor page to its default?")
	tm.Press("enter")
	tm.WaitGone("Return every setting")
	prefsRowHas(tm, "● Date format", "02.01.2006")
	if !strings.Contains(configFile(t, tm), `date_format = "02.01.2006"`) {
		t.Fatal("the default Cancel button of the reset confirmation reset the page")
	}
}

func TestQAPrefsClearingTheSearchReturnsToTheRowYouLeft(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Rows: 20})
	prefsPage(tm, "Keyboard", "Deck: Delete Slide")
	tm.Press("right", "end")
	s := tm.WaitFor("View: Zen Mode")
	last := strings.TrimSpace(s.Line(func() int { _, y := find(t, s, "View: Zen Mode"); return y }()))
	_, y := find(t, s, "View: Zen Mode")
	tm.Type("tab width")
	tm.WaitFor("Columns per indentation level")
	tm.Press("esc")
	s = tm.WaitFor("View: Zen Mode")
	if _, now := find(t, s, "View: Zen Mode"); now != y {
		t.Fatalf("the list scrolled from row %d to %d after clearing the search", y, now)
	}
	tm.Press("down")
	tm.WaitFor("Enter rebind")
	if got := strings.TrimSpace(tm.Screen().Line(y)); got != last {
		t.Fatalf("selection moved off the last row: %q, want %q", got, last)
	}
	tm.ExpectText("view.zen")
}

func TestQAPrefsStaleNumberErrorClearsWhenTypingAgain(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsSearch(tm, "editor.tab_width", "Tab width")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Press("backspace", "enter")
	tm.WaitFor("Enter a whole number")
	tm.Type("6")
	tm.WaitGone("Enter a whole number")
	tm.Press("backspace", "enter")
	tm.WaitFor("Enter a whole number")
	tm.Paste("8")
	tm.WaitGone("Enter a whole number")
	tm.Press("enter")
	prefsRowHas(tm, "Tab width", "‹ 8 ›")
	tm.WaitFor("Spaces: 8")
}

func TestQAPrefsThemeKeysWorkBehindTheDialogAndShowLive(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsRowHas(tm, "Colour theme", "Rainbow Dark")
	tm.Press("f8")
	prefsRowHas(tm, "● Colour theme", "Progress Pride Dark")
	tm.WaitFor("◐ Progress Pride Dark")
	prefsWaitConfig(tm, `theme = "progress-dark"`)
	tm.Press("shift+f8")
	prefsRowHas(tm, "Colour theme", "Rainbow Dark")
	tm.ExpectText(prefsFooterHint)
}

func TestQAPrefsBrokenConfigIsKeptUntilTheUserReplacesIt(t *testing.T) {
	t.Parallel()
	broken := "[ui]\nreduced_motion = true\n\n[editor\ntab_width = 2\n"
	tm := prefsStart(t, harness.Launch{Config: broken})
	tm.WaitFor("config.toml:5: invalid")
	prefsShow(tm)
	prefsSearch(tm, "editor.tab_width", "Tab width")
	prefsRowHas(tm, "Tab width", "‹ 4 ›")
	tm.Press("right")
	tm.WaitFor("Settings Not Saved")
	tm.ExpectText("config.toml has a syntax error on line 5")
	tm.Press("enter")
	tm.WaitGone("Settings Not Saved")
	prefsRowHas(tm, "Tab width", "‹ 5 ›")
	tm.WaitFor("Not saved: config.toml has a syntax error on line 5")
	tm.Press("right", "right")
	prefsRowHas(tm, "Tab width", "‹ 7 ›")
	tm.ExpectNoText("Settings Not Saved")
	if got := configFile(t, tm); !strings.HasSuffix(got, broken) {
		t.Fatalf("the broken file was rewritten without consent:\n%s", got)
	}

	prefsClose(tm)
	prefsShow(tm)
	prefsSearch(tm, "editor.tab_width", "Tab width")
	tm.Press("left")
	tm.WaitFor("Settings Not Saved")
	tm.Press("left", "left", "enter")
	tm.WaitFor("Settings saved; the old file is config.toml.broken")
	prefsWaitConfig(tm, "tab_width = 6")
	tm.ExpectNoText("Not saved: ")
	if kept := harness.ReadFile(t, qaPrefsConfigPath(tm)+".broken"); !strings.HasSuffix(kept, broken) {
		t.Fatalf("the broken file was not kept aside:\n%s", kept)
	}
}

func TestQAPrefsHandEditsMadeWhileTheDialogIsOpenSurviveTheNextSave(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsSearch(tm, "editor.line_numbers", "Line numbers")
	tm.Press("space")
	prefsWaitConfig(tm, "line_numbers = false")
	path := qaPrefsConfigPath(tm)
	edited := strings.Replace(harness.ReadFile(t, path), "scroll_speed = 3", "scroll_speed = 9", 1) + "\n[mine]\nnote = \"hand written\"\n"
	if err := os.WriteFile(path, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}
	tm.Press("space")
	prefsWaitConfig(tm, "line_numbers = true")
	config := configFile(t, tm)
	for _, kept := range []string{"scroll_speed = 9", "[mine]", `note = "hand written"`} {
		if !strings.Contains(config, kept) {
			t.Fatalf("the hand edit %q was overwritten by the next save:\n%s", kept, config)
		}
	}
	prefsSearch(tm, "editor.scroll_speed", "Scroll speed")
	tm.Press("right")
	prefsWaitConfig(tm, "scroll_speed = 4")
}

func TestQAPrefsMouseOffStopsMouseReportingAndKeysStillWork(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsPage(tm, "Editor", "Mouse support")
	x, y := find(t, tm.Screen(), "Mouse support")
	tm.Click(x, y)
	tm.Press("space")
	prefsRowHas(tm, "● Mouse support", "[ ]")
	tm.WaitForFunc("mouse reporting to stop", func(s *rig.Screen) bool { return s.Mouse == rig.MouseOff })
	tm.Press("down", "right")
	prefsRowHas(tm, "Scroll speed", "‹ 4 ›")
	tm.Press("up", "space")
	tm.WaitForFunc("mouse reporting to resume", func(s *rig.Screen) bool { return s.Mouse != rig.MouseOff })
	tm.ClickText("Close")
	tm.WaitGone(prefsFooterHint)
}

func TestQAPrefsEditorSettingsApplyToTheDocumentBehind(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Args: []string{"Long.md"}})
	dark := builtinTheme("rainbow-dark")
	set := func(key, label string, presses ...string) {
		prefsSearch(tm, key, label)
		tm.Press(presses...)
	}
	set("editor.soft_tabs", "Indent with spaces", "space")
	tm.WaitFor("Tabs: 4")
	set("editor.show_whitespace", "Show whitespace", "space")
	tm.WaitFor("#·")
	set("editor.show_whitespace", "Show whitespace", "space")
	tm.WaitGone("#·")
	set("spell.enabled", "Check spelling", "space")
	tm.WaitGone("Spelling:")
	set("grammar.enabled", "Check grammar", "space")
	tm.WaitFor("Grammar: basic")
	set("editor.scroll_speed", "Scroll speed", "right", "right", "right", "right")
	prefsRowHas(tm, "Scroll speed", "‹ 7 ›")
	set("ui.cursor_shape", "Cursor shape", "right", "right")
	prefsRowHas(tm, "Cursor shape", "Underline")
	set("ui.cursor_blink", "Blinking cursor", "space")
	set("editor.highlight_current_line", "Highlight current line", "space")
	prefsWaitConfig(tm, "highlight_current_line = false")
	prefsClose(tm)

	s := tm.WaitForFunc("an underline cursor that does not blink", func(s *rig.Screen) bool {
		return s.CursorVisible && s.CursorShape == rig.CursorUnderline && !s.CursorBlink
	})
	tm.ExpectCellBg(s.Cursor.X+20, s.Cursor.Y, rigColor(dark.Style(theme.EditorBG).BG))
	tm.Wheel(s.Cursor.X+20, s.Cursor.Y+3, 1)
	tm.WaitForFunc("one wheel notch to scroll seven lines", func(s *rig.Screen) bool {
		return strings.Contains(s.Line(2), "   8 ")
	})

	tm.Press("ctrl+home", "tab")
	tm.Press("ctrl+s")
	waitFile(tm, filepath.Join(tm.Dir(), "Long.md"), "\t")
}

func TestQAPrefsDropdownStaysInsideAShortDialog(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Cols: 80, Rows: 11})
	tm.Press("right", "down", "down")
	tm.WaitFor("How the text cursor is drawn")
	tm.Press("enter")
	s := tm.WaitFor("Underline")
	for _, option := range []string{"Bar", "Block", "Underline"} {
		if !s.Contains(option) {
			t.Fatalf("the dropdown hides %q in a short dialog:\n%s", option, s.Text())
		}
	}
	tm.Press("down", "enter")
	prefsWaitConfig(tm, `cursor_shape = "block"`)
	tm.WaitGone("Underline")
}

func TestQAPrefsKeysActOnTheSelectedRowAfterTheListWasWheeledAway(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsPage(tm, "Keyboard", "Deck: Delete Slide")
	tm.Press("right")
	tm.WaitFor("Enter rebind")
	x, y := find(t, tm.Screen(), "Deck: Delete Slide")
	tm.Wheel(x, y, 200)
	tm.WaitGone("Deck: Delete Slide")
	tm.Press("enter")
	s := tm.WaitFor("Press the new key for Deck: Delete Slide")
	if line := qaPrefsLine(s, "Deck: Delete Slide  "); !strings.Contains(line, "press a key…") {
		t.Fatalf("the row being rebound is not on screen:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone("press a key…")
}

func TestQAPrefsPageDownCommitsAnEditAndMovesOn(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Rows: 20})
	prefsPage(tm, "Appearance", "Sidebar width")
	x, y := find(t, tm.Screen(), "‹ 28 ›")
	tm.Click(x+2, y)
	tm.WaitFor("Enter save")
	tm.Press("ctrl+a")
	tm.Type("31")
	tm.Press("pgup")
	tm.WaitGone("Enter save")
	prefsRowHas(tm, "● Sidebar width", "‹ 31 ›")
	prefsWaitConfig(tm, "width = 31")
	tm.WaitFor("Applies at once")
}

func TestQAPrefsKeyboardPageFindsCommandsByTheirKey(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsPage(tm, "Keyboard", "Deck: Delete Slide")
	tm.Press("right")
	tm.WaitFor("Enter rebind")
	tm.Type("ctrl+s")
	s := tm.WaitFor("File: Save  ")
	if s.Contains("Deck: Delete Slide") || s.Contains("press a key…") {
		t.Fatalf("typing a key name did not filter the list:\n%s", s.Text())
	}
	if line := qaPrefsLine(s, "File: Save  "); !strings.Contains(line, "Ctrl+S") {
		t.Fatalf("the match does not show its key: %q", line)
	}
	tm.Press("esc")
	tm.WaitFor("Deck: Delete Slide")
}

func TestQAPrefsLetterStyleDateFormatIsExplainedWithTheLayoutToType(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsSearch(tm, "date_format", "Date format")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("DD/MM/YYYY")
	tm.Press("enter")
	s := tm.WaitFor(`"02/01/2006");`)
	if !s.Contains("is not a Go time layout (write the reference date") {
		t.Fatalf("the rejection is not explained:\n%s", s.Text())
	}
	prefsRowHas(tm, "Date format", "2006-01-02")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("02/01/2006")
	tm.Press("enter")
	tm.WaitGone("is not a Go time layout")
	prefsRowHas(tm, "● Date format", "02/01/2006")
	prefsWaitConfig(tm, `date_format = "02/01/2006"`)
}

func TestQAPrefsAutosaveOnFocusChangeSavesWhenTheWindowLosesFocus(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[autosave]\nmode = \"off\"\n"})
	prefsSearch(tm, "autosave.mode", "Autosave")
	tm.Press("left")
	prefsRowHas(tm, "● Autosave", "On focus change")
	prefsWaitConfig(tm, `mode = "on-focus-change"`)
	prefsClose(tm)
	tm.Type("unfocused ")
	tm.WaitFor("unfocused ---")
	readme := filepath.Join(tm.Dir(), "README.md")
	if strings.Contains(harness.ReadFile(t, readme), "unfocused") {
		t.Fatal("the file was saved before the window lost focus")
	}
	tm.Blur()
	waitFile(tm, readme, "unfocused ---")
}
