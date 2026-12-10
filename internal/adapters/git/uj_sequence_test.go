package git

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/gitstate"
)

func cloneOf(t *testing.T, remote string) (string, *Repo) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "clone")
	sh(t, filepath.Dir(dir), "clone", "-q", remote, dir)
	r, err := New().Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, r
}

func TestUJUpstreamSeesAForcePushThatDroppedCommitsWeHad(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	seed, _ := newRepo(t)
	remote := filepath.Join(t.TempDir(), "shared.git")
	sh(t, seed, "clone", "-q", "--bare", seed, remote)
	tomas, _ := cloneOf(t, remote)
	me, r := cloneOf(t, remote)
	write(t, filepath.Join(tomas, "secret.md"), "oops\n")
	sh(t, tomas, "add", ".")
	sh(t, tomas, "-c", "user.name=Tomás", "commit", "-qm", "leak")
	sh(t, tomas, "push", "-q")
	sh(t, me, "pull", "-q", "--ff-only")
	write(t, filepath.Join(me, "mine.md"), "mine\n")
	sh(t, me, "add", ".")
	sh(t, me, "commit", "-qm", "my note")
	sh(t, tomas, "reset", "-q", "--hard", "HEAD~1")
	write(t, filepath.Join(tomas, "fixed.md"), "clean\n")
	sh(t, tomas, "add", ".")
	sh(t, tomas, "-c", "user.name=Tomás", "commit", "-qm", "redo")
	sh(t, tomas, "push", "-qf")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	u, err := r.Upstream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !u.Rewritten || u.Lost != 1 || u.Mine != 1 || u.Author != "Tomás" || u.Branch() != "main" {
		t.Fatalf("rewrite not seen: %+v", u)
	}
	if err := r.RebaseOnto(ctx, u.Tip, u.Fork); err != nil {
		t.Fatal(err)
	}
	log := sh(t, me, "log", "--format=%s")
	if strings.Contains(log, "leak") || !strings.Contains(log, "my note") || !strings.Contains(log, "redo") {
		t.Fatalf("keep my commits replayed the wrong ones:\n%s", log)
	}
	u, _ = r.Upstream(ctx)
	if u.Rewritten || u.Ahead != 1 || u.Behind != 0 {
		t.Fatalf("after replay %+v", u)
	}
}

func TestUJUpstreamPlainDivergenceIsNotARewrite(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	seed, _ := newRepo(t)
	remote := filepath.Join(t.TempDir(), "shared.git")
	sh(t, seed, "clone", "-q", "--bare", seed, remote)
	other, _ := cloneOf(t, remote)
	me, r := cloneOf(t, remote)
	write(t, filepath.Join(other, "b.md"), "b\n")
	sh(t, other, "add", ".")
	sh(t, other, "commit", "-qm", "theirs")
	sh(t, other, "push", "-q")
	write(t, filepath.Join(me, "c.md"), "c\n")
	sh(t, me, "add", ".")
	sh(t, me, "commit", "-qm", "mine")
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	u, err := r.Upstream(ctx)
	if err != nil || u.Rewritten || u.Ahead != 1 || u.Behind != 1 {
		t.Fatalf("divergence: %+v %v", u, err)
	}
	sh(t, me, "branch", "-q", "--unset-upstream")
	if _, err := r.Upstream(ctx); gitstate.KindOf(err) != gitstate.FailNoUpstream {
		t.Fatalf("no upstream: %v", err)
	}
}

func TestUJOperationAndSequenceForACherryPickConflict(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, r := newRepo(t)
	sh(t, dir, "switch", "-qc", "topic")
	write(t, filepath.Join(dir, "a.md"), "one\ntheirs\nthree\n")
	sh(t, dir, "-c", "user.name=Noor", "commit", "-qam", "pick me")
	sh(t, dir, "switch", "-q", "main")
	write(t, filepath.Join(dir, "a.md"), "one\nmine\nthree\n")
	sh(t, dir, "commit", "-qam", "mine")
	if r.Operation(ctx).Active() {
		t.Fatal("nothing in progress yet")
	}
	cmd := []string{"cherry-pick", "topic"}
	if _, err := r.run(ctx, cmd...); err == nil {
		t.Fatal("cherry-pick did not conflict")
	}
	o := r.Operation(ctx)
	if o.Kind != gitstate.OpCherryPick || o.Author != "Noor" || o.Subject != "pick me" {
		t.Fatalf("operation %+v", o)
	}
	if got := o.Progress("main"); got != "Cherry-picking “pick me”" {
		t.Fatalf("progress %q", got)
	}
	if err := r.Sequence(ctx, o.Kind, gitstate.RebaseAbort); err != nil {
		t.Fatal(err)
	}
	if r.Operation(ctx).Active() || r.OperationInProgress() {
		t.Fatal("abort left the cherry-pick")
	}
}

func TestUJOperationNamesTheRebasedBranchAndOnto(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	dir, r := newRepo(t)
	sh(t, dir, "switch", "-qc", "feat/x")
	write(t, filepath.Join(dir, "a.md"), "one\nmine\nthree\n")
	sh(t, dir, "commit", "-qam", "mine")
	sh(t, dir, "switch", "-q", "main")
	write(t, filepath.Join(dir, "a.md"), "one\ntheirs\nthree\n")
	sh(t, dir, "-c", "user.name=Tomás", "commit", "-qam", "theirs")
	sh(t, dir, "switch", "-q", "feat/x")
	if _, err := r.run(ctx, "rebase", "main"); err == nil {
		t.Fatal("rebase did not conflict")
	}
	o := r.Operation(ctx)
	if o.Kind != gitstate.OpRebase || o.Branch != "feat/x" || o.Onto != "main" || o.Author != "Tomás" || o.Subject != "mine" {
		t.Fatalf("operation %+v", o)
	}
	if got := o.Progress(""); got != "Rebasing feat/x 1/1" {
		t.Fatalf("progress %q", got)
	}
	if err := r.Sequence(ctx, o.Kind, gitstate.RebaseAbort); err != nil || r.Operation(ctx).Active() {
		t.Fatalf("abort: %v", err)
	}
}
