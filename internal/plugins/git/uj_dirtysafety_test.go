package git

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	adaptergit "mdoffice/internal/adapters/git"
	"mdoffice/internal/adapters/osfs"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
)

func isolateGit(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "GIT_") {
			t.Setenv(name, "")
			os.Unsetenv(name)
		}
	}
	global := filepath.Join(home, "gitconfig")
	if err := os.WriteFile(global, []byte("[user]\n\tname = Ines Example\n\temail = ines@example.com\n[init]\n\tdefaultBranch = main\n[commit]\n\tgpgsign = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for k, v := range map[string]string{"HOME": home, "XDG_CONFIG_HOME": home, "GIT_CONFIG_GLOBAL": global, "GIT_CONFIG_NOSYSTEM": "1", "GIT_CEILING_DIRECTORIES": filepath.Dir(home)} {
		t.Setenv(k, v)
	}
}

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func putFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

type syncScene struct {
	remote, mine, mate string
	dirty              map[string]string
}

func newSyncScene(t *testing.T, start, theirs, dirty map[string]string) syncScene {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	isolateGit(t)
	base := t.TempDir()
	s := syncScene{remote: filepath.Join(base, "remote.git"), mine: filepath.Join(base, "mine"), mate: filepath.Join(base, "mate"), dirty: dirty}
	gitIn(t, base, "init", "-q", "--bare", s.remote)
	gitIn(t, base, "clone", "-q", s.remote, s.mine)
	putFiles(t, s.mine, start)
	gitIn(t, s.mine, "add", "-A")
	gitIn(t, s.mine, "commit", "-qm", "start")
	gitIn(t, s.mine, "push", "-q", "-u", "origin", "main")
	gitIn(t, base, "clone", "-q", s.remote, s.mate)
	putFiles(t, s.mate, theirs)
	gitIn(t, s.mate, "add", "-A")
	gitIn(t, s.mate, "commit", "-qm", "theirs")
	gitIn(t, s.mate, "push", "-q")
	putFiles(t, s.mine, dirty)
	return s
}

func (s syncScene) open(t *testing.T) (gitstate.Repo, gitstate.Upstream) {
	t.Helper()
	ctx := context.Background()
	repo, err := adaptergit.NewPort().Open(ctx, s.mine)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Fetch(ctx); err != nil {
		t.Fatal(err)
	}
	u, err := repo.Upstream(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return repo, u
}

func (s syncScene) wantDirtyBack(t *testing.T, when string) {
	t.Helper()
	for name, want := range s.dirty {
		got, err := os.ReadFile(filepath.Join(s.mine, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s: %s = %q (%v), want my bytes %q", when, name, got, err, want)
		}
	}
}

type failingRepo struct {
	gitstate.Repo
	fail  string
	after bool
}

var errInjected = errors.New("injected failure")

func onDisk(repo gitstate.Repo) worktree {
	return worktree{repo: repo, fs: osfs.New(repo.Root()), keep: func(string, []byte, history.Reason) error { return nil }, reason: history.BeforeBulk}
}

func (f failingRepo) step(name string, real func() error) error {
	if f.fail != name {
		return real()
	}
	if f.after {
		_ = real()
	}
	return errInjected
}

func (f failingRepo) RestoreFromHead(ctx context.Context, paths ...string) error {
	return f.step("restore", func() error { return f.Repo.RestoreFromHead(ctx, paths...) })
}

func (f failingRepo) Unstage(ctx context.Context, paths ...string) error {
	return f.step("unstage", func() error { return f.Repo.Unstage(ctx, paths...) })
}

func (f failingRepo) FastForward(ctx context.Context) error {
	return f.step("forward", func() error { return f.Repo.FastForward(ctx) })
}

func (f failingRepo) MergeUpstream(ctx context.Context, message string) error {
	return f.step("merge", func() error { return f.Repo.MergeUpstream(ctx, message) })
}

func (f failingRepo) RebaseOnto(ctx context.Context, onto, from string) error {
	return f.step("rebase", func() error { return f.Repo.RebaseOnto(ctx, onto, from) })
}

var syncStart = map[string]string{
	"notes/plan.md": "# Plan\n\nIntro line.\n\nMiddle.\n\nEnd line.\n",
	"notes/list.md": "# List\n\n- one\n- two\n",
	"src/calc.py":   "def a():\n    return 1\n",
	"quiet.md":      "untouched by them\n",
}

var syncTheirs = map[string]string{
	"notes/plan.md": "# Plan\n\nIntro by Noor.\n\nMiddle.\n\nEnd line.\n",
	"notes/list.md": "# List\n\n- one\n- two\n- three\n",
	"src/calc.py":   "def a():\n    return 10\n",
	"fresh.md":      "their new note\n",
}

var syncDirty = map[string]string{
	"notes/plan.md": "# Plan\n\nIntro line.\n\nMiddle.\n\nEnd by me.\n",
	"notes/list.md": "# List\n\n- uno\n- dos\n",
	"src/calc.py":   "def a():\n    return 1\n\n\ndef b():\n    return 2\n",
	"quiet.md":      "untouched by them, edited by me\n",
	"fresh.md":      "my own new note with the same name\n",
	"loose.txt":     "a loose file of mine\n",
}

func TestUJDirtySyncKeepsEveryTouchedFileInHistoryOrRefuses(t *testing.T) {
	s := newSyncScene(t, syncStart, syncTheirs, syncDirty)
	repo, u := s.open(t)
	plan, err := readDirty(context.Background(), repo, u, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.touched()) == 0 {
		t.Fatal("nothing would be set aside")
	}
	kept := map[string][]byte{}
	keep := func(p string, data []byte, _ history.Reason) error {
		kept[p] = data
		return nil
	}
	if err := keepDirty(plan, true, keep); err != nil {
		t.Fatal(err)
	}
	for _, f := range plan.touched() {
		if string(kept[f.abs]) != syncDirty[f.rel] {
			t.Fatalf("%s set aside without its bytes in history: %q", f.rel, kept[f.abs])
		}
	}
	if err := keepDirty(plan, false, keep); !errors.Is(err, errHistoryOff) {
		t.Fatalf("history off still set edits aside: %v", err)
	}
	broken := func(p string, data []byte, _ history.Reason) error { return errors.New("disk full") }
	if err := keepDirty(plan, true, broken); err == nil {
		t.Fatal("a failed keep did not stop the sync")
	}
}

func TestUJDirtySyncFailureAtAnyStepPutsEveryByteBack(t *testing.T) {
	steps := []struct {
		fail  string
		after bool
	}{{"restore", false}, {"restore", true}, {"forward", false}, {"forward", true}}
	for _, step := range steps {
		name := step.fail
		if step.after {
			name += " after running"
		}
		t.Run(name, func(t *testing.T) {
			s := newSyncScene(t, syncStart, syncTheirs, syncDirty)
			real, u := s.open(t)
			plan, err := readDirty(context.Background(), real, u, false)
			if err != nil {
				t.Fatal(err)
			}
			repo := failingRepo{Repo: real, fail: step.fail, after: step.after}
			if _, _, _, err := integrateWork(context.Background(), onDisk(repo), plan, false); !errors.Is(err, errInjected) {
				t.Fatalf("sync = %v", err)
			}
			s.wantDirtyBack(t, name)
		})
	}
}

func TestUJDirtySyncStagedNewFileComesBackWhenUnstagingFails(t *testing.T) {
	dirty := map[string]string{"fresh.md": "staged copy of mine\n", "notes/plan.md": syncDirty["notes/plan.md"]}
	s := newSyncScene(t, syncStart, syncTheirs, dirty)
	gitIn(t, s.mine, "add", "fresh.md")
	real, u := s.open(t)
	plan, err := readDirty(context.Background(), real, u, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"unstage", "restore"} {
		repo := failingRepo{Repo: real, fail: step, after: true}
		if _, _, _, err := integrateWork(context.Background(), onDisk(repo), plan, false); !errors.Is(err, errInjected) {
			t.Fatalf("%s: sync = %v", step, err)
		}
		s.wantDirtyBack(t, step)
	}
}

func TestUJDirtySyncSucceedsAndKeepsMineMerged(t *testing.T) {
	s := newSyncScene(t, syncStart, syncTheirs, syncDirty)
	repo, u := s.open(t)
	plan, err := readDirty(context.Background(), repo, u, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := integrateWork(context.Background(), onDisk(repo), plan, false); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(s.mine, name))
		return string(data)
	}
	if got := read("notes/plan.md"); got != "# Plan\n\nIntro by Noor.\n\nMiddle.\n\nEnd by me.\n" {
		t.Fatalf("plan = %q", got)
	}
	for _, name := range []string{"quiet.md", "loose.txt"} {
		if got := read(name); got != syncDirty[name] {
			t.Fatalf("%s = %q", name, got)
		}
	}
	if got := read("fresh.md"); !strings.Contains(got, syncDirty["fresh.md"]) || !strings.Contains(got, syncTheirs["fresh.md"]) {
		t.Fatalf("a file we both added lost a side: %q", got)
	}
	if got := read("notes/list.md"); !strings.Contains(got, "uno") || !strings.Contains(got, "three") {
		t.Fatalf("list lost a side: %q", got)
	}
}

func rewrittenScene(t *testing.T) syncScene {
	t.Helper()
	s := newSyncScene(t, syncStart, syncTheirs, nil)
	gitIn(t, s.mine, "pull", "-q", "--no-rebase", "--ff-only")
	putFiles(t, s.mate, map[string]string{"notes/plan.md": "# Plan\n\nIntro rewritten by Noor.\n\nMiddle.\n\nEnd line.\n"})
	gitIn(t, s.mate, "add", "-A")
	gitIn(t, s.mate, "commit", "-q", "--amend", "-m", "theirs again")
	gitIn(t, s.mate, "push", "-q", "--force")
	putFiles(t, s.mine, map[string]string{"mine.md": "my committed note\n"})
	gitIn(t, s.mine, "add", "mine.md")
	gitIn(t, s.mine, "commit", "-qm", "mine")
	gitIn(t, s.mine, "fetch", "-q")
	s.dirty = map[string]string{
		"notes/plan.md": "# Plan\n\nIntro by Noor.\n\nMiddle.\n\nEnd by me.\n",
		"quiet.md":      "untouched by them, edited by me\n",
		"loose.txt":     "a loose file of mine\n",
	}
	putFiles(t, s.mine, s.dirty)
	return s
}

func TestUJUseTheirsAndKeepMyCommitsSetsDirtyEditsAsideInsteadOfAskingForACommit(t *testing.T) {
	s := rewrittenScene(t)
	repo, u := s.open(t)
	if !u.Rewritten {
		t.Fatalf("scene is not a rewritten branch: %+v", u)
	}
	plan, err := readDirty(context.Background(), repo, u, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := replayWork(context.Background(), onDisk(repo), plan); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		data, _ := os.ReadFile(filepath.Join(s.mine, name))
		return string(data)
	}
	if got := read("notes/plan.md"); got != "# Plan\n\nIntro rewritten by Noor.\n\nMiddle.\n\nEnd by me.\n" {
		t.Fatalf("plan = %q", got)
	}
	if read("quiet.md") != s.dirty["quiet.md"] || read("loose.txt") != s.dirty["loose.txt"] || read("mine.md") != "my committed note\n" {
		t.Fatal("an edit or my commit did not come along")
	}
	if gitIn(t, s.mine, "rev-parse", "HEAD~1") != gitIn(t, s.mine, "rev-parse", "origin/main") {
		t.Fatal("my commit is not on top of theirs")
	}
}

func TestUJUseTheirsFailurePutsEveryByteBack(t *testing.T) {
	for _, step := range []struct {
		fail  string
		after bool
	}{{"restore", false}, {"restore", true}, {"rebase", false}} {
		t.Run(step.fail, func(t *testing.T) {
			s := rewrittenScene(t)
			real, u := s.open(t)
			plan, err := readDirty(context.Background(), real, u, true)
			if err != nil {
				t.Fatal(err)
			}
			repo := failingRepo{Repo: real, fail: step.fail, after: step.after}
			if _, _, err := replayWork(context.Background(), onDisk(repo), plan); !errors.Is(err, errInjected) {
				t.Fatalf("replay = %v", err)
			}
			s.wantDirtyBack(t, step.fail)
		})
	}
}

func TestUJDivergedSyncSetsAsideAStagedFileTheyNeverTouched(t *testing.T) {
	s := newSyncScene(t, syncStart, syncTheirs, nil)
	putFiles(t, s.mine, map[string]string{"mine.md": "my committed note\n"})
	gitIn(t, s.mine, "add", "mine.md")
	gitIn(t, s.mine, "commit", "-qm", "mine")
	putFiles(t, s.mine, map[string]string{"quiet.md": "staged by me\n"})
	gitIn(t, s.mine, "add", "quiet.md")
	s.dirty = map[string]string{"quiet.md": "staged, then edited again by me\n"}
	putFiles(t, s.mine, s.dirty)
	repo, u := s.open(t)
	if u.Ahead == 0 || u.Behind == 0 {
		t.Fatalf("scene has not diverged: %+v", u)
	}
	plan, err := readDirty(context.Background(), repo, u, false)
	if err != nil {
		t.Fatal(err)
	}
	kept := map[string]bool{}
	if err := keepDirty(plan, true, func(_ string, data []byte, _ history.Reason) error {
		kept[string(data)] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !kept["staged by me\n"] || !kept[s.dirty["quiet.md"]] {
		t.Fatalf("staged and working copies not both kept: %v", kept)
	}
	if _, _, _, err := integrateWork(context.Background(), onDisk(repo), plan, true); err != nil {
		t.Fatalf("merge with a staged file = %v", err)
	}
	s.wantDirtyBack(t, "after merging")
	if gitIn(t, s.mine, "rev-parse", "HEAD^2") != gitIn(t, s.mine, "rev-parse", "origin/main") {
		t.Fatal("not merged")
	}
}
