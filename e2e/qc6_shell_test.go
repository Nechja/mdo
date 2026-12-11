package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestQC6RecoveryOfAFileMovedAfterACrash(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md"}, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Type("precious ")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	if err := syscall.Kill(qa2ProcessIn(t, dir), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	tm.WaitExit()
	if err := os.Rename(filepath.Join(dir, "a.md"), filepath.Join(dir, "moved.md")); err != nil {
		t.Fatal(err)
	}
	again := start(t, launch{home: home, dir: dir, config: autosaveOff})
	again.WaitFor("precious", 10*time.Second)
	again.WaitFor("a.md as untitled")
}

func TestQC6SaveDoesNotClobberAFileThatTurnedBinary(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"c.md": "charlie\n"})
	tm := start(t, launch{dir: dir, args: []string{"c.md"}, config: autosaveOff})
	tm.WaitFor("charlie")
	tm.Type("mine ")
	rowContains(tm, tabRow, "c.md "+dirtyGlyph)
	theirs := "their\x00data\n"
	writeFile(t, filepath.Join(dir, "c.md"), theirs)
	tm.Press("ctrl+s")
	tm.WaitFor("File changed on disk")
	expectFile(t, filepath.Join(dir, "c.md"), theirs)
}

func TestQC6AFileThatTurnedBinaryUnderACleanTabIsNotOverwritten(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"c.md": "charlie\n"})
	tm := start(t, launch{dir: dir, args: []string{"c.md"}, config: autosaveOff})
	tm.WaitFor("charlie")
	theirs := "their\x00data\n"
	writeFile(t, filepath.Join(dir, "c.md"), theirs)
	tm.Blur()
	tm.Focus()
	tm.WaitFor("File changed on disk")
	tm.Press("esc")
	tm.WaitGone("File changed on disk")
	expectFile(t, filepath.Join(dir, "c.md"), theirs)
}

func TestQC6QuickOpenListsTheRealFolderNotItsAlias(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"notes/zebra.md": "# Zebra\n"})
	if err := os.Symlink("notes", filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	tm := start(t, launch{dir: dir, args: []string{"README.md"}, config: autosaveOff})
	tm.WaitFor("Markdown Office sample vault")
	tm.Press("ctrl+p")
	tm.WaitFor("Quick Open")
	tm.Type("zebra")
	tm.WaitFor("notes/zebra.md")
}

func TestQC6RenamingADirtyFileLeavesNoStaleRecovery(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, map[string]string{"a.md": "alpha\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"a.md"}, config: autosaveOff})
	tm.WaitFor("alpha")
	tm.Type("precious ")
	rowContains(tm, tabRow, "a.md "+dirtyGlyph)
	qa3Eventually(t, "a recovery file", func() bool { return len(recoveryFiles(t, home)) == 1 })
	rightClickTree(t, tm, "a.md")
	tm.ClickText("Rename…")
	tm.WaitFor("New name for a.md")
	tm.Press("ctrl+a")
	tm.Type("b.md")
	tm.Press("enter")
	tm.WaitFor("Renamed to b.md")
	if err := syscall.Kill(qa2ProcessIn(t, dir), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	tm.WaitExit()
	again := start(t, launch{home: home, dir: dir, config: autosaveOff})
	again.WaitFor("Recover unsaved changes?")
	again.Press("enter")
	again.WaitFor("Restored unsaved changes to b.md")
	again.WaitStable(time.Second)
	if strings.Contains(again.Screen().Text(), "Untitled") {
		t.Fatalf("a stale recovery came back as an untitled copy:\n%s", again.Screen().Text())
	}
}

func TestQC6OpenRecentSkipsFilesThatAreGone(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"gone.md": "doomed\n", "kept.md": "kept\n"})
	tm := start(t, launch{dir: dir, args: []string{"kept.md", "gone.md"}, config: autosaveOff})
	tm.WaitFor("doomed")
	tm.Press("ctrl+w")
	tm.WaitFor("kept")
	if err := os.Remove(filepath.Join(dir, "gone.md")); err != nil {
		t.Fatal(err)
	}
	tm.ClickText("File")
	tm.WaitFor("Open Recent")
	tm.ClickText("Open Recent")
	tm.WaitFor("kept.md", time.Second)
	tm.WaitStable(300 * time.Millisecond)
	tm.ExpectNoText("gone.md")
}

func TestQC6RecoveryOfANeverSavedFileIsOfferedOnce(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	dir := vaultWith(t, nil)
	tm := start(t, launch{home: home, dir: dir, args: []string{"fresh.md"}, config: autosaveOff})
	tm.WaitFor("fresh.md")
	tm.Type("precious words")
	tm.WaitFor("precious words")
	rowContains(tm, tabRow, "fresh.md "+dirtyGlyph)
	if err := syscall.Kill(qa2ProcessIn(t, dir), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	tm.WaitExit()
	again := start(t, launch{home: home, dir: dir, args: []string{"fresh.md"}, config: autosaveOff})
	again.WaitFor("Recover unsaved changes?")
	again.Press("enter")
	again.WaitFor("Restored unsaved changes to fresh.md")
	again.WaitFor("precious words")
	again.WaitStable(500 * time.Millisecond)
	if text := again.Screen().Text(); strings.Contains(text, "Untitled") || strings.Contains(text, "Could not restore") {
		t.Fatalf("the recovery was restored twice:\n%s", text)
	}
}
