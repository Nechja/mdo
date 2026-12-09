package links_test

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

func outsideLinkedVault(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	dir, outside := filepath.Join(base, "vault"), filepath.Join(base, "library")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	harness.WriteFile(t, filepath.Join(outside, "shelf", "Zephyrine.md"), "# Zephyrine\n")
	if err := os.Symlink(outside, filepath.Join(dir, "library")); err != nil {
		t.Fatal(err)
	}
	return dir
}

func searchVault(tm *rig.Term) {
	tm.Press("ctrl+t")
	tm.WaitFor("Find Anything")
	tm.Type("zephyr")
}

func TestAFolderLinkedFromOutsideIsNotIndexedButTheUserIsTold(t *testing.T) {
	t.Parallel()
	dir := outsideLinkedVault(t)
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme)}, "Home.md", "# Home")
	tm.WaitFor("Linked folder library is outside the notes folder and isn't indexed")
	searchVault(tm)
	s := tm.WaitFor("zephyr")
	if s.Contains("Zephyrine") {
		t.Fatalf("a note behind an outside link was indexed:\n%s", s.Text())
	}
}

func TestFollowingOutsideLinksIndexesTheLinkedFolder(t *testing.T) {
	t.Parallel()
	dir := outsideLinkedVault(t)
	tm := openNote(t, harness.Launch{Dir: dir, Config: bare(darkTheme) + "\n[vault]\nfollow_outside_symlinks = true\n"}, "Home.md", "# Home")
	searchVault(tm)
	s := tm.WaitFor("Zephyrine")
	if s.Contains("isn't indexed") {
		t.Fatalf("the hint was shown although following is on:\n%s", s.Text())
	}
}
