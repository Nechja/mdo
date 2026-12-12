package studio

import (
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const qaPrefsSecondKey = "press second key or Enter to finish"

func qaPrefsLine(s *rig.Screen, label string) string {
	for _, line := range s.Lines() {
		if strings.Contains(line, label) {
			return line
		}
	}
	return ""
}

func qaPrefsConfigLacks(t testing.TB, tm *rig.Term, unwanted string) {
	t.Helper()
	tm.WaitForFunc("config.toml to drop "+unwanted, func(*rig.Screen) bool {
		return !strings.Contains(configFile(t, tm), unwanted)
	})
}

func TestQAPrefsChordCaptureBindsATwoKeySequence(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsDateBinding(tm)
	tm.Press("enter")
	tm.WaitFor("Press the new key for " + prefsDateRow)
	tm.Press("f4")
	s := tm.WaitFor("F4: " + qaPrefsSecondKey)
	if line := qaPrefsLine(s, prefsDateRow); !strings.Contains(line, "F4 …") {
		t.Fatalf("the row does not show the pending first key: %q", line)
	}
	if !s.Contains("Enter finish · Esc cancel") {
		t.Fatalf("no key hints for the second chord step:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitGone(qaPrefsSecondKey)
	prefsRowHas(tm, prefsDateRow, "Alt+D")
	if strings.Contains(configFile(t, tm), "edit.insert-date") {
		t.Fatal("Esc after the first chord key still changed the binding")
	}

	tm.Press("enter")
	tm.WaitFor("Press the new key for " + prefsDateRow)
	tm.Press("f4")
	tm.WaitFor(qaPrefsSecondKey)
	tm.Press("alt+x")
	tm.WaitFor("F4 Alt+X now runs Insert: Insert Date; works in every terminal")
	prefsRowHas(tm, "● "+prefsDateRow, "F4 Alt+X")
	prefsWaitConfig(tm, `"edit.insert-date" = ["f4 alt+x"]`)
	prefsClose(tm)

	tm.Press("f4", "alt+x")
	tm.WaitFor(prefsToday() + "---")
	tm.Press("alt+d")
	tm.Type("Z")
	tm.WaitFor(prefsToday() + "Z---")
}

func TestQAPrefsChordCannotStartWithAKeyThatRunsACommand(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsDateBinding(tm)
	tm.Press("enter")
	tm.WaitFor("Press the new key for " + prefsDateRow)
	tm.Press("ctrl+s")
	tm.WaitFor(qaPrefsSecondKey)
	tm.Press("f4")
	tm.WaitFor("Ctrl+S already runs File: Save on its own, so a chord cannot start with it")
	tm.ExpectText("press a key…")
	if strings.Contains(configFile(t, tm), "edit.insert-date") {
		t.Fatal("the refused chord was stored")
	}
	tm.Press("f4")
	tm.WaitFor("F4: " + qaPrefsSecondKey)
	tm.Type("d")
	tm.WaitFor("F4 D now runs Insert: Insert Date")
	prefsWaitConfig(tm, `"edit.insert-date" = ["f4 d"]`)
	prefsClose(tm)
	tm.Press("f4")
	tm.Type("d")
	tm.WaitFor(prefsToday() + "---")
}

func TestQAPrefsMousePlacesTheCaretInTheSearchBox(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	tm.Type("wrap")
	tm.WaitFor("View: Word Wrap")
	x, y := find(t, tm.WaitFor("⌕ wrap"), "wrap")
	tm.Press("down")
	tm.WaitFor("Ctrl+R reset")
	tm.Click(x+1, y)
	tm.WaitForFunc("the caret to sit after the w", func(s *rig.Screen) bool {
		return s.CursorVisible && s.Cursor == rig.Pos{X: x + 1, Y: y}
	})
	tm.Type("X")
	tm.WaitFor("Nothing matches “wXrap”")
	tm.DoubleClick(x+2, y)
	tm.Type("ord wrap")
	tm.WaitFor("View: Word Wrap")
	tm.Click(x+60, y)
	tm.ExpectText(prefsFooterHint)
}

func TestQAPrefsClickOutsideClosesAfterLeavingAnOpenControl(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsPage(tm, "Appearance", "Cursor shape")
	x, y := find(t, tm.Screen(), "Bar")
	tm.Click(x, y)
	tm.WaitFor("Underline")
	tm.Click(1, 1)
	tm.WaitGone("Underline")
	tm.ExpectText(prefsFooterHint)
	prefsRowHas(tm, "Cursor shape", "Bar")

	prefsPage(tm, "Editor", "Date format")
	x, y = find(t, tm.Screen(), "YYYY-MM-DD")
	tm.Click(x, y)
	tm.WaitFor("Enter save")
	tm.Press("ctrl+a")
	tm.Type("2006.01.02")
	tm.Click(1, 1)
	tm.WaitGone("Enter save")
	prefsRowHas(tm, "Date format", "2006.01.02")
	prefsWaitConfig(tm, `date_format = "2006.01.02"`)
	tm.ExpectText(prefsFooterHint)

	tm.Click(1, 1)
	tm.WaitGone(prefsFooterHint)
	tm.Type("typed")
	tm.WaitFor("typed---")
}

func TestQAPrefsVaultFolderRowSaysItAppliesOnRestart(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	prefsPage(tm, "This Folder", "Start folder")
	if line := qaPrefsLine(tm.Screen(), "Start folder"); !strings.Contains(line, "applies on restart") {
		t.Fatalf("the row does not say when the vault folder applies: %q", line)
	}
	root := tm.Dir()
	prefsSearch(tm, "vault.root", "Start folder")
	tm.Press("enter")
	tm.WaitFor("Enter save")
	tm.Type(filepath.Join(root, "projects"))
	tm.Press("enter")
	prefsWaitConfig(tm, `root = "`+filepath.Join(root, "projects"))
	tm.ExpectText("applies on restart")
	tm.ExpectText("▸ journal")
	prefsClose(tm)
	harness.Quit(t, tm)

	again := start(t, harness.Launch{Home: tm.Home(), Dir: tm.Home()})
	again.WaitFor("Budget.md")
	again.ExpectNoText("▸ journal")
}

func TestQAPrefsFooterShowsKeyHintsForTheFocusedControl(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{})
	tm.ExpectText("Up/Down page · Enter open · Tab areas")
	tm.Press("right")
	tm.WaitFor("Left/Right cycle · Enter choose · Ctrl+R reset")
	tm.Press("enter")
	tm.WaitFor("Up/Down choose · Enter select · Esc cancel")
	tm.Press("esc")
	tm.Press("end", "up", "up", "up")
	tm.WaitFor("Left/Right adjust · Enter type · Ctrl+R reset")
	tm.Press("enter")
	tm.WaitFor("Enter save · Esc cancel")
	tm.Press("esc")
	prefsKeyboardPage(t, tm)
	tm.Press("right", "down")
	tm.WaitFor("Enter rebind · + add · Del remove")
	tm.Press("ctrl+f")
	tm.WaitFor("Type to search · Tab areas · Esc close")
	tm.Type("zen")
	tm.WaitFor("Down results · Esc clear")
}

func TestQAPrefsFooterHintsUseAsciiSeparators(t *testing.T) {
	t.Parallel()
	tm := prefsOpen(t, harness.Launch{Config: "[ui]\nicons = \"ascii\"\n"})
	tm.ExpectText("Up/Down page . Enter open . Tab areas")
}

func TestQAPrefsChordCaptureOnKittyKeyboard(t *testing.T) {
	t.Parallel()
	tm := prefsStart(t, harness.Launch{Keyboard: rig.KeyboardKitty})
	tm.Press("ctrl+,")
	tm.WaitFor(prefsPlaceholder)
	prefsDateBinding(tm)
	tm.Press("enter")
	tm.WaitFor("Press the new key for " + prefsDateRow)
	tm.Press("ctrl+;")
	tm.WaitFor("Ctrl+;: " + qaPrefsSecondKey)
	tm.Press("shift+f4")
	tm.WaitFor("Ctrl+; Shift+F4 now runs Insert: Insert Date; needs a kitty-protocol terminal, like this one")
	prefsWaitConfig(tm, `"edit.insert-date" = ["ctrl+; shift+f4"]`)
	prefsClose(tm)
	tm.Press("ctrl+;", "shift+f4")
	tm.WaitFor(prefsToday() + "---")
}
