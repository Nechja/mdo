package osfs

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestWalkStaysInsideTheVaultAndSurvivesLinkCycles(t *testing.T) {
	base := t.TempDir()
	vault, outside := filepath.Join(base, "vault"), filepath.Join(base, "outside")
	for _, d := range []string{filepath.Join(vault, "notes"), outside} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		filepath.Join(vault, "notes", "a.md"): "a",
		filepath.Join(outside, "secret.md"):   "s",
	} {
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		filepath.Join(vault, "root"):          "/",
		filepath.Join(vault, "away"):          outside,
		filepath.Join(vault, "notes", "loop"): filepath.Join(vault, "notes"),
		filepath.Join(vault, "alias"):         filepath.Join(vault, "notes"),
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	var seen []string
	err := New(vault).Walk("", func(p string, info fs.FileInfo) error {
		seen = append(seen, p)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(seen)
	if len(seen) != 1 || (seen[0] != "notes/a.md" && seen[0] != "alias/a.md") {
		t.Fatalf("walked %v", seen)
	}
}
