package links_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
)

const riskyNote = "# Risky\n\n[share](smb://server/share)\n[mail](mailto:a@example.org)\n[secret](../outside.txt)\n"

func TestUnusualLinkSchemesAndFilesOutsideTheVaultAskBeforeOpening(t *testing.T) {
	t.Parallel()
	script, log := openerScript(t)
	base := t.TempDir()
	dir := filepath.Join(base, "vault")
	harness.CopyTree(t, filepath.Join("testdata", "vault"), dir)
	harness.WriteFile(t, filepath.Join(dir, "Risky.md"), riskyNote)
	harness.WriteFile(t, filepath.Join(base, "outside.txt"), "outside\n")
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme), Env: []string{"MDO_OPENER=" + script}}, "Risky.md", "# Risky")

	cursorOn(t, tm, "[mail]", 2)
	tm.Press("ctrl+]")
	tm.WaitFor("Opened mailto:a@example.org")

	cursorOn(t, tm, "[share]", 2)
	tm.Press("ctrl+]")
	tm.WaitFor("is a smb: link")
	tm.Press("enter")
	tm.WaitGone("is a smb: link")

	cursorOn(t, tm, "[secret]", 2)
	tm.Press("ctrl+]")
	tm.WaitFor("Open file outside the notes folder?")
	tm.Press("esc")
	tm.WaitGone("Open file outside the notes folder?")
	if got := harness.ReadFile(t, log); got != "mailto:a@example.org\n" {
		t.Fatalf("declining still opened something: %q", got)
	}

	cursorOn(t, tm, "[share]", 2)
	tm.Press("ctrl+]")
	s := tm.WaitFor("is a smb: link")
	_, y, _ := s.Find("Cancel")
	x := strings.Index(s.Line(y), "Open")
	if x < 0 {
		t.Fatalf("no Open button beside Cancel:\n%s", s.Text())
	}
	tm.Click(len([]rune(s.Line(y)[:x]))+1, y)
	tm.WaitFor("Opened smb://server/share")
	if got := harness.ReadFile(t, log); got != "mailto:a@example.org\nsmb://server/share\n" {
		t.Fatalf("the opener was called with %q", got)
	}
}

func TestANewNoteThroughALinkedFolderOutsideTheVaultIsRefused(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir, outside := filepath.Join(base, "vault"), filepath.Join(base, "elsewhere")
	harness.CopyTree(t, filepath.Join("testdata", "vault"), dir)
	harness.WriteFile(t, filepath.Join(dir, "Escape.md"), "# Escape\n\n[[out/Planted]]\n")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme)}, "Escape.md", "# Escape")
	cursorOn(t, tm, "[[out/Planted]]", 4)
	tm.Press("ctrl+]")
	tm.WaitFor("outside the notes folder")
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("a note was created outside the vault: %v", entries)
	}
}
