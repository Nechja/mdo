package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func TestUJTypingThroughTheCloseDialogNeverDiscards(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"w.md": "# W\n\nbody\n"})
	tm := start(t, launch{dir: dir, args: []string{"w.md"}, env: noGit, config: autosaveOff})
	expectActive(tm, "w.md", "body")
	tm.Press("ctrl+end")
	tm.Type("UNSAVED-WORK")
	tm.Press("ctrl+w")
	tm.WaitFor("Save changes to w.md?")
	tm.Type("don't discard, delete nothing")
	tm.WaitStable(300e6)
	disk, _ := os.ReadFile(filepath.Join(dir, "w.md"))
	if !strings.Contains(string(disk), "UNSAVED-WORK") && !tm.Screen().Contains("UNSAVED-WORK") {
		t.Fatalf("typing into the close dialog threw the work away; disk %q\n%s", disk, tm.Screen().Text())
	}
}

func TestUJBrokenHistoryShowsAWarningThatStays(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	writeFile(t, filepath.Join(home, ".config", "mdo", "history"), "not a folder")
	dir := vaultWith(t, map[string]string{"h.md": "# H\n\nORIG-H\n"})
	tm := start(t, launch{home: home, dir: dir, args: []string{"h.md"}, env: noGit})
	expectActive(tm, "h.md", "ORIG-H")
	tm.Press("ctrl+end")
	tm.Type("SAVE-ONE")
	tm.Press("ctrl+s")
	tm.WaitFor("History not saving", slowWait)
	tm.WaitFor("cannot keep earlier versions right now")
	tm.Press("esc")
	tm.WaitStable(500e6)
	if !tm.Screen().Contains("History not saving") {
		t.Fatalf("the history warning did not stay:\n%s", tm.Screen().Text())
	}
}

func TestUJBinaryLookingNoteOpensReadOnly(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, nil)
	if err := os.WriteFile(filepath.Join(dir, "program.md"), []byte(strings.Repeat("\xde\xad\xbe\xef\x01\x02", 85)), 0o644); err != nil {
		t.Fatal(err)
	}
	tm := start(t, launch{dir: dir, args: []string{"program.md"}, env: noGit})
	tm.WaitFor("does not look like text", slowWait)
	tm.Type("ZZ")
	tm.Press("ctrl+s")
	tm.WaitStable(300e6)
	if got, _ := os.ReadFile(filepath.Join(dir, "program.md")); string(got) != strings.Repeat("\xde\xad\xbe\xef\x01\x02", 85) {
		t.Fatalf("a binary-looking file was changed on disk: %q", got[:min(len(got), 16)])
	}
}

func TestUJSwappedLinkAsksWhichFileInsteadOfMerging(t *testing.T) {
	t.Parallel()
	dir := vaultWith(t, map[string]string{"a.md": "CONTENT-OF-A\n", "b.md": "CONTENT-OF-B\n"})
	link := filepath.Join(dir, "link.md")
	if err := os.Symlink("a.md", link); err != nil {
		t.Skip("symlinks unsupported here")
	}
	tm := start(t, launch{dir: dir, args: []string{"link.md"}, env: noGit})
	expectActive(tm, "link.md", "CONTENT-OF-A")
	tm.Press("ctrl+end")
	tm.Type("MINE")
	tm.WaitStable(200e6)
	os.Remove(link)
	if err := os.Symlink("b.md", link); err != nil {
		t.Fatal(err)
	}
	s := tm.WaitForFunc("the swapped link dialog", func(s *rig.Screen) bool { return s.Contains("now points to b.md") }, slowWait)
	if s.Contains("Merge Both") {
		t.Fatalf("offered to merge two different files:\n%s", s.Text())
	}
	for name, want := range map[string]string{"a.md": "CONTENT-OF-A\n", "b.md": "CONTENT-OF-B\n"} {
		if got, _ := os.ReadFile(filepath.Join(dir, name)); string(got) != want {
			t.Fatalf("%s changed: %q", name, got)
		}
	}
}
