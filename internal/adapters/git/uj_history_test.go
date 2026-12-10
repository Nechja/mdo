package git

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/gitstate"
)

func TestUJLogSinceReadsTheWholeRangeAfterTheStart(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, r := newRepo(t)
	start := strings.TrimSpace(sh(t, dir, "rev-parse", "HEAD"))
	for i := range 3 {
		write(t, filepath.Join(dir, "a.md"), strings.Repeat("x", i+1))
		sh(t, dir, "commit", "-qam", "later")
	}
	got, err := r.LogSince(ctx, start)
	if err != nil || len(got) != 3 {
		t.Fatalf("since = %d %v", len(got), err)
	}
	all, err := r.LogSince(ctx, "")
	if err != nil || len(all) != 4 {
		t.Fatalf("all = %d %v", len(all), err)
	}
	if _, err := r.LogSince(ctx, "0123456789abcdef0123456789abcdef01234567"); err == nil {
		t.Fatal("a start that is not in the history was accepted")
	}
	if _, err := r.LogSince(ctx, "--all"); err == nil {
		t.Fatal("option taken for a start")
	}
}

func TestUJCommitFilesListsTheFirstCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, r := newRepo(t)
	write(t, filepath.Join(dir, "sub", "b.md"), "b")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-qm", "second")
	roots, err := r.RootCommits(ctx)
	if err != nil || len(roots) != 1 {
		t.Fatal(roots, err)
	}
	if files, err := r.CommitFiles(ctx, roots[0].Hash); err != nil || !slices.Equal(files, []string{"a.md"}) {
		t.Fatalf("root files = %q %v", files, err)
	}
	if files, err := r.CommitFiles(ctx, "HEAD"); err != nil || !slices.Equal(files, []string{"sub/b.md"}) {
		t.Fatalf("head files = %q %v", files, err)
	}
}

func TestUJHistoryOfAnUnbornRepoIsEmpty(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sh(t, dir, "init", "-q")
	r, err := New().Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if h, err := gitstate.ReadHistory(context.Background(), repoPort{r}, gitstate.Since{}); err != nil || h.Authorship != gitstate.HistoryEmpty {
		t.Fatalf("%v %v", h.Authorship, err)
	}
}
