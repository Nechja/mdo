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

const prefsDateRow = "Insert: Insert Date"

func prefsToday() string { return time.Now().Format("2006-01-02") }

func prefsDateBinding(tm *rig.Term) {
	prefsSearch(tm, "edit.insert-date", prefsDateRow)
}

func prefsCapture(tm *rig.Term, key string) {
	tm.Press("enter")
	tm.WaitFor("Press the new key for " + prefsDateRow)
	prefsFinishKey(tm, key)
}

func prefsFinishKey(tm *rig.Term, key string) {
	tm.Press(key)
	tm.WaitFor("press second key or Enter to finish")
	tm.Press("enter")
}

func TestPrefsRebindTakesEffectImmediatelyAndResets(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsDateBinding(tm)
	prefsRowHas(tm, prefsDateRow, "Alt+D")
	tm.Press("enter")
	tm.WaitFor("press a key…")
	tm.Press("esc")
	tm.WaitGone("press a key…")
	prefsRowHas(tm, prefsDateRow, "Alt+D")
	tm.ExpectText(prefsFooterHint)

	prefsCapture(tm, "f4")
	tm.WaitFor("F4 now runs Insert: Insert Date; works in every terminal")
	prefsRowHas(tm, "● "+prefsDateRow, "F4")
	tm.ExpectText("Default: Alt+D")
	prefsWaitConfig(tm, `"edit.insert-date" = ["f4"]`)
	prefsClose(tm)

	tm.Press("f4")
	tm.WaitFor(prefsToday() + "---")
	tm.Press("alt+d")
	tm.Type("ZZ")
	tm.WaitFor(prefsToday() + "ZZ---")
	clickMenu(t, tm, "Insert")
	s := tm.WaitFor("Insert Horizontal Rule")
	_, y := find(t, s, "Insert Date")
	if line := s.Line(y); !strings.Contains(line, "F4") || strings.Contains(line, "Alt+D") {
		t.Fatalf("Insert menu still shows the old key: %q", line)
	}
	tm.Press("esc")
	tm.WaitGone("Insert Horizontal Rule")

	prefsShow(tm)
	prefsDateBinding(tm)
	tm.Press("ctrl+r")
	prefsRowHas(tm, prefsDateRow, "Alt+D")
	tm.ExpectNoText("● " + prefsDateRow)
	tm.WaitForFunc("the override to leave config.toml", func(*rig.Screen) bool {
		return !strings.Contains(configFile(t, tm), `"edit.insert-date"`)
	})
	prefsClose(tm)
	tm.Press("f4", "alt+d")
	tm.WaitFor(prefsToday() + "ZZ" + prefsToday() + "---")
}

func TestPrefsRebindConflictOffersSwapKeepAndCancel(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsDateBinding(tm)

	prefsCapture(tm, "ctrl+s")
	s := tm.WaitFor("Ctrl+S already runs File: Save. It can take your old key in exchange.")
	for _, button := range []string{"Swap", "Keep both", "Cancel"} {
		if !s.Contains(button) {
			t.Fatalf("conflict prompt lacks the %s button:\n%s", button, s.Text())
		}
	}
	x, y := find(t, s, "Swap")
	tm.ExpectCellBg(x, y, rigColor(builtinTheme("rainbow-dark").Style(theme.ButtonFocused).BG))
	tm.Press("esc")
	tm.WaitFor("Nothing changed; Ctrl+S stays with File: Save")
	prefsRowHas(tm, prefsDateRow, "Alt+D")
	if strings.Contains(configFile(t, tm), "edit.insert-date") {
		t.Fatalf("cancelling wrote a binding:\n%s", configFile(t, tm))
	}

	prefsCapture(tm, "ctrl+s")
	tm.WaitFor("in exchange")
	tm.ClickText("Cancel")
	tm.WaitFor("Nothing changed")

	prefsCapture(tm, "ctrl+s")
	tm.WaitFor("in exchange")
	tm.Press("enter")
	tm.WaitFor("Ctrl+S now runs Insert: Insert Date")
	prefsRowHas(tm, prefsDateRow, "Ctrl+S")
	prefsWaitConfig(tm, `"edit.insert-date" = ["ctrl+s"]`)
	prefsWaitConfig(tm, `"file.save" = ["alt+d"]`)
	prefsSearch(tm, "file.save ", "File: Save")
	prefsRowHas(tm, "File: Save ", "Alt+D")
	prefsClose(tm)

	tm.Press("ctrl+s")
	tm.WaitFor(prefsToday() + "---")
	readme := filepath.Join(tm.Dir(), "README.md")
	if strings.Contains(harness.ReadFile(t, readme), prefsToday()+"---") {
		t.Fatal("Ctrl+S still saved the file after being rebound")
	}
	tm.Press("alt+d")
	waitFile(tm, readme, prefsToday()+"---")

	prefsShow(tm)
	prefsSearch(tm, "file.save-all", "File: Save All")
	tm.Press("enter")
	tm.WaitFor("Press the new key for File: Save All")
	prefsFinishKey(tm, "alt+d")
	tm.WaitFor("Alt+D already runs File: Save.")
	tm.ClickText("Keep both")
	tm.WaitFor("Alt+D is shared with File: Save")
	prefsWaitConfig(tm, `"file.save-all" = ["alt+d"]`)
	prefsWaitConfig(tm, `"file.save" = ["alt+d"]`)
}

func TestPrefsKeySharedAcrossScopesIsNotAConflict(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"Sheet.md": "| Item | Qty |\n|------|----:|\n| Pens |  12 |\n"})
	tm := prefsStart(t, harness.Launch{Dir: dir, Args: []string{"Sheet.md"}})
	tm.WaitFor("| Pens |")
	prefsShow(tm)
	prefsSearch(tm, "mathlines edit cell", "Mathlines: Edit Cell")
	prefsRowHas(tm, "Mathlines: Edit Cell", "F2")
	prefsDateBinding(tm)
	prefsCapture(tm, "f2")
	tm.WaitFor("F2 now runs Insert: Insert Date; works in every terminal; Mathlines: Edit Cell keeps it")
	tm.ExpectText("own view")
	tm.ExpectNoText("Keep both")
	prefsRowHas(tm, "● "+prefsDateRow, "F2")
	prefsWaitConfig(tm, `"edit.insert-date" = ["f2"]`)
	if strings.Contains(configFile(t, tm), "mathlines") {
		t.Fatalf("the grid command lost its key:\n%s", configFile(t, tm))
	}

	prefsSearch(tm, "mathlines edit cell", "Mathlines: Edit Cell")
	tm.Press("enter")
	tm.WaitFor("Press the new key for Mathlines: Edit Cell")
	prefsFinishKey(tm, "alt+a")
	tm.WaitFor("Alt+A now runs Mathlines: Edit Cell; works in every terminal; Mathlines: Open")
	tm.ExpectText("everywhere else")
	tm.Press("ctrl+r")
	prefsRowHas(tm, "Mathlines: Edit Cell", "F2")
	prefsClose(tm)

	tm.Press("ctrl+end", "f2")
	tm.WaitFor(prefsToday())
	tm.Press("ctrl+home", "down", "down", "alt+a")
	tm.WaitFor("fx Pens")
	tm.Press("right", "f2")
	tm.Type("5")
	tm.WaitFor("fx 125")
	if got := len(tm.Screen().FindAll(prefsToday())); got != 0 {
		t.Fatalf("F2 in the grid inserted a date %d times instead of editing the cell", got)
	}
	tm.Press("esc")
	tm.WaitFor("fx 12")

	prefsShow(tm)
	prefsDateBinding(tm)
	prefsCapture(tm, "ctrl+s")
	tm.WaitFor("Ctrl+S already runs File: Save.")
}

func TestPrefsSecondaryBindingRemoveAndRefusedKeys(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[keybindings]\n\"file.save-all\" = [\"ctrl+t ctrl+s\"]\n"})
	prefsDateBinding(tm)
	tm.Type("+")
	tm.WaitFor("Press another key for " + prefsDateRow)
	prefsFinishKey(tm, "f4")
	tm.WaitFor("F4 now runs")
	prefsRowHas(tm, prefsDateRow, "Alt+D, F4")
	prefsWaitConfig(tm, `"edit.insert-date" = ["alt+d", "f4"]`)

	tm.ClickText("Add key")
	tm.WaitFor("Press another key")
	prefsFinishKey(tm, "shift+f11")
	prefsRowHas(tm, prefsDateRow, "Alt+D, F4, Shift+F11")
	tm.Press("delete")
	prefsRowHas(tm, prefsDateRow, "Alt+D, F4")
	tm.ExpectNoText("F4, Shift+F11")
	prefsClose(tm)
	tm.Press("f4", "alt+d", "shift+f11")
	tm.WaitFor(prefsToday() + prefsToday() + "---")
	tm.ExpectNoText(prefsToday() + prefsToday() + prefsToday())

	prefsShow(tm)
	prefsDateBinding(tm)
	tm.ClickText("Remove key")
	prefsRowHas(tm, prefsDateRow, "Alt+D")
	tm.WaitForFunc("the override to equal the default again", func(*rig.Screen) bool {
		return !strings.Contains(configFile(t, tm), `"edit.insert-date"`)
	})
	tm.Press("backspace")
	prefsRowHas(tm, prefsDateRow, "unbound")
	prefsWaitConfig(tm, `"edit.insert-date" = []`)
	tm.ClickText("Reset")
	prefsRowHas(tm, prefsDateRow, "Alt+D")

	tm.ClickText("Rebind")
	tm.WaitFor("Press the new key")
	tm.Type("x")
	tm.WaitFor("X types text; hold Ctrl or Alt, or use a function key")
	tm.ExpectText("press a key…")
	prefsFinishKey(tm, "ctrl+t")
	tm.WaitFor("Ctrl+T begins the chord Ctrl+T Ctrl+S (File: Save All) and cannot be a key on its own")
	tm.ExpectText("press a key…")
	x, y := find(t, tm.Screen(), "Appearance")
	tm.Click(x, y)
	tm.WaitGone("press a key…")
	prefsRowHas(tm, prefsDateRow, "Alt+D")
}

func TestPrefsResetPageRestoresEveryKeyBinding(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[keybindings]\n\"edit.insert-date\" = [\"f7\"]\n\"file.save\" = [\"f6\"]\n"})
	prefsPage(tm, "Keyboard", "Editor: Copy")
	tm.ClickText("Reset page")
	tm.WaitFor("Remove every custom key binding")
	tm.Press("esc")
	tm.WaitGone("Remove every custom key binding")
	if !strings.Contains(configFile(t, tm), `"file.save" = ["f6"]`) {
		t.Fatal("cancelling the confirmation changed the bindings")
	}
	tm.ClickText("Reset page")
	tm.WaitFor("Remove every custom key binding")
	tm.Press("left", "enter")
	tm.WaitGone("Remove every custom key binding")
	tm.WaitForFunc("the overrides to leave config.toml", func(*rig.Screen) bool {
		config := configFile(t, tm)
		return !strings.Contains(config, `"file.save" = ["f6"]`) && !strings.Contains(config, `["f7"]`)
	})
	prefsDateBinding(tm)
	prefsRowHas(tm, prefsDateRow, "Alt+D")
}

func TestPrefsKittyOnlyKeyIsExplained(t *testing.T) {
	t.Parallel()
	tm := prefsStart(t, harness.Launch{Keyboard: rig.KeyboardKitty})
	tm.Press("ctrl+,")
	tm.WaitFor(prefsPlaceholder)
	prefsDateBinding(tm)
	prefsCapture(tm, "ctrl+;")
	tm.WaitFor("Ctrl+; now runs Insert: Insert Date; needs a kitty-protocol terminal, like this one")
	prefsWaitConfig(tm, `"edit.insert-date" = ["ctrl+;"]`)
	prefsClose(tm)
	tm.Press("ctrl+;")
	tm.WaitFor(prefsToday() + "---")
}

func TestPrefsPluginsPageSwitchesPluginsAfterRestart(t *testing.T) {
	t.Parallel()
	home, dir := t.TempDir(), harness.SampleVault(t)
	tm := prefsOpen(t, harness.Launch{Home: home, Dir: dir})
	tm.ExpectText("148 words")
	prefsPage(tm, "Plugins", "Word Count")
	s := tm.Screen()
	for _, want := range []string{
		"Core", "Word Count", "Find & Replace", "Markdown Editing", "Outline", "Links", "Spelling", "Grammar",
		"Mathlines", "Deck", "Pixels", "Theme Studio", "Preferences", "Export",
	} {
		if !s.Contains(want) {
			t.Fatalf("plugins page lacks %q:\n%s", want, s.Text())
		}
	}
	prefsRowHas(tm, "Core", "required [✓]")
	tm.Press("right", "space")
	tm.WaitFor("Core is required and cannot be switched off")
	tm.Press("down")
	tm.WaitFor("Words, characters and reading time in the status bar. Changes apply after a restart.")
	tm.Press("space")
	prefsRowHas(tm, "Word Count", "restart to apply [ ]")
	prefsWaitConfig(tm, "[plugins.wordcount]\nenabled = false")
	tm.ExpectText("148 words")
	tm.Press("space")
	prefsRowHas(tm, "Word Count", "[✓]")
	tm.ExpectNoText("restart to apply")
	x, y := find(t, tm.Screen().Region(0, 7, 120, 1), "[✓]")
	tm.Click(x+1, 7+y)
	prefsRowHas(tm, "Word Count", "restart to apply [ ]")
	prefsClose(tm)
	harness.Quit(t, tm)

	tm = prefsStart(t, harness.Launch{Home: home, Dir: dir})
	tm.WaitFor("Ln 1, Col 1")
	tm.ExpectNoText("148 words")
	prefsShow(tm)
	prefsPage(tm, "Plugins", "Word Count")
	prefsRowHas(tm, "● Word Count", "[ ]")
	tm.ExpectNoText("restart to apply")
	tm.ClickText("Reset page")
	tm.WaitFor("Return every setting on the Plugins page to its default?")
	tm.Press("left", "enter")
	prefsRowHas(tm, "Word Count", "restart to apply [✓]")
	prefsWaitConfig(tm, "[plugins.wordcount]\nenabled = true")
}

func TestPrefsGrammarPageRunsTheSetupCommand(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[plugins.grammar]\ndetect = [\"Ollama=http://127.0.0.1:1/v1\"]\n"})
	prefsPage(tm, "Grammar/AI", "Run grammar setup…")
	prefsRowHas(tm, "Now using", "grammar checking is off")
	tm.Press("right", "space", "down")
	prefsRowHas(tm, "Now using", "built-in rules")
	prefsWaitConfig(tm, "[grammar]\nenabled = true")
	tm.Press("right")
	prefsRowHas(tm, "Provider", "OpenAI-compatible")
	prefsRowHas(tm, "Now using", "llama3.2 at http://localhost:11434/v1")
	prefsWaitConfig(tm, `provider = "openai-compatible"`)

	tm.Press("down", "enter")
	tm.WaitFor("Enter save")
	tm.Press("ctrl+a")
	tm.Type("ftp://nowhere")
	tm.Press("enter")
	tm.WaitFor(`grammar.base_url = "ftp://nowhere" is not an http(s) URL`)
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Press("ctrl+a")
	tm.Type("http://127.0.0.1:1234/v1/")
	tm.Press("enter")
	prefsRowHas(tm, "Now using", "llama3.2 at http://127.0.0.1:1234/v1")
	prefsWaitConfig(tm, `base_url = "http://127.0.0.1:1234/v1"`)

	prefsSearch(tm, "grammar.api_key", "API key")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type("sk-secret-token")
	tm.Press("enter")
	prefsRowHas(tm, "API key", "************")
	tm.ExpectNoText("sk-secret-token")
	prefsWaitConfig(tm, `api_key = "sk-secret-token"`)

	prefsSearch(tm, "run grammar setup", "Run grammar setup…")
	tm.Press("enter")
	tm.WaitGone(prefsFooterHint)
	s := tm.WaitFor("Where should grammar checks run?")
	for _, want := range []string{"Grammar: Set Up AI", "Built-in rules", "Custom server…"} {
		if !s.Contains(want) {
			t.Fatalf("the grammar setup dialog lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Where should grammar checks run?")
	tm.ExpectNoText(prefsFooterHint)
	harness.Quit(t, tm)
}

func TestPrefsGrammarSetupIsDisabledWithoutTheGrammarPlugin(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[plugins.grammar]\nenabled = false\n"})
	prefsPage(tm, "Grammar/AI", "Run grammar setup…")
	prefsRowHas(tm, "Grammar plugin", "switched off")
	prefsPage(tm, "Spelling", "Check spelling")
	tm.ExpectNoText("switched off")
	prefsPage(tm, "Grammar/AI", "Run grammar setup…")
	s := tm.Screen()
	x, y := find(t, s, "Run grammar setup…")
	tm.ExpectCellFg(x, y, rigColor(builtinTheme("rainbow-dark").Style(theme.MenuItemDisabled).FG))
	tm.Click(x, y)
	tm.WaitFor("No grammar plugin is active")
	tm.Press("enter")
	tm.ExpectText(prefsFooterHint)
	tm.ExpectNoText("Where should grammar checks run?")
	tm.ExpectNoText("Grammar: off")
	prefsPage(tm, "Plugins", "Word Count")
	prefsRowHas(tm, "● Grammar", "[ ]")
}
