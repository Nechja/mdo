package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"mdoffice/internal/adapters/osfs"
)

func TestTheFileListFollowsWorkspaceChangesWithoutRewalking(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	for _, f := range []string{"a.md", "sub/b.md"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := NewWorkspace(Options{FS: osfs.New(dir), Root: dir})
	want := []string{dir + "/a.md", dir + "/sub/b.md"}
	if got := w.Files(); !slices.Equal(got, want) {
		t.Fatalf("Files = %v", got)
	}
	if err := w.CreateFile(dir + "/c.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Rename(dir+"/sub", dir+"/moved"); err != nil {
		t.Fatal(err)
	}
	if err := w.Delete(dir + "/a.md"); err != nil {
		t.Fatal(err)
	}
	if got := w.Files(); !slices.Equal(got, []string{dir + "/c.md", dir + "/moved/b.md"}) {
		t.Fatalf("Files after changes = %v", got)
	}
}

func TestAFolderListingIsReusedUntilTheFolderChanges(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(dir, old, old); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{FS: osfs.New(dir), Root: dir})
	first, _ := w.List(dir)
	if _, ok := w.listings.dir(dir, ignoreKey(w.settings().Vault.Ignore), old); !ok || len(first) != 1 {
		t.Fatalf("listing not cached: %v", first)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.List(dir); len(got) != 2 {
		t.Fatalf("an outside addition was hidden by the cache: %v", got)
	}
}

func TestFilesWrittenThroughTheTrackedFSAppearInTheFileList(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	w := NewWorkspace(Options{FS: osfs.New(dir), Root: dir})
	if got := w.Files(); len(got) != 0 {
		t.Fatalf("Files = %v", got)
	}
	tracked := w.TrackedFS(osfs.New(dir))
	if err := tracked.MkdirAll(dir + "/gen"); err != nil {
		t.Fatal(err)
	}
	if err := tracked.WriteFile(dir+"/gen/out.md", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := tracked.WriteFile(dir+"/.cache/state.json", []byte("x")); err == nil {
		t.Fatal("wrote into a missing folder")
	}
	if got := w.Files(); !slices.Equal(got, []string{dir + "/gen/out.md"}) {
		t.Fatalf("Files after a plugin write = %v", got)
	}
}

func TestAFolderChangeSeenByTheTreeRefreshesTheFileList(t *testing.T) {
	dir := filepath.ToSlash(t.TempDir())
	if err := os.WriteFile(filepath.Join(dir, "a.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	w := NewWorkspace(Options{FS: osfs.New(dir), Root: dir})
	if got := w.Files(); !slices.Equal(got, []string{dir + "/a.md"}) {
		t.Fatalf("Files = %v", got)
	}
	_, _ = w.List(dir)
	changes := w.FolderChanges()
	if err := os.WriteFile(filepath.Join(dir, "z.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Second)
	if err := os.Chtimes(dir, later, later); err != nil {
		t.Fatal(err)
	}
	_, _ = w.List(dir)
	if w.FolderChanges() == changes {
		t.Fatal("a folder that changed seconds ago went unnoticed")
	}
	files, wait := w.FreshFileLister()()
	if wait != nil {
		files = wait()
	}
	if !slices.Contains(files, dir+"/z.md") {
		t.Fatalf("the file list missed a file created outside: %v", files)
	}
}

func TestListingsFileListDoesNotClobberConcurrentMutation(t *testing.T) {
	var l listings
	now := time.Unix(1_700_000_000, 0)
	got := l.fileList("k", now, func() []string {
		l.changed()
		return []string{"/a.md"}
	})
	if !slices.Equal(got, []string{"/a.md"}) {
		t.Fatalf("got %v", got)
	}
	l.mu.Lock()
	stale := l.stale
	cached := l.files
	l.mu.Unlock()
	if !stale || cached != nil {
		t.Fatalf("expected stale=true and uncached files after concurrent mutation, got stale=%v files=%v", stale, cached)
	}
}
