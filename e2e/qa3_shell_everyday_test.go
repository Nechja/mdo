package e2e

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

func qa3StateDir(home string) string { return filepath.Join(home, ".config", "mdo") }

func qa3Eventually(t testing.TB, desc string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(slowWait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", desc)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func qa3RecoveryHolding(home, want string) bool {
	files, _ := filepath.Glob(filepath.Join(qa3StateDir(home), "recovery", "*.md"))
	for _, file := range files {
		if data, err := os.ReadFile(file); err == nil && string(data) == want {
			if _, err := os.Stat(strings.TrimSuffix(file, ".md") + ".json"); err == nil {
				return true
			}
		}
	}
	return false
}

func qa3SessionHolding(home string, wants ...string) bool {
	data, err := os.ReadFile(filepath.Join(qa3StateDir(home), "session.toml"))
	if err != nil {
		return false
	}
	for _, want := range wants {
		if !strings.Contains(string(data), want) {
			return false
		}
	}
	return true
}

func qa3PIDOf(t testing.TB, home string) int {
	t.Helper()
	entries, _ := os.ReadDir("/proc")
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		exe, _ := os.Readlink(filepath.Join("/proc", e.Name(), "exe"))
		env, _ := os.ReadFile(filepath.Join("/proc", e.Name(), "environ"))
		if strings.Contains(filepath.Base(exe), "mdo") && strings.Contains(string(env), "\x00HOME="+home+"\x00") {
			return pid
		}
	}
	t.Skip("no /proc entry for the mdo process, cannot kill it")
	return 0
}

func TestQA3HotExitRecoversTypingAndTabsAfterSIGKILL(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md", "b.md"}, config: autosaveOff})
	expectActive(tm, "b.md", "bravo")
	tm.Type("XY")
	rowContains(tm, tabRow, "b.md "+dirtyGlyph)
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("scratch idea")
	qa3Eventually(t, "a recovery snapshot of b.md", func() bool { return qa3RecoveryHolding(home, "XYbravo\n") })
	qa3Eventually(t, "a recovery snapshot of the untitled note", func() bool { return qa3RecoveryHolding(home, "scratch idea") })
	qa3Eventually(t, "the session to list both tabs", func() bool {
		return qa3SessionHolding(home, filepath.Join(dir, "a.md"), filepath.Join(dir, "b.md"))
	})
	if err := syscall.Kill(qa3PIDOf(t, home), syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	tm.WaitExit()
	expectFile(t, filepath.Join(dir, "b.md"), "bravo\n")

	again := start(t, launch{home: home, dir: dir, config: autosaveOff})
	again.WaitFor("Recover unsaved changes?")
	again.ExpectText("b.md")
	again.Press("enter")
	again.WaitFor("Restored unsaved changes to b.md")
	expectTabs(again, "a.md", "b.md", "Untitled-1")
	again.Press("alt+2")
	expectActive(again, "b.md", "XYbravo")
	again.Press("ctrl+s")
	again.WaitFor("Saved b.md")
	expectFile(t, filepath.Join(dir, "b.md"), "XYbravo\n")
	again.Press("alt+3")
	expectActive(again, "Untitled-1", "scratch idea")
	qa3Eventually(t, "the saved file's snapshot to be removed", func() bool { return !qa3RecoveryHolding(home, "XYbravo\n") })
	quit2(t, again, "d")
	if kept := recoveryFiles(t, home); len(kept) != 0 {
		t.Fatalf("a clean quit left recovery copies behind: %v", kept)
	}
}

func TestQA3SessionIsSavedWhenTabsChangeNotOnlyOnQuit(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md"}})
	expectActive(tm, "a.md", "alpha")
	tm.Press("ctrl+p")
	tm.WaitFor("Search files by name")
	tm.Type("b.md")
	tm.Press("enter")
	expectActive(tm, "b.md", "bravo")
	qa3Eventually(t, "the session to list the new tab", func() bool {
		return qa3SessionHolding(home, filepath.Join(dir, "b.md"), "active_tab = 1")
	})
	if err := syscall.Kill(qa3PIDOf(t, home), syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	tm.WaitExit()
	again := start(t, launch{home: home, dir: dir})
	expectTabs(again, "a.md", "b.md")
	expectActive(again, "b.md", "bravo")
	quit(t, again)
}

func TestQA3ExternalChangeDialogDoesNotEatKeysTypedAsItOpens(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{dir: dir, args: []string{"a.md"}})
	expectActive(tm, "a.md", "alpha")
	tm.Type("x")
	tm.WaitFor("xalpha")
	writeFile(t, filepath.Join(dir, "a.md"), "changed by another program\n")
	tm.Type("1")
	tm.Focus()
	tm.Type(" 2 3")
	tm.WaitFor("File changed on disk")
	tm.WaitFor("x1 2 3alpha")
	tm.WaitGone("paused while you type")
	tm.ExpectText("you have unsaved")
	expectFile(t, filepath.Join(dir, "a.md"), "changed by another program\n")
	tm.ClickText("Reload from disk")
	tm.WaitGone("File changed on disk")
	tm.WaitFor("changed by another program")
	quit(t, tm)
}

func TestQA3ExternalChangeWordingForAPendingCellEdit(t *testing.T) {
	t.Parallel()
	shop := "# Shop\n\n| Item | Cost |\n|------|-----:|\n| Milk | 2    |\n"
	dir := vaultWith(t, map[string]string{"Shop.md": shop})
	tm := start(t, launch{dir: dir, args: []string{"Shop.md"}})
	tm.WaitFor("# Shop")
	tm.Press("ctrl+g")
	tm.Type("5")
	tm.Press("enter")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("right")
	tm.Type("250")
	tm.WaitFor("fx 250")
	writeFile(t, filepath.Join(dir, "Shop.md"), strings.Replace(shop, "Milk", "Oat milk", 1))
	tm.WaitFor("File changed on disk", slowWait)
	tm.WaitFor("middle of an edit")
	tm.ExpectNoText("you have unsaved")
	tm.ClickText("Keep my version")
	tm.WaitGone("File changed on disk")
	tm.Press("esc")
	quitDiscardingAll(t, tm)
}

func quitDiscardingAll(t testing.TB, tm *rig.Term) {
	t.Helper()
	tm.Press("ctrl+q")
	for {
		s := tm.WaitForFunc("a quit prompt or exit", func(s *rig.Screen) bool {
			return s.Contains("Unsaved changes") || s.Contains("Don't Save") || !s.AltScreen
		})
		if !s.Contains("Don't Save") {
			break
		}
		tm.ClickText("Don't Save")
		tm.WaitGone("Unsaved changes")
		if !tm.Screen().AltScreen {
			break
		}
	}
	if code := tm.WaitExit(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
}

func TestQA3DocumentReplacingWelcomeIsAnnouncedAsActivated(t *testing.T) {
	t.Parallel()
	tm := startPlugin(t, launch{})
	tm.WaitFor("Start")
	pluginEvents(tm)
	pluginRun(tm, "testplugin.open-roadmap")
	tm.WaitFor("opened Roadmap.md")
	tm.WaitFor("activated Roadmap.md")
	quit(t, tm)
}

func TestQA3SaveAsSuggestsTheFirstHeading(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.Press("ctrl+n")
	rowContains(tm, tabRow, "Untitled-1")
	tm.Type("# Weekly plan: Q3/Q4")
	tm.Press("enter")
	tm.Type("body")
	tm.Press("ctrl+s")
	tm.WaitFor("Save As")
	tm.WaitFor("Weekly plan Q3 Q4.md")
	tm.Press("enter")
	tm.WaitFor("Saved Weekly plan Q3 Q4.md")
	expectFile(t, filepath.Join(tm.Dir(), "Weekly plan Q3 Q4.md"), "# Weekly plan: Q3/Q4\nbody\n")
	quit(t, tm)
}

func TestQA3WelcomeOffersTodaysNoteOnlyWithDailyNotes(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{})
	tm.WaitFor("Start")
	tm.ClickText("Open Today's Note")
	tm.WaitFor(time.Now().Format("2006-01-02") + ".md")
	quit(t, tm)
	off := start(t, launch{config: "[plugins.daily]\nenabled = false\n"})
	off.WaitFor("Start")
	off.ExpectNoText("Open Today's Note")
	quit(t, off)
}

func TestQA3CtrlSlashTogglesAnHTMLComment(t *testing.T) {
	t.Parallel()
	for name, keyboard := range map[string]rig.Keyboard{"legacy": rig.KeyboardLegacy, "kitty": rig.KeyboardKitty} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := vaultWith(t, map[string]string{"c.md": "  first line\nsecond\nthird\n"})
			tm := start(t, launch{dir: dir, args: []string{"c.md"}, keyboard: keyboard})
			tm.WaitFor("first line")
			tm.Press("ctrl+/")
			tm.WaitFor("  <!-- first line -->")
			tm.Press("ctrl+/")
			tm.WaitGone("<!--")
			tm.WaitFor("  first line")
			tm.Press("down", "shift+down", "shift+end")
			tm.Press("ctrl+/")
			tm.WaitFor("<!-- second")
			tm.WaitFor("third -->")
			tm.Press("ctrl+z")
			tm.WaitGone("<!--")
			tm.Press("ctrl+s")
			rowContains(tm, tabRow, "c.md "+closeGlyph)
			expectFile(t, filepath.Join(dir, "c.md"), "  first line\nsecond\nthird\n")
			tm.Press("ctrl+y")
			tm.WaitFor("third -->")
			rowContains(tm, tabRow, "c.md "+dirtyGlyph)
			tm.Press("ctrl+s")
			rowContains(tm, tabRow, "c.md "+closeGlyph)
			expectFile(t, filepath.Join(dir, "c.md"), "  first line\n<!-- second\nthird -->\n")
			quit(t, tm)
		})
	}
}

func TestQA3MiddleClickPastesTheSelectionAtTheClickPoint(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"m.md": "copy me\nhere\n"})
	tm := start(t, launch{dir: dir, args: []string{"m.md"}})
	s := tm.WaitFor("copy me")
	x, y, _ := s.Find("copy me")
	tm.DoubleClick(x+1, y)
	tm.WaitFor("4 selected")
	hx, hy, _ := s.Find("here")
	tm.MiddleClick(hx+4, hy)
	tm.WaitFor("herecopy")
	tm.Press("ctrl+s")
	tm.WaitFor("Saved m.md")
	expectFile(t, filepath.Join(dir, "m.md"), "copy me\nherecopy\n")
	quit(t, tm)
}

func TestQA3SecondInstanceOnTheSameVaultWarnsAndKeepsItsOwnState(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n"})
	first := start(t, launch{home: home, dir: dir, args: []string{"a.md"}, config: autosaveOff})
	expectActive(first, "a.md", "alpha")
	first.Type("mine ")
	qa3Eventually(t, "the first window's snapshot", func() bool { return qa3RecoveryHolding(home, "mine alpha\n") })

	second := start(t, launch{home: home, dir: dir, args: []string{"a.md", "b.md"}, config: autosaveOff})
	second.WaitFor("already open on this vault")
	expectActive(second, "b.md", "bravo")
	second.ExpectNoText("Recover unsaved changes?")
	second.Press("alt+1")
	expectActive(second, "a.md", "alpha")
	quit(t, second)
	if !qa3RecoveryHolding(home, "mine alpha\n") {
		t.Fatal("the second window deleted the first window's recovery copy")
	}
	quit2(t, first, "d")

	third := start(t, launch{home: home, dir: dir, config: autosaveOff})
	expectTabs(third, "a.md")
	third.ExpectNoText("Recover unsaved changes?")
	third.ExpectNoText("already open on this vault")
	quit(t, third)
}

func TestQA3DeckPDFExportUsesTheExportPluginsBrowser(t *testing.T) {
	t.Parallel()
	bin := t.TempDir()
	browser := filepath.Join(bin, "my-browser")
	writeFile(t, browser, "#!/bin/sh\nfor a in \"$@\"; do case \"$a\" in --print-to-pdf=*) printf '%%PDF-from-my-browser' > \"${a#--print-to-pdf=}\";; esac; done\n")
	if err := os.Chmod(browser, 0o755); err != nil {
		t.Fatal(err)
	}
	dir := vaultWith(t, map[string]string{"Talk.md": "# One\n\n---\n\n# Two\n"})
	tm := start(t, launch{dir: dir, args: []string{"Talk.md"}, config: "[plugins.export]\nbrowser = \"" + browser + "\"\n"})
	tm.WaitFor("# One")
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("slides to pdf")
	tm.WaitFor("Deck: Export Slides to PDF")
	tm.Press("enter")
	tm.WaitFor("Talk.pdf", slowWait)
	expectFile(t, filepath.Join(dir, "Talk.pdf"), "%PDF-from-my-browser")
	quit(t, tm)
}
