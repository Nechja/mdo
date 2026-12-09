package e2e

import (
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func ujRowWith(tm *rig.Term, label, want string) *rig.Screen {
	return tm.WaitForFunc(label+" shows "+want, func(s *rig.Screen) bool {
		_, y, ok := s.Find(label)
		return ok && strings.Contains(s.Line(y), want)
	})
}

func TestUJPaletteFindsShortcutsAndBackupByOtherNames(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40})
	tm.WaitFor("alpha")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	for query, label := range map[string]string{
		"keyboard shortcuts settings": "Help: Keyboard Shortcuts",
		"keybindings":                 "Help: Keyboard Shortcuts",
		"shortcuts":                   "Help: Keyboard Shortcuts",
		"backup":                      "Git: Commit Vault Now",
		"back up now":                 "Git: Commit Vault Now",
	} {
		ujPaletteShows(t, tm, query, label)
	}
	ujPaletteShows(t, tm, "keybindings", "File: Customize Keyboard Shortcuts…")
	ujPaletteShows(t, tm, "backup", "Git: Set Up Vault Backup…")
	tm.Press("ctrl+a")
	tm.Type("customize keyboard")
	tm.WaitFor("Customize Keyboard Shortcuts…")
	tm.Press("enter")
	tm.WaitFor("unbound")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJLegacyTerminalAlternatesShowInMenus(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "beta\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md"}, cols: 120, rows: 40, keyboard: rig.KeyboardLegacy})
	tm.WaitFor("beta")
	tm.Press("ctrl+w")
	rowLacks(tm, tabRow, "b.md")
	tm.Press("alt+f")
	ujRowWith(tm, "Reopen Closed Tab", "Alt+Shift+R")
	ujRowWith(tm, "Preferences…", "Shift+F9")
	tm.Press("esc")
	tm.Press("alt+shift+r")
	rowContains(tm, tabRow, "b.md")

	tm.Press("ctrl+f1")
	tm.WaitFor("Search commands and keys")
	tm.Type("today's date")
	ujRowWith(tm, "Insert Today's Date", "Alt+;")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJPreferencesMarksKeysThisTerminalCannotSend(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40, keyboard: rig.KeyboardLegacy})
	tm.WaitFor("alpha")
	tm.Press("shift+f9")
	tm.WaitFor("Preferences")
	tm.Type("reopen closed")
	ujRowWith(tm, "Reopen Closed Tab", "Ctrl+Shift+T*")
	s := ujRowWith(tm, "Reopen Closed Tab", "Alt+Shift+R")
	if _, y, _ := s.Find("Reopen Closed Tab"); strings.Contains(s.Line(y), "Alt+Shift+R*") {
		t.Fatalf("a key this terminal can send is marked:\n%s", s.Line(y))
	}
	tm.Press("down")
	tm.WaitFor("* this terminal can't send Ctrl+Shift+T")
	tm.Press("esc", "esc")
	quit(t, tm)
}

func TestUJThemeStepIsForThisSessionUntilKept(t *testing.T) {
	t.Parallel()
	next := theme.NewRegistry().Next(chromeDark)
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	tm.Press("f8")
	chromeStatusHas(tm, "◐ "+next.Name)
	tm.WaitFor("Shift+F8 goes back")
	tm.WaitFor("Keep")
	time.Sleep(500 * time.Millisecond)
	if config := chromeConfig(t, tm); strings.Contains(config, next.ID) {
		t.Fatalf("F8 alone must not rewrite the config:\n%s", config)
	}
	tm.Press("alt+shift+a")
	chromeWaitConfig(t, tm, `theme = "`+next.ID+`"`)
	quit(t, tm)
}

func TestUJThemeStepForgottenWithoutKeep(t *testing.T) {
	t.Parallel()
	next := theme.NewRegistry().Next(chromeDark)
	tm := start(t, launch{args: []string{"Long.md"}})
	tm.WaitFor("# Long file")
	tm.Press("f8")
	chromeStatusHas(tm, "◐ "+next.Name)
	quit(t, tm)
	again := start(t, launch{home: tm.Home(), dir: tm.Dir(), args: []string{"Long.md"}})
	again.WaitFor("# Long file")
	themeApplied(t, again, chromeDark)
	quit(t, again)
}

func ujStatusGoneSoon(t testing.TB, tm *rig.Term, text string) {
	t.Helper()
	began := time.Now()
	chromeStatusLacks(tm, text)
	if waited := time.Since(began); waited > 2*time.Second {
		t.Fatalf("%q stayed %v after the next action", text, waited)
	}
}

func TestUJStatusMessageClearsOnTheNextKey(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "plain words\n", "b.md": "bee\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md"}, config: autosaveOff})
	tm.WaitFor("bee")
	tm.Press("ctrl+pgup")
	tm.WaitFor("plain words")
	tm.Press("ctrl+]")
	chromeStatusHas(tm, "No link under the cursor")
	tm.Press("right")
	chromeStatusHas(tm, "Ln 1, Col 2")
	ujStatusGoneSoon(t, tm, "No link under the cursor")

	tm.Press("ctrl+s")
	chromeStatusHas(tm, "Saved a.md")
	tm.Press("ctrl+pgdown")
	chromeStatusHas(tm, "b.md")
	ujStatusGoneSoon(t, tm, "Saved a.md")

	tm.Press("ctrl+]")
	chromeStatusHas(tm, "No link under the cursor")
	tm.Click(5, tabRow)
	ujStatusGoneSoon(t, tm, "No link under the cursor")
	quit(t, tm)
}

func TestUJMenuKeyOpensTheSheetCellMenu(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"t.md": "| Item | Cost |\n| --- | --- |\n| Tea | 3 |\n"})
	tm := start(t, launch{dir: dir, args: []string{"t.md"}, config: autosaveOff})
	tm.WaitFor("Tea")
	tm.Press("down", "down")
	tm.Press("alt+a")
	tm.WaitFor("Cell A")
	tm.Press("shift+f10")
	tm.WaitFor("Fill Down")
	tm.Press("esc")
	tm.WaitGone("Fill Down")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJMenuKeyOpensTheDiagramMenu(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"d.md": "```mermaid\nflowchart LR\n  A --> B\n```\n"})
	tm := start(t, launch{dir: dir, args: []string{"d.md"}, config: autosaveOff})
	tm.WaitFor("flowchart")
	tm.Press("down")
	tm.Press("alt+shift+m")
	tm.WaitGone("flowchart LR")
	tm.Press("shift+f10")
	tm.WaitFor("Add Connected Node")
	tm.Press("esc")
	quit(t, tm)
}

func TestUJPaletteFocusesTheSlidesPanelAndItsMenuKeyWorks(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"talk.md": "# One\n\nfirst\n\n---\n\n# Two\n\nsecond\n"})
	tm := start(t, launch{dir: dir, args: []string{"talk.md"}, cols: 120, rows: 40, config: autosaveOff})
	tm.WaitFor("first")
	qa2RunCommand(tm, "Deck: Slides Panel")
	tm.WaitFor("Slides")
	tm.Press("down")
	tm.Press("shift+f10")
	tm.WaitFor("Present from Here")
	tm.Press("esc")
	tm.WaitGone("Present from Here")
	quit(t, tm)
}

func TestUJPaletteFocusesTheOutlineAndItsMenuKeyWorks(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"h.md": "# Alpha\n\ntext\n\n## Beta\n\nmore\n"})
	tm := start(t, launch{dir: dir, args: []string{"h.md"}, cols: 120, rows: 40, config: autosaveOff})
	tm.WaitFor("more")
	qa2RunCommand(tm, "View: Outline")
	tm.Press("down")
	tm.Press("shift+f10")
	tm.WaitFor("Go to Heading")
	tm.Press("esc")
	tm.WaitGone("Collapse All")
	quit(t, tm)
}

func TestUJTabSwitchesSidebarPanelsWhileTheSidebarHasFocus(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"h.md": "# Alpha\n\ntext\n"})
	tm := start(t, launch{dir: dir, args: []string{"h.md"}, cols: 120, rows: 40, config: autosaveOff})
	tm.WaitFor("text")
	tm.Press("ctrl+e")
	tm.Press("tab")
	tm.WaitForFunc("the outline panel", func(s *rig.Screen) bool { return s.Contains("Alpha") && !s.Contains("README.md") })
	tm.Press("shift+tab")
	tm.WaitFor("README.md")
	tm.Press("ctrl+pgdown")
	tm.WaitGone("README.md")
	quit(t, tm)
}

func TestUJNoColorPreferencesShowWhichPaneHasFocus(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 120, rows: 40, env: []string{"NO_COLOR=1"}})
	tm.WaitFor("alpha")
	tm.Press("shift+f9")
	s := tm.WaitFor("▌◐  Appearance")
	_, top, _ := s.Find("Appearance")
	tm.Press("tab")
	tm.WaitForFunc("the marker to move to the settings list", func(s *rig.Screen) bool {
		if s.Contains("▌◐  Appearance") {
			return false
		}
		for y := top; y < top+5; y++ {
			if strings.Count(s.Line(y), "▌") == 1 {
				return true
			}
		}
		return false
	})
	tm.Press("esc")
	quit(t, tm)
}

func TestUJNarrowScreenHidesTheSidebarWhileARightPanelIsOpen(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}, cols: 96, rows: 30, config: autosaveOff})
	tm.WaitFor("README.md")
	tm.Press("alt+b")
	tm.WaitFor("Backlinks")
	tm.WaitGone("README.md")
	tm.Press("esc")
	tm.Press("alt+b")
	tm.WaitGone("Backlinks")
	tm.WaitFor("README.md")
	tm.Press("alt+b")
	tm.WaitGone("README.md")
	quit(t, tm)
	again := start(t, launch{home: tm.Home(), dir: dir, args: []string{"a.md"}, cols: 140, rows: 30})
	again.WaitFor("README.md")
	quit(t, again)
}

func TestUJAltSemicolonInsertsTodayInASheetOnALegacyTerminal(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"t.md": "| Item | When |\n| --- | --- |\n| Tea | x |\n"})
	tm := start(t, launch{dir: dir, args: []string{"t.md"}, config: autosaveOff, keyboard: rig.KeyboardLegacy})
	tm.WaitFor("Tea")
	tm.Press("down", "down")
	tm.Press("alt+a")
	tm.WaitFor("Cell A")
	today := time.Now().Format("2006-01-02")
	tm.Press("alt+;")
	tm.WaitFor(today)
	tm.Press("enter")
	tm.Press("esc")
	tm.WaitFor("| " + today)
	quit2(t, tm, "d")
}
