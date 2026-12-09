package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/gitstate"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "mdo-git-home")
	if err != nil {
		panic(err)
	}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "GIT_") {
			_ = os.Unsetenv(name)
		}
	}
	global := filepath.Join(home, "gitconfig")
	_ = os.WriteFile(global, []byte("[user]\n\tname = Test\n\temail = test@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n"), 0o644)
	for k, v := range map[string]string{
		"HOME": home, "XDG_CONFIG_HOME": home, "GIT_CONFIG_GLOBAL": global, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_CEILING_DIRECTORIES": os.TempDir(), "GIT_AUTHOR_DATE": "2026-01-02T03:04:05Z", "GIT_COMMITTER_DATE": "2026-01-02T03:04:05Z",
	} {
		_ = os.Setenv(k, v)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

func sh(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newRepo(t *testing.T) (string, *Repo) {
	t.Helper()
	dir := t.TempDir()
	sh(t, dir, "init", "-q")
	write(t, filepath.Join(dir, "a.md"), "one\ntwo\nthree\n")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-qm", "first")
	r, err := New().Open(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, r
}

func TestOpenFindsRootFromSubdirAndRejectsPlainFolders(t *testing.T) {
	t.Parallel()
	dir, _ := newRepo(t)
	write(t, filepath.Join(dir, "sub", "deep", "x.md"), "x")
	r, err := New().Open(context.Background(), filepath.Join(dir, "sub", "deep"))
	if err != nil || r.Root != dir || r.Bare || r.Worktree() {
		t.Fatalf("%+v %v", r, err)
	}
	if rel, ok := r.Rel(filepath.Join(dir, "sub", "deep", "x.md")); !ok || rel != "sub/deep/x.md" {
		t.Fatalf("rel %q %v", rel, ok)
	}
	if _, err := New().Open(context.Background(), t.TempDir()); !errors.Is(err, ErrNotRepo) {
		t.Fatalf("plain folder: %v", err)
	}
}

func TestOpenBareAndLinkedWorktree(t *testing.T) {
	t.Parallel()
	dir, _ := newRepo(t)
	bare := filepath.Join(t.TempDir(), "remote.git")
	sh(t, dir, "clone", "-q", "--bare", dir, bare)
	r, err := New().Open(context.Background(), bare)
	if err != nil || !r.Bare {
		t.Fatalf("bare %+v %v", r, err)
	}
	wt := filepath.Join(t.TempDir(), "wt")
	sh(t, dir, "worktree", "add", "-q", wt)
	r, err = New().Open(context.Background(), wt)
	if err != nil || !r.Worktree() || r.Root != wt {
		t.Fatalf("worktree %+v %v", r, err)
	}
	if _, err := r.Status(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestStatusHandlesAwkwardNamesAndRenames(t *testing.T) {
	t.Parallel()
	dir, r := newRepo(t)
	ctx := context.Background()
	names := []string{"with space.md", "ünï 日本.md", "line\nbreak.md"}
	for _, n := range names {
		write(t, filepath.Join(dir, n), "x\n")
	}
	sh(t, dir, "mv", "a.md", "b c.md")
	s, err := r.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if e, ok := s.Lookup(n); !ok || !e.Untracked() {
			t.Errorf("%q missing: %+v", n, s.Entries)
		}
	}
	if e, ok := s.Lookup("b c.md"); !ok || e.Kind != gitstate.Renamed || e.Orig != "a.md" {
		t.Fatalf("rename: %+v", s.Entries)
	}
	if s.Branch.Head != "main" {
		t.Fatalf("branch %+v", s.Branch)
	}
	if err := r.Stage(ctx, names...); err != nil {
		t.Fatal(err)
	}
	if err := r.Unstage(ctx, names[2]); err != nil {
		t.Fatal(err)
	}
	s, _ = r.Status(ctx)
	if e, _ := s.Lookup(names[2]); !e.Untracked() {
		t.Fatalf("unstage newline name: %+v", e)
	}
	if e, _ := s.Lookup(names[1]); !e.Staged() {
		t.Fatalf("stage unicode name: %+v", e)
	}
}

func TestWriteIndexStagesContentKeepingWorkingTree(t *testing.T) {
	t.Parallel()
	dir, r := newRepo(t)
	ctx := context.Background()
	write(t, filepath.Join(dir, "a.md"), "ONE\ntwo\nTHREE\n")
	if err := r.WriteIndex(ctx, "a.md", []byte("ONE\ntwo\nthree\n")); err != nil {
		t.Fatal(err)
	}
	staged := sh(t, dir, "diff", "--cached", "--no-color")
	if !strings.Contains(staged, "+ONE") || strings.Contains(staged, "THREE") {
		t.Fatalf("staged diff:\n%s", staged)
	}
	if got, _ := r.Show(ctx, "", "a.md"); string(got) != "ONE\ntwo\nthree\n" {
		t.Fatalf("index %q", got)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.md")); string(got) != "ONE\ntwo\nTHREE\n" {
		t.Fatalf("worktree changed: %q", got)
	}
}

func TestCommitFailuresAreClassified(t *testing.T) {
	t.Parallel()
	dir, r := newRepo(t)
	ctx := context.Background()
	_, err := r.Commit(ctx, CommitOptions{Message: "nothing"})
	if KindOf(err) != gitstate.FailNothingToCommit {
		t.Fatalf("nothing to commit: %v (%d)", err, KindOf(err))
	}
	write(t, filepath.Join(dir, ".git", "hooks", "pre-commit"), "#!/bin/sh\necho 'lint: trailing space in a.md' >&2\nexit 1\n")
	_ = os.Chmod(filepath.Join(dir, ".git", "hooks", "pre-commit"), 0o755)
	write(t, filepath.Join(dir, "a.md"), "changed\n")
	_, err = r.Commit(ctx, CommitOptions{Message: "msg", All: true})
	if KindOf(err) != gitstate.FailHook || !strings.Contains(Output(err), "trailing space") {
		t.Fatalf("hook: %v (%d)", err, KindOf(err))
	}
	_ = os.Remove(filepath.Join(dir, ".git", "hooks", "pre-commit"))
	if _, err := r.Commit(ctx, CommitOptions{Message: "second\n\nbody", All: true}); err != nil {
		t.Fatal(err)
	}
	if got := r.LastMessage(ctx); got != "second\n\nbody" {
		t.Fatalf("message %q", got)
	}
	if _, err := r.Commit(ctx, CommitOptions{Message: "second, amended", Amend: true}); err != nil {
		t.Fatal(err)
	}
	if log, _ := r.Log(ctx, "a.md", 10); len(log) != 2 || log[0].Subject != "second, amended" {
		t.Fatalf("log %+v", log)
	}
}

func TestIndexLockIsRetriedThenExplained(t *testing.T) {
	t.Parallel()
	dir, r := newRepo(t)
	write(t, filepath.Join(dir, "a.md"), "x\n")
	lock := filepath.Join(dir, ".git", "index.lock")
	write(t, lock, "")
	err := r.Stage(context.Background(), "a.md")
	if KindOf(err) != gitstate.FailIndexLocked {
		t.Fatalf("locked: %v", err)
	}
	_ = os.Remove(lock)
	if err := r.Stage(context.Background(), "a.md"); err != nil {
		t.Fatal(err)
	}
}

func TestPublishPullAndDivergedPull(t *testing.T) {
	t.Parallel()
	dir, r := newRepo(t)
	ctx := context.Background()
	remote := filepath.Join(t.TempDir(), "remote.git")
	sh(t, dir, "init", "-q", "--bare", remote)
	sh(t, dir, "remote", "add", "origin", remote)
	if err := r.Push(ctx); KindOf(err) != gitstate.FailNoUpstream {
		t.Fatalf("push without upstream: %v", err)
	}
	if err := r.Publish(ctx, "origin", "main"); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "other")
	sh(t, dir, "clone", "-q", remote, other)
	write(t, filepath.Join(other, "b.md"), "theirs\n")
	sh(t, other, "add", ".")
	sh(t, other, "commit", "-qm", "theirs")
	sh(t, other, "push", "-q")
	write(t, filepath.Join(dir, "c.md"), "mine\n")
	sh(t, dir, "add", ".")
	sh(t, dir, "commit", "-qm", "mine")
	if err := r.Push(ctx); KindOf(err) != gitstate.FailRejected {
		t.Fatalf("rejected push: %v", err)
	}
	if err := r.Pull(ctx); KindOf(err) != gitstate.FailDiverged {
		t.Fatalf("diverged pull: %v", err)
	}
	if err := r.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	s, _ := r.Status(ctx)
	if s.Branch.Ahead != 1 || s.Branch.Behind != 1 || s.Branch.Upstream != "origin/main" {
		t.Fatalf("%+v", s.Branch)
	}
}

func TestBlameUsesUnsavedContents(t *testing.T) {
	t.Parallel()
	_, r := newRepo(t)
	lines, err := r.Blame(context.Background(), "a.md", []byte("one\nnew\ntwo\nthree\n"))
	if err != nil || len(lines) != 4 {
		t.Fatalf("%v %+v", err, lines)
	}
	if !lines[1].Commit.Uncommitted() || lines[2].Commit.Uncommitted() || lines[2].Commit.Subject != "first" || lines[2].Commit.Author != "Test" {
		t.Fatalf("%+v %+v", lines[1].Commit, lines[2].Commit)
	}
}

func TestBranchesSwitchCreateDelete(t *testing.T) {
	t.Parallel()
	_, r := newRepo(t)
	ctx := context.Background()
	if err := r.CreateBranch(ctx, "topic"); err != nil {
		t.Fatal(err)
	}
	refs, _ := r.Refs(ctx)
	if len(refs) != 2 {
		t.Fatalf("%+v", refs)
	}
	var main gitstate.Ref
	for _, ref := range refs {
		if ref.Name == "main" {
			main = ref
		}
		if ref.Name == "topic" && !ref.Current {
			t.Fatal("topic not current")
		}
	}
	if err := r.DeleteBranch(ctx, "topic", false); err == nil {
		t.Fatal("deleted the checked-out branch")
	}
	if err := r.Switch(ctx, main); err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteBranch(ctx, "topic", false); err != nil {
		t.Fatal(err)
	}
}

func TestOutputCapKillsGit(t *testing.T) {
	t.Parallel()
	dir, _ := newRepo(t)
	write(t, filepath.Join(dir, "big.txt"), strings.Repeat("x", 1<<20))
	c := New()
	_, err := c.run(context.Background(), call{dir: dir, args: []string{"hash-object", "--stdin"}, stdin: nil, limit: 4})
	if err == nil {
		_, err = c.run(context.Background(), call{dir: dir, args: []string{"cat-file", "-p", "HEAD"}, limit: 8})
	}
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("got %v", err)
	}
}

func TestMissingGitIsReported(t *testing.T) {
	t.Parallel()
	c := &Client{look: func(string) (string, error) { return "", exec.ErrNotFound }}
	if c.Available() {
		t.Fatal("available")
	}
	if _, err := c.Open(context.Background(), t.TempDir()); !errors.Is(err, ErrNoGit) {
		t.Fatal(err)
	}
}

func TestCancelStopsGit(t *testing.T) {
	t.Parallel()
	dir, r := newRepo(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Status(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("%v", err)
	}
	_ = dir
}

func TestWatcherSignalsIndexChanges(t *testing.T) {
	t.Parallel()
	dir, r := newRepo(t)
	w, err := Watch(r.WatchPaths(), dir)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	write(t, filepath.Join(dir, "a.md"), "changed\n")
	sh(t, dir, "add", "a.md")
	select {
	case <-w.Events():
	case <-time.After(10 * time.Second):
		t.Fatal("no event")
	}
}
