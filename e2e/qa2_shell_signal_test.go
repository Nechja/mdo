package e2e

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"mdoffice/e2e/rig"
)

func qa2ProcessIn(t testing.TB, dir string) int {
	t.Helper()
	want, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return processMatching(t, "the mdo process running in "+dir, func(proc string) bool {
		cwd, err := os.Readlink(filepath.Join(proc, "cwd"))
		exe, _ := os.Readlink(filepath.Join(proc, "exe"))
		return err == nil && cwd == want && strings.Contains(filepath.Base(exe), "mdo")
	})
}

func processMatching(t testing.TB, desc string, match func(proc string) bool) int {
	t.Helper()
	if _, err := os.Stat("/proc/self"); err != nil {
		t.Skip("no /proc here to find " + desc)
	}
	found := 0
	qa3Eventually(t, desc, func() bool {
		entries, _ := os.ReadDir("/proc")
		for _, e := range entries {
			pid, err := strconv.Atoi(e.Name())
			if err == nil && match(filepath.Join("/proc", e.Name())) {
				found = pid
				return true
			}
		}
		return false
	})
	return found
}

func TestQA2SignalsKeepUnsavedChangesAndRestoreTheTerminal(t *testing.T) {
	t.Parallel()
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		t.Run(sig.String(), func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			dir := vaultWith(t, map[string]string{"a.md": "alpha\n", "b.md": "bravo\n"})
			tm := start(t, launch{home: home, dir: dir, args: []string{"a.md", "b.md"}, config: autosaveOff})
			tm.WaitFor("bravo")
			tm.Type("B")
			tm.Press("alt+1")
			expectActive(tm, "a.md", "alpha")
			tm.Type("A")
			rowContains(tm, tabRow, "a.md "+dirtyGlyph)
			rowContains(tm, tabRow, "b.md "+dirtyGlyph)
			tm.Press("ctrl+f")
			tm.WaitFor("of ")
			if err := syscall.Kill(qa2ProcessIn(t, dir), sig); err != nil {
				t.Fatal(err)
			}
			if code := tm.WaitExit(); code == 0 {
				t.Fatalf("a %s exit reported success", sig)
			}
			s := tm.Screen()
			if s.AltScreen || s.Mouse != rig.MouseOff || s.BracketedPaste {
				t.Fatalf("terminal not restored after %s: alt=%v mouse=%v paste=%v", sig, s.AltScreen, s.Mouse, s.BracketedPaste)
			}
			if !strings.Contains(tm.Output(), "Unsaved changes were kept") {
				t.Fatalf("the exit message does not mention the kept changes:\n%s", s.Text())
			}
			if kept := recoveryFiles(t, home); len(kept) != 2 {
				t.Fatalf("want two recovery files, found %v", kept)
			}
			expectFile(t, filepath.Join(dir, "a.md"), "alpha\n")
			expectFile(t, filepath.Join(dir, "b.md"), "bravo\n")
			again := start(t, launch{home: home, dir: dir, args: []string{"a.md", "b.md"}, config: autosaveOff})
			again.WaitFor("Recover unsaved changes?")
			again.ExpectText("a.md")
			again.ExpectText("b.md")
			again.Press("enter")
			again.WaitFor("Restored unsaved changes to 2 files")
			rowContains(again, tabRow, "a.md "+dirtyGlyph)
			rowContains(again, tabRow, "b.md "+dirtyGlyph)
			again.Press("alt+1")
			expectActive(again, "a.md", "Aalpha")
			again.Press("alt+2")
			expectActive(again, "b.md", "Bbravo")
			quit2(t, again, dontSave)
		})
	}
}
