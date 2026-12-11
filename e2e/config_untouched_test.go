package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

const handWrittenConfig = `# my settings, kept by hand

[ui]
zen_width = 90
reduced_motion = true # no animations please

# wrap before numbers, on purpose
[editor]
soft_wrap = true
tab_width = 4
`

func homeWithConfig(t *testing.T, config string) (home, path string) {
	t.Helper()
	home = t.TempDir()
	path = filepath.Join(home, ".config", "mdo", "config.toml")
	writeFile(t, path, config)
	return home, path
}

func sessionText(home string) string {
	data, err := os.ReadFile(filepath.Join(home, ".config", "mdo", "session.toml"))
	if err != nil {
		return ""
	}
	return string(data)
}

func waitSessionHolds(t testing.TB, tm *rig.Term, home string, wants ...string) string {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		session := sessionText(home)
		missing := ""
		for _, want := range wants {
			if !strings.Contains(session, want) {
				missing = want
				break
			}
		}
		if missing == "" {
			return session
		}
		if time.Now().After(deadline) {
			t.Fatalf("session.toml never held %q:\n%s", missing, session)
		}
		tm.WaitStable(20*time.Millisecond, 200*time.Millisecond)
	}
}

func runFromPalette(tm *rig.Term, query, label string) {
	tm.Press("f1")
	paletteOpen(tm)
	tm.Type(query)
	pickerRowSelected(tm, label)
	tm.Press("enter")
	paletteClosed(tm)
}

func configUnchanged(t *testing.T, path, want, after string) {
	t.Helper()
	if got := readFile(t, path); got != want {
		t.Fatalf("%s rewrote config.toml:\n--- want\n%s\n--- got\n%s", after, want, got)
	}
}

func recentRows(t *testing.T, tm *rig.Term, want ...string) {
	t.Helper()
	tm.Press("f1")
	scr := paletteOpen(tm)
	first := pickerFirstRow(t, scr)
	rows := append([]string{"Recently used"}, want...)
	for i, text := range rows {
		if !strings.Contains(scr.Line(first+i), text) {
			t.Fatalf("palette row %d must be %q, got %q\n%s", i, text, scr.Line(first+i), scr.Text())
		}
	}
	tm.Press("esc")
	paletteClosed(tm)
}

func TestConfigUntouchedByPaletteMenusResizeAndQuit(t *testing.T) {
	t.Parallel()
	home, path := homeWithConfig(t, handWrittenConfig)
	dir := sampleVault(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")

	runFromPalette(tm, "keyboard shortcuts", "Help: Keyboard Shortcuts")
	tm.WaitFor("Keyboard Shortcuts")
	tm.Press("esc")
	tm.WaitGone("Keyboard Shortcuts")
	runFromPalette(tm, "spelling language", "Tools: Spelling Language…")
	tm.WaitFor("Choose the dictionary language")
	tm.Press("esc")
	tm.WaitGone("Choose the dictionary language")
	runFromPalette(tm, "preferences", "File: Preferences…")
	tm.WaitFor("─ Preferences ─")
	tm.Press("esc")
	tm.WaitGone("─ Preferences ─")
	runFromPalette(tm, "setup guide", "Help: Setup Guide…")
	tm.WaitFor("─ Setup Guide ")
	tm.Press("esc")
	tm.WaitGone("─ Setup Guide ")
	waitSessionHolds(t, tm, home, "recent_commands", "settingsui.setup-guide", "settingsui.open", "help.keyboard-shortcuts")
	configUnchanged(t, path, handWrittenConfig, "running palette commands")

	for _, menu := range []string{"f10", "alt+v", "alt+f"} {
		tm.Press(menu)
		tm.WaitForFunc("a menu opens", func(s *rig.Screen) bool { return menuOpenTitle(s) != "" })
		tm.Press("down", "right")
		tm.Press("esc")
		tm.WaitForFunc("the menu closes", func(s *rig.Screen) bool { return menuOpenTitle(s) == "" })
	}
	configUnchanged(t, path, handWrittenConfig, "opening and closing menus")

	for _, size := range [][2]int{{60, 18}, {180, 50}, {72, 24}, {120, 36}} {
		tm.Resize(size[0], size[1])
		tm.WaitStable(100*time.Millisecond, 2*time.Second)
	}
	configUnchanged(t, path, handWrittenConfig, "resizing")

	quit(t, tm)
	configUnchanged(t, path, handWrittenConfig, "quitting")
	session := sessionText(home)
	if !strings.Contains(session, "recent_commands") {
		t.Fatalf("session.toml lost the recent commands on quit:\n%s", session)
	}

	again := start(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	again.WaitFor("Markdown Office sample vault")
	recentRows(t, again, "Help: Setup Guide…", "File: Preferences…", "Tools: Spelling Language…", "Help: Keyboard Shortcuts")
	quit(t, again)
	configUnchanged(t, path, handWrittenConfig, "starting up and quitting")

	third := start(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	third.WaitFor("Markdown Office sample vault")
	runFromPalette(third, "current line", "View: Highlight Current Line")
	config := chromeWaitConfig(t, third, "highlight_current_line")
	if strings.Contains(config, "recent_commands") {
		t.Fatalf("recent commands leaked into config.toml:\n%s", config)
	}
	quit(t, third)
	if session := sessionText(home); !strings.Contains(session, "view.toggle-current-line") {
		t.Fatalf("session.toml lacks the newest command after quit:\n%s", session)
	}
}

func TestPaletteRecentsMoveFromConfigToSessionQuietly(t *testing.T) {
	t.Parallel()
	legacy := handWrittenConfig + `
# the palette used to keep its list here
[plugins.core]
recent_commands = ["view.toggle-line-numbers", "help.keyboard-shortcuts"]
`
	home, path := homeWithConfig(t, legacy)
	dir := sampleVault(t)
	tm := start(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	tm.WaitFor("Markdown Office sample vault")
	recentRows(t, tm, "View: Line Numbers", "Help: Keyboard Shortcuts")
	waitSessionHolds(t, tm, home, "recent_commands", "view.toggle-line-numbers", "help.keyboard-shortcuts")
	quit(t, tm)
	configUnchanged(t, path, legacy, "moving the recent commands to session.toml")

	again := start(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	again.WaitFor("Markdown Office sample vault")
	runFromPalette(again, "current line", "View: Highlight Current Line")
	config := chromeWaitConfig(t, again, "highlight_current_line")
	if strings.Contains(config, "recent_commands") {
		t.Fatalf("a real change kept the old recent_commands key:\n%s", config)
	}
	if !strings.Contains(config, "tab_width = 4") || !strings.Contains(config, "zen_width = 90") {
		t.Fatalf("a real change lost the hand-set values:\n%s", config)
	}
	quit(t, again)

	third := start(t, launch{home: home, dir: dir, args: []string{"README.md"}})
	third.WaitFor("Markdown Office sample vault")
	recentRows(t, third, "View: Highlight Current Line", "View: Line Numbers", "Help: Keyboard Shortcuts")
	quit(t, third)
	if config := readFile(t, path); strings.Contains(config, "recent_commands") {
		t.Fatalf("the old key came back:\n%s", config)
	}
}
