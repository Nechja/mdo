package git

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

func TestUJBackupCommitAlwaysUsesTheBackupIdentity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, r := newRepo(t)
	write(t, filepath.Join(dir, "a.md"), "changed\n")
	if err := r.StageAll(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Untrusted().Commit(ctx, CommitOptions{Message: "backup: now", Name: "MDO backup", Email: "mdo@localhost"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(sh(t, dir, "log", "-1", "--format=%an <%ae> / %cn <%ce>")); got != "MDO backup <mdo@localhost> / MDO backup <mdo@localhost>" {
		t.Fatalf("backup commit identity %q", got)
	}
	if got := sh(t, dir, "config", "--local", "--list"); strings.Contains(got, "user.") {
		t.Fatalf("backup wrote an identity into the repository: %q", got)
	}
}

func TestUJRootCommitsFindTheFirstCommit(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, r := newRepo(t)
	write(t, filepath.Join(dir, "a.md"), "changed\n")
	sh(t, dir, "commit", "-qam", "second")
	roots, err := r.RootCommits(ctx)
	if err != nil || len(roots) != 1 || roots[0].Subject != "first" {
		t.Fatalf("roots = %+v, %v", roots, err)
	}
}
