package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

func TestRCHelpNamesTheSettingsFileAndTheKeysInsideMdo(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	tm := runToExit(t, launch{home: home, args: []string{"--help"}}, "Ctrl+Q quits", 0)
	out := tm.Output()
	for _, want := range []string{"MDO_CONFIG_DIR", filepath.Join(home, ".config", "mdo", "config.toml"), "F1 runs any command"} {
		if !strings.Contains(out, want) {
			t.Fatalf("help lacks %q:\n%s", want, out)
		}
	}
}

func shortcutsFor(tm *rig.Term, query string) *rig.Screen {
	tm.Press("ctrl+f1")
	tm.WaitFor("Keyboard Shortcuts")
	tm.Type(query)
	return tm.WaitStable(150 * time.Millisecond)
}

func TestRCShortcutsListOnlyKeysThisTerminalCanSend(t *testing.T) {
	t.Parallel()
	legacy := start(t, launch{keyboard: rig.KeyboardLegacy, args: []string{"README.md"}})
	expectActive(legacy, "README.md", "Sample Vault")
	scr := shortcutsFor(legacy, "command palette")
	if !scr.Contains("F1") || scr.Contains("Ctrl+Shift+P") {
		t.Fatalf("legacy terminal shortcuts for the palette:\n%s", scr.Dump())
	}
	legacy.Press("esc")
	scr = shortcutsFor(legacy, "delete line")
	if scr.Contains("Ctrl+Shift+K") {
		t.Fatalf("a kitty-only key is listed in a legacy terminal:\n%s", scr.Dump())
	}
	legacy.Press("esc")
	quit(t, legacy)

	kitty := start(t, launch{keyboard: rig.KeyboardKitty, args: []string{"README.md"}})
	expectActive(kitty, "README.md", "Sample Vault")
	shortcutsFor(kitty, "delete line")
	kitty.WaitFor("Ctrl+Shift+K")
	kitty.Press("esc")
	quit(t, kitty)
}

func TestRCShortcutsStartWithTheFileMenu(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}})
	expectActive(tm, "README.md", "Sample Vault")
	tm.Press("ctrl+f1")
	tm.WaitFor("Keyboard Shortcuts")
	scr := tm.WaitStable(150 * time.Millisecond)
	_, title, _ := scr.Find("Keyboard Shortcuts")
	if !strings.Contains(scr.Line(title+3), "│ File ") {
		t.Fatalf("the first group is not File:\n%s", scr.Dump())
	}
	tm.Press("esc")
	quit(t, tm)
}

func TestRCWelcomeKeepsRecentFilesInAShortWindow(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n", "c.md": "charlie\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md", "b.md", "c.md"}})
	tm.WaitFor("charlie")
	tm.Press("ctrl+w", "ctrl+w", "ctrl+w")
	tm.WaitFor("Recent")
	for _, size := range [][2]int{{60, 16}, {80, 24}, {200, 60}} {
		tm.Resize(size[0], size[1])
		tm.WaitForFunc("Recent with three files, and the apps when there is room", func(s *rig.Screen) bool {
			cols, _ := s.Size()
			apps := size[0] < 80 || s.Contains("Mathlines")
			return cols == size[0] && apps && s.Contains("Recent") && s.Contains("a.md") && s.Contains("b.md") && s.Contains("c.md") && s.Contains("Open File")
		})
	}
	tm.Resize(60, 16)
	tm.WaitFor("Recent")
	tm.Press("end", "enter")
	expectActive(tm, "a.md", "alpha")
	quit(t, tm)
}

func TestRCPastedTerminalControlsNeverReachTheFile(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"p.md": "start\n"})
	tm := start(t, launch{dir: dir, args: []string{"p.md"}})
	tm.WaitFor("start")
	tm.Paste("a\x1b[31mred\x1b[0m\x07 bell\x00\x1b]0;title\x07 cr\r\nnext\x7f\n")
	tm.WaitFor("next")
	tm.Press("ctrl+s")
	qa3Eventually(t, "the paste saved", func() bool {
		return readFile(t, filepath.Join(dir, "p.md")) == "ared bell cr\nnext\nstart\n"
	})
	tm.ExpectTitle("p.md — " + tm.Folder() + " — MDO")
	quit(t, tm)
}

func TestRCBrokenSettingsFileSaysDefaultsAreInUse(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "mdo", "config.toml"), "theme = \"paper\n[editor\n")
	tm := start(t, launch{home: home, args: []string{"README.md"}})
	tm.WaitFor("the default settings until it is fixed")
	tm.ExpectText("config.toml:1: invalid")
	quit(t, tm)
}

func TestRCReadOnlySettingsFolderExplainsInsteadOfAGoError(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".config", "mdo")
	writeFile(t, filepath.Join(dir, "config.toml"), "[ui]\nreduced_motion = true\n")
	if err := os.Chmod(filepath.Join(dir, "config.toml"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0o755) })
	tm := start(t, launch{home: home, args: []string{"README.md"}})
	chromeStatusSettled(tm, "Rainbow Dark")
	tm.Press("f8")
	tm.Press("alt+shift+a")
	tm.WaitFor("the change lasts until you quit")
	tm.ExpectText("(permission")
	tm.ExpectNoText("open /")
	chromeStatusSettled(tm, "Progress Pride Dark")
	quit(t, tm)
}

func TestRCUnreadableFileGetsAPlainReason(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root reads anything")
	}
	dir := vaultWith(t, map[string]string{"secret.md": "nope\n"})
	if err := os.Chmod(filepath.Join(dir, "secret.md"), 0); err != nil {
		t.Fatal(err)
	}
	tm := start(t, launch{dir: dir, args: []string{"secret.md", "README.md"}})
	tm.WaitFor("Could not open secret.md: permission denied")
	tm.ExpectNoText("open /")
	tm.Press("ctrl+p")
	tm.Type("secret")
	tm.WaitFor("secret.md")
	tm.Press("enter")
	tm.WaitForFunc("a plain reason for the quick-open failure", func(s *rig.Screen) bool {
		return s.Contains("secret.md: permission denied") && !s.Contains("open /")
	})
	quit(t, tm)
}

func TestRCAPipeOrDeviceInTheVaultNeverHangsTheEditor(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe.md"), 0o644); err != nil {
		t.Skip("no fifos here:", err)
	}
	if err := os.Symlink("/dev/zero", filepath.Join(dir, "zero.md")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	tm := start(t, launch{dir: dir, args: []string{"pipe.md", "zero.md", "a.md"}})
	tm.WaitFor("Could not open pipe.md: it is a device or")
	tm.ExpectText("Could not open zero.md: it is a device or")
	expectActive(tm, "a.md", "alpha")
	tm.Type("typing works ")
	tm.WaitFor("typing works alpha")
	quit(t, tm)
}

func TestRCResizeToOneColumnAndBackRepaintsEverything(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{args: []string{"README.md"}, cols: 100, rows: 30})
	expectActive(tm, "README.md", "Sample Vault")
	for _, size := range [][2]int{{1, 1}, {1, 30}, {20, 5}, {400, 120}, {100, 30}} {
		tm.Resize(size[0], size[1])
		tm.WaitForFunc("a frame at the new size", func(s *rig.Screen) bool {
			cols, rows := s.Size()
			return cols == size[0] && rows == size[1] && (size[0] < 40 || s.Contains("Sample Vault") && strings.Contains(s.Line(rows-1), "Ln 1, Col 1"))
		})
	}
	tm.Resize(1, 30)
	tm.WaitStable(200 * time.Millisecond)
	tm.Resize(100, 30)
	tm.WaitForFunc("a full repaint after a one-column window", func(s *rig.Screen) bool {
		return s.Contains("Sample Vault") && s.Contains("File  Edit") && strings.Contains(statusLine(s), "Ln 1, Col 1")
	})
	quit(t, tm)
}

func TestRCFileTreeNamesMustWorkOnEverySystem(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	dir := tm.Dir()
	tm.Press("ctrl+e", "end", "up", "up", "f2")
	tm.WaitFor("New name for Long.md")
	tm.Press("ctrl+a")
	tm.Type("Plan?.md")
	tm.WaitFor("“?” is not allowed in file names")
	tm.Press("enter")
	tm.ExpectText("New name for Long.md")
	tm.Press("ctrl+a")
	tm.Type("con.md")
	tm.WaitFor("“con.md” is reserved on Windows")
	tm.Press("esc")
	tm.WaitGone("New name for Long.md")
	qa2RunCommand(tm, "New Folder…")
	tm.WaitFor("Create in")
	tm.Type("drafts.")
	tm.WaitFor("names cannot end with . or a space")
	tm.Press("esc")
	tm.WaitGone("Create in")
	expectTree(tm, " ▸ assets", " ▸ journal", " ▸ projects", " ▪ Long.md", " ▪ README.md", " ▪ Roadmap.md")
	expectNoFile(t, filepath.Join(dir, "Plan?.md"))
	expectNoFile(t, filepath.Join(dir, "drafts."))
	quit(t, tm)
}

func TestRCShortToastsLeaveTheCaretLineVisibleAndGoQuickly(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"long.md": strings.Repeat("a line of text that runs across to the edge\n", 80)})
	tm := start(t, launch{dir: dir, args: []string{"long.md"}, cols: 80, rows: 24})
	tm.WaitFor("a line of text")
	tm.Press("ctrl+end", "up")
	s := tm.WaitForFunc("the caret on the bottom text row", func(s *rig.Screen) bool {
		_, rows := s.Size()
		return s.CursorVisible && s.Cursor.Y >= rows-4 && strings.Contains(statusLine(s), "Ln 80")
	})
	caret := s.Cursor.Y
	qa2RunCommand(tm, "Restore from Trash…")
	shown := time.Now()
	s = tm.WaitFor("The trash is empty")
	_, y, _ := s.Find("The trash is empty")
	if y == caret {
		t.Fatalf("the toast covers the caret line %d:\n%s", caret, s.Text())
	}
	if !strings.Contains(s.Line(caret), "a line of text that runs across to the edge") {
		t.Fatalf("the caret line is covered:\n%s", s.Text())
	}
	tm.WaitGone("The trash is empty")
	if took := time.Since(shown); took > 2800*time.Millisecond {
		t.Fatalf("a short info toast stayed %v", took)
	}
	quit(t, tm)
}
