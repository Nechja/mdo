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
			t.Skip("symlinks unavailable:", err)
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

func walkNames(t *testing.T, f *FS) []string {
	t.Helper()
	var seen []string
	if err := f.Walk("", func(p string, info fs.FileInfo) error {
		seen = append(seen, p)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	slices.Sort(seen)
	return seen
}

func TestOutsideLinkedFoldersAreReportedOrFollowedOnRequest(t *testing.T) {
	base := t.TempDir()
	home := filepath.Join(base, "home")
	vault, outside := filepath.Join(home, "vault"), filepath.Join(base, "library")
	t.Setenv("HOME", home)
	for _, d := range []string{vault, filepath.Join(outside, "deep")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for name, body := range map[string]string{
		filepath.Join(vault, "a.md"):              "a",
		filepath.Join(outside, "deep", "book.md"): "b",
		filepath.Join(home, "diary.md"):           "d",
	} {
		if err := os.WriteFile(name, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for link, target := range map[string]string{
		filepath.Join(vault, "library"):         outside,
		filepath.Join(vault, "root"):            "/",
		filepath.Join(vault, "home"):            home,
		filepath.Join(outside, "deep", "again"): outside,
	} {
		if err := os.Symlink(target, link); err != nil {
			t.Skip("symlinks unavailable:", err)
		}
	}
	f := New(vault)
	if got := walkNames(t, f); !slices.Equal(got, []string{"a.md"}) {
		t.Fatalf("walked %v with following off", got)
	}
	if got := f.OutsideLinks(); !slices.Equal(got, []string{"home", "library", "root"}) {
		t.Fatalf("outside links %v", got)
	}
	if !f.FollowOutsideLinks(true) {
		t.Fatal("turning following on reported no change")
	}
	if got := walkNames(t, f); !slices.Equal(got, []string{"a.md", "library/deep/book.md"}) {
		t.Fatalf("walked %v with following on", got)
	}
}
