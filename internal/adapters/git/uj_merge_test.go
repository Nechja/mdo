package git

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/gitstate"
)

func TestUJMergeBranchCleanUpToDateAndConflicted(t *testing.T) {
	t.Parallel()
	dir, r := newRepo(t)
	ctx := context.Background()
	sh(t, dir, "switch", "-qc", "topic")
	write(t, filepath.Join(dir, "b.md"), "new\n")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-qm", "add b")
	sh(t, dir, "switch", "-q", "main")
	write(t, filepath.Join(dir, "c.md"), "main side\n")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-qm", "add c")
	topic := gitstate.Ref{Name: "topic"}
	if _, err := r.Merge(ctx, topic); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "b.md")); err != nil || r.MergeInProgress() {
		t.Fatalf("clean merge did not bring b.md in: %v", err)
	}
	if got := sh(t, dir, "log", "-1", "--format=%s"); !strings.Contains(got, "Merge branch 'topic'") {
		t.Fatalf("merge commit subject = %q", got)
	}
	if out, err := r.Merge(ctx, topic); err != nil || !strings.Contains(out, "Already up to date") {
		t.Fatalf("second merge: %q %v", out, err)
	}
	sh(t, dir, "switch", "-q", "topic")
	write(t, filepath.Join(dir, "a.md"), "one\ntheirs\nthree\n")
	sh(t, dir, "commit", "-qam", "theirs")
	sh(t, dir, "switch", "-q", "main")
	write(t, filepath.Join(dir, "a.md"), "one\nmine\nthree\n")
	sh(t, dir, "commit", "-qam", "mine")
	if _, err := r.Merge(ctx, topic); err == nil || !r.MergeInProgress() {
		t.Fatalf("conflicting merge: %v, in progress %v", err, r.MergeInProgress())
	}
	if err := r.AbortMerge(ctx); err != nil || r.MergeInProgress() {
		t.Fatal(err)
	}
}
