package plugin

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func isDirOnDisk(dir string) bool {
	info, err := os.Stat(dir)
	return err == nil && info.IsDir()
}

func TestRecentFolderListDropsMissingAndCurrentAndShortensHome(t *testing.T) {
	home := t.TempDir()
	outside := t.TempDir()
	notes := filepath.Join(home, "Notes")
	work := filepath.Join(home, "projects", "Werk Blätter")
	gone := filepath.Join(home, "removed")
	file := filepath.Join(home, "plain.txt")
	for _, dir := range []string{notes, work} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(file, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	recent := []string{notes, gone, work + string(filepath.Separator), file, outside, notes, ""}
	got := RecentFolderList(recent, work, home, isDirOnDisk)
	want := []RecentFolder{
		{Path: notes, Name: "Notes", Short: "~/Notes"},
		{Path: outside, Name: filepath.Base(outside), Short: outside},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestRecentFolderListKeepsOrderAndHandlesNoHome(t *testing.T) {
	a, b, c := t.TempDir(), t.TempDir(), t.TempDir()
	got := RecentFolderList([]string{c, a, b}, a, "", isDirOnDisk)
	if len(got) != 2 || got[0].Path != c || got[1].Path != b || got[0].Short != c {
		t.Fatalf("got %+v", got)
	}
	if got := RecentFolderList([]string{a}, a, "", isDirOnDisk); len(got) != 0 {
		t.Fatalf("only the open folder: got %+v", got)
	}
}
