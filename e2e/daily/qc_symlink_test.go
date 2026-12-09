package daily_test

import (
	"os"
	"path/filepath"
	"testing"

	"mdoffice/e2e/harness"
)

func TestADailyFolderThatLinksOutOfTheVaultIsRefused(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	dir, outside := filepath.Join(base, "vault"), filepath.Join(base, "elsewhere")
	harness.WriteFile(t, filepath.Join(dir, "Home.md"), "# Home\n")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "journal")); err != nil {
		t.Fatal(err)
	}
	tm := start(t, harness.Launch{Dir: dir, Args: []string{"Home.md"}, Config: "[plugins.daily]\nfolder = \"journal\"\n"})
	tm.WaitFor("# Home")
	palette(tm, "Open Today's Note")
	tm.WaitFor("outside the notes folder")
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatalf("a daily note was written outside the vault: %v %v", entries, err)
	}
}
