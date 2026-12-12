package e2e

import (
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func selectKeymapFromMenu(t testing.TB, tm *rig.Term, label string) {
	t.Helper()
	harness.ClickMenu(t, tm, "Preferences")
	harness.ClickMenuItem(t, tm, "Keymap")
	harness.ClickMenuItem(t, tm, label)
	menuClosed(tm)
}

func TestKeymapPresetsSwitchLiveAndPersist(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	home := t.TempDir()
	writeFile(t, filepath.Join(dir, "note.md"), "first line\nsecond line\nthird line\n")
	tm := start(t, launch{home: home, dir: dir, args: []string{"note.md"}, cols: 120, rows: 36, config: autosaveOff})
	tm.WaitFor("third line")
	chromeStatusHas(tm, "Ln 1, Col 1")

	// 1. Switch to The Pro (Vim-inspired) via File > Keymap ▸.
	selectKeymapFromMenu(t, tm, "The Pro")
	chromeWaitConfig(t, tm, `keymap = "the-pro"`)
	tm.Press("alt+j")
	chromeStatusHas(tm, "Ln 2, Col 1")
	tm.Press("alt+k")
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("alt+:")
	tm.WaitFor("Type a command")
	tm.Press("esc")
	tm.WaitGone("Type a command")

	// 2. Switch to Pretty Cool (VS Code) via File > Keymap ▸.
	selectKeymapFromMenu(t, tm, "Pretty Cool")
	chromeWaitConfig(t, tm, `keymap = "pretty-cool"`)
	tm.Press("ctrl+h")
	tm.WaitFor("Replace")
	tm.Press("esc")
	tm.WaitGone("Replace")
	// Toggle sidebar with ctrl+b.
	tm.Press("ctrl+b")
	tm.ExpectNoText("Files")
	tm.Press("ctrl+b")
	tm.WaitFor("Files")

	// 3. Switch to The Wizard (Emacs-inspired) via Command Palette.
	harness.RunPalette(tm, "Keymap Preset", "View: Keymap Preset…")
	tm.WaitFor("The Wizard")
	tm.Type("wizard")
	tm.Press("enter")
	chromeWaitConfig(t, tm, `keymap = "the-wizard"`)
	tm.Press("ctrl+e")
	chromeStatusHas(tm, "Ln 1, Col 11")
	tm.Press("ctrl+a")
	chromeStatusHas(tm, "Ln 1, Col 1")
	tm.Press("alt+x")
	tm.WaitFor("Type a command")
	tm.Press("esc")
	tm.WaitGone("Type a command")

	// Type and save using Emacs chord Ctrl+X Ctrl+S.
	tm.Type("!")
	chromeStatusHas(tm, "note.md ●")
	tm.Press("ctrl+x", "ctrl+s")
	chromeStatusLacks(tm, "●")
	expectFile(t, filepath.Join(dir, "note.md"), "!first line\nsecond line\nthird line\n")
	tm.Press("ctrl+x", "ctrl+c")
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("The Wizard Ctrl+X Ctrl+C exited with %d", code)
	}

	// 4. Persistence across restart: The Wizard stays active.
	again := start(t, launch{home: home, dir: dir, args: []string{"note.md"}, cols: 120, rows: 36, config: autosaveOff})
	again.WaitFor("!first line")
	again.Press("alt+x")
	again.WaitFor("Type a command")
	again.Press("esc")
	again.WaitGone("Type a command")

	// Switch back to MDO Basic.
	selectKeymapFromMenu(t, again, "MDO Basic")
	chromeWaitConfig(t, again, `keymap = "mdo-basic"`)
	quit(t, again)
}
