package git

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"mdoffice/internal/core/gitstate"
)

var ErrNotRepo = gitstate.ErrNotRepo

type Repo struct {
	c         *Client
	Root      string
	GitDir    string
	CommonDir string
	Bare      bool
	guard     *guardCache
	untrusted bool
}

func (r *Repo) Untrusted() *Repo {
	c := *r
	c.untrusted = true
	return &c
}

func (r *Repo) Worktree() bool { return r.GitDir != r.CommonDir }

func (c *Client) Open(ctx context.Context, dir string) (*Repo, error) {
	out, err := c.run(ctx, call{dir: dir, readOnly: true, args: []string{"rev-parse", "--is-bare-repository", "--is-inside-work-tree", "--absolute-git-dir", "--git-common-dir"}})
	if err != nil {
		if KindOf(err) == gitstate.FailNotRepo {
			return nil, ErrNotRepo
		}
		return nil, err
	}
	lines := strings.Split(strings.TrimRight(string(out), "\n"), "\n")
	if len(lines) < 4 {
		return nil, ErrNotRepo
	}
	r := &Repo{c: c, Bare: lines[0] == "true" || lines[1] != "true", GitDir: filepath.Clean(lines[2]), CommonDir: lines[3], guard: &guardCache{}}
	if !filepath.IsAbs(r.CommonDir) {
		r.CommonDir = filepath.Join(dir, r.CommonDir)
	}
	r.CommonDir = filepath.Clean(r.CommonDir)
	if r.Bare {
		r.Root = r.GitDir
		return r, nil
	}
	top, err := c.run(ctx, call{dir: dir, readOnly: true, args: []string{"rev-parse", "--show-toplevel"}})
	if err != nil {
		return nil, err
	}
	r.Root = filepath.Clean(strings.TrimRight(string(top), "\n"))
	return r, nil
}

func (c *Client) Init(ctx context.Context, dir string) (*Repo, error) {
	if _, err := c.run(ctx, call{dir: dir, args: []string{"init", "-q"}}); err != nil {
		return nil, err
	}
	return c.Open(ctx, dir)
}

func (r *Repo) run(ctx context.Context, args ...string) ([]byte, error) {
	return r.write(ctx, call{dir: r.Root, args: args, retry: true})
}

func (r *Repo) write(ctx context.Context, k call) ([]byte, error) {
	if !r.untrusted {
		return r.c.run(ctx, k)
	}
	extra, err := r.guards(ctx)
	if err != nil {
		return nil, err
	}
	k.extra, k.guarded = extra, true
	return r.c.run(ctx, k)
}

func (r *Repo) read(ctx context.Context, args ...string) ([]byte, error) {
	return r.readIn(ctx, call{dir: r.Root, args: args, readOnly: true})
}

func (r *Repo) readIn(ctx context.Context, k call) ([]byte, error) {
	extra, err := r.guards(ctx)
	if err != nil {
		return nil, err
	}
	k.extra = extra
	return r.c.run(ctx, k)
}

func (r *Repo) Rel(path string) (string, bool) {
	rel, err := filepath.Rel(r.Root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		resolved, rerr := filepath.EvalSymlinks(path)
		if rerr != nil {
			return "", false
		}
		root, rerr := filepath.EvalSymlinks(r.Root)
		if rerr != nil {
			return "", false
		}
		if rel, err = filepath.Rel(root, resolved); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "", false
		}
	}
	if rel == "." {
		return "", false
	}
	return filepath.ToSlash(rel), true
}

func (r *Repo) Abs(rel string) string { return filepath.Join(r.Root, filepath.FromSlash(rel)) }

func (r *Repo) Status(ctx context.Context) (gitstate.Status, error) {
	out, err := r.read(ctx, "status", "--porcelain=v2", "-z", "--branch", "--show-stash", "--untracked-files=all", "--ignore-submodules=dirty")
	if err != nil {
		return gitstate.Status{}, err
	}
	return gitstate.ParseStatus(out)
}

func spec(rev, path string) string {
	if rev == "" {
		return ":" + path
	}
	return rev + ":" + path
}

func (r *Repo) Show(ctx context.Context, rev, path string) ([]byte, error) {
	data, err := r.read(ctx, "cat-file", "blob", spec(rev, path))
	if err == nil {
		return data, nil
	}
	var failed *Error
	if !errors.As(err, &failed) || !r.absent(ctx, rev, path) {
		return nil, err
	}
	return nil, &fs.PathError{Op: "show", Path: spec(rev, path), Err: gitstate.ErrNotInRevision}
}

func (r *Repo) absent(ctx context.Context, rev, path string) bool {
	probe := []string{"ls-files", "--stage", "-z", "--", ":(literal)" + path}
	if rev != "" {
		probe = []string{"ls-tree", "-z", rev, "--", path}
	}
	out, err := r.read(ctx, probe...)
	return err == nil && len(out) == 0
}

func (r *Repo) Exists(ctx context.Context, rev, path string) bool {
	_, err := r.read(ctx, "cat-file", "-e", spec(rev, path))
	return err == nil
}

func pathArgs(args []string, paths []string) []string {
	return append(append(args, "--"), paths...)
}

func (r *Repo) Stage(ctx context.Context, paths ...string) error {
	_, err := r.run(ctx, pathArgs([]string{"add", "-A"}, paths)...)
	return err
}

func (r *Repo) StageAll(ctx context.Context) error {
	_, err := r.run(ctx, "add", "-A")
	return err
}

func (r *Repo) Unstage(ctx context.Context, paths ...string) error {
	if !r.HasHead(ctx) {
		_, err := r.run(ctx, pathArgs([]string{"rm", "--cached", "-r", "-q"}, paths)...)
		return err
	}
	_, err := r.run(ctx, pathArgs([]string{"reset", "-q", "HEAD"}, paths)...)
	return err
}

func (r *Repo) HasHead(ctx context.Context) bool {
	_, err := r.read(ctx, "rev-parse", "-q", "--verify", "HEAD")
	return err == nil
}

func (r *Repo) Discard(ctx context.Context, tracked, untracked []string) error {
	if len(tracked) > 0 {
		if _, err := r.run(ctx, pathArgs([]string{"checkout", "-q"}, tracked)...); err != nil {
			return err
		}
	}
	for _, p := range untracked {
		if err := os.RemoveAll(r.Abs(p)); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) RestoreFromHead(ctx context.Context, paths ...string) error {
	_, err := r.run(ctx, pathArgs([]string{"checkout", "-q", "HEAD"}, paths)...)
	return err
}

func (r *Repo) WriteIndex(ctx context.Context, path string, content []byte) error {
	mode := "100644"
	if out, err := r.read(ctx, "ls-files", "-s", "-z", "--", path); err == nil && len(out) > 6 {
		mode = string(out[:6])
	}
	sha, err := r.c.run(ctx, call{dir: r.Root, args: []string{"hash-object", "-w", "--stdin", "--path", path}, stdin: content, retry: true})
	if err != nil {
		return err
	}
	_, err = r.run(ctx, "update-index", "--add", "--cacheinfo", mode+","+strings.TrimSpace(string(sha))+","+path)
	return err
}

type CommitOptions = gitstate.CommitOptions

func (r *Repo) Commit(ctx context.Context, o CommitOptions) (string, error) {
	args := []string{"commit", "--cleanup=whitespace", "-F", "-"}
	var env []string
	if o.Name != "" {
		args = append([]string{"-c", "user.name=" + o.Name, "-c", "user.email=" + o.Email}, args...)
		env = []string{"GIT_AUTHOR_NAME=" + o.Name, "GIT_AUTHOR_EMAIL=" + o.Email, "GIT_COMMITTER_NAME=" + o.Name, "GIT_COMMITTER_EMAIL=" + o.Email}
	}
	if o.Amend {
		args = append(args, "--amend")
	}
	if o.All {
		args = append(args, "-a")
	}
	if r.untrusted {
		args = append(args, "--no-gpg-sign", "--no-verify")
	}
	if len(o.Paths) > 0 {
		args = pathArgs(args, o.Paths)
	}
	out, err := r.write(ctx, call{dir: r.Root, args: args, env: env, stdin: []byte(o.Message), retry: true})
	if err != nil {
		var e *Error
		if errors.As(err, &e) && e.Kind == gitstate.FailUnknown && hookRan(e) {
			e.Kind = gitstate.FailHook
		}
	}
	return string(out), err
}

func hookRan(e *Error) bool {
	return strings.TrimSpace(e.Stderr) != "" || strings.TrimSpace(e.Stdout) != ""
}

func (r *Repo) LastMessage(ctx context.Context) string {
	out, err := r.read(ctx, "log", "-1", "--format=%B")
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(out), "\n")
}

func (r *Repo) Refs(ctx context.Context) ([]gitstate.Ref, error) {
	out, err := r.read(ctx, "for-each-ref", "--sort=-committerdate", "--format="+gitstate.RefFormat, "refs/heads", "refs/remotes")
	if err != nil {
		return nil, err
	}
	return gitstate.ParseRefs(out), nil
}

func (r *Repo) Switch(ctx context.Context, ref gitstate.Ref) error {
	args := []string{"switch", ref.Name}
	if ref.Remote {
		args = []string{"switch", "--track", ref.Name}
	}
	_, err := r.run(ctx, args...)
	return err
}

func (r *Repo) CreateBranch(ctx context.Context, name string) error {
	_, err := r.run(ctx, "switch", "-c", name)
	return err
}

func (r *Repo) DeleteBranch(ctx context.Context, name string, unmerged bool) error {
	flag := "-d"
	if unmerged {
		flag = "-D"
	}
	_, err := r.run(ctx, "branch", flag, "--", name)
	return err
}

func (r *Repo) Log(ctx context.Context, path string, limit int) ([]gitstate.Commit, error) {
	args := []string{"log", "-z", "--format=" + gitstate.LogFormat, "-n", strconv.Itoa(limit)}
	if path != "" {
		args = append(args, "--follow", "--", path)
	}
	out, err := r.read(ctx, args...)
	if err != nil {
		return nil, err
	}
	return gitstate.ParseLog(out), nil
}

func (r *Repo) RootCommits(ctx context.Context) ([]gitstate.Commit, error) {
	out, err := r.read(ctx, "log", "-z", "--format="+gitstate.LogFormat, "--max-parents=0", "-n", "16")
	if err != nil {
		return nil, err
	}
	return gitstate.ParseLog(out), nil
}

func (r *Repo) LogSince(ctx context.Context, start string) ([]gitstate.Commit, error) {
	rev := "HEAD"
	if start != "" {
		if strings.HasPrefix(start, "-") {
			return nil, errors.New("bad start commit " + start)
		}
		if _, err := r.read(ctx, "merge-base", "--is-ancestor", start, "HEAD"); err != nil {
			return nil, err
		}
		rev = start + "..HEAD"
	}
	out, err := r.read(ctx, "log", "-z", "--format="+gitstate.LogFormat, rev, "--")
	if err != nil {
		return nil, err
	}
	return gitstate.ParseLog(out), nil
}

func (r *Repo) CommitFiles(ctx context.Context, rev string) ([]string, error) {
	out, err := r.read(ctx, "diff-tree", "--root", "--no-commit-id", "--name-only", "-r", "-z", rev, "--")
	if err != nil {
		return nil, err
	}
	var files []string
	for _, f := range strings.Split(string(out), "\x00") {
		if f != "" {
			files = append(files, f)
		}
	}
	return files, nil
}

func (r *Repo) ShowCommit(ctx context.Context, rev string) ([]byte, error) {
	return r.read(ctx, "show", "--no-ext-diff", "--no-textconv", "--stat", "--patch", "-M", "--format=fuller", rev, "--")
}

func (r *Repo) MergeBase(ctx context.Context, a, b string) (string, error) {
	out, err := r.read(ctx, "merge-base", a, b)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *Repo) DiffNames(ctx context.Context, base, head string) ([]gitstate.ChangedFile, error) {
	args := []string{"diff", "--name-status", "-z", "-M", "--no-ext-diff", "--no-textconv", base}
	if head != "" {
		args = append(args, head)
	}
	out, err := r.read(ctx, append(args, "--")...)
	if err != nil {
		return nil, err
	}
	files := gitstate.ParseNameStatus(out)
	args[1] = "--numstat"
	if stats, err := r.read(ctx, append(args, "--")...); err == nil {
		gitstate.ApplyNumstat(files, stats)
	}
	return files, nil
}

func (r *Repo) Blame(ctx context.Context, path string, contents []byte) ([]gitstate.BlameLine, error) {
	args := []string{"blame", "--porcelain", "--no-textconv"}
	if contents != nil {
		args = append(args, "--contents", "-")
	}
	args = append(args, "--", path)
	out, err := r.readIn(ctx, call{dir: r.Root, args: args, stdin: contents, readOnly: true})
	if err != nil {
		return nil, err
	}
	return gitstate.ParseBlame(out), nil
}

func (r *Repo) Remotes(ctx context.Context) []string {
	out, err := r.read(ctx, "remote")
	if err != nil {
		return nil
	}
	return strings.Fields(string(out))
}

func (r *Repo) AddRemote(ctx context.Context, name, url string) error {
	_, err := r.run(ctx, "remote", "add", "--", name, url)
	return err
}

func (r *Repo) EnsureIdentity(ctx context.Context, name, email string) error {
	_, authorErr := r.read(ctx, "var", "GIT_AUTHOR_IDENT")
	_, committerErr := r.read(ctx, "var", "GIT_COMMITTER_IDENT")
	if authorErr == nil && committerErr == nil {
		return nil
	}
	for _, kv := range [][2]string{{"user.name", name}, {"user.email", email}} {
		if out, err := r.read(ctx, "config", "--get", kv[0]); err == nil && strings.TrimSpace(string(out)) != "" {
			continue
		}
		if _, err := r.run(ctx, "config", "--local", kv[0], kv[1]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Repo) Fetch(ctx context.Context) error {
	if r.untrusted {
		if err := r.refuseRemoteCommands(ctx); err != nil {
			return err
		}
	}
	_, err := r.write(ctx, call{dir: r.Root, args: []string{"fetch", "--prune", "--quiet"}, retry: true})
	return err
}

func (r *Repo) Pull(ctx context.Context) error {
	if r.untrusted {
		if err := r.refuseRemoteCommands(ctx); err != nil {
			return err
		}
	}
	_, err := r.write(ctx, call{dir: r.Root, args: []string{"pull", "--ff-only", "--quiet", "--no-rebase"}, retry: true})
	return err
}

func (r *Repo) Push(ctx context.Context) error {
	if r.untrusted {
		if err := r.refuseRemoteCommands(ctx); err != nil {
			return err
		}
	}
	_, err := r.write(ctx, call{dir: r.Root, args: []string{"push", "--quiet"}, retry: true})
	return err
}

func (r *Repo) Publish(ctx context.Context, remote, branch string) error {
	_, err := r.c.run(ctx, call{dir: r.Root, args: []string{"push", "--quiet", "--set-upstream", remote, branch}, retry: true})
	return err
}

func (r *Repo) Merge(ctx context.Context, ref gitstate.Ref) (string, error) {
	full, message := "refs/heads/"+ref.Name, "Merge branch '"+ref.Name+"'"
	if ref.Remote {
		full, message = "refs/remotes/"+ref.Name, "Merge remote-tracking branch '"+ref.Name+"'"
	}
	out, err := r.run(ctx, "merge", "--no-edit", "-m", message, r.shortest(ctx, full, ref.Name))
	return string(out), err
}

func (r *Repo) shortest(ctx context.Context, full, short string) string {
	if !validRev(short) {
		return full
	}
	out, err := r.read(ctx, "rev-parse", "--symbolic-full-name", short)
	if err != nil || strings.TrimSpace(string(out)) != full {
		return full
	}
	return short
}

func (r *Repo) MergeInProgress() bool {
	_, err := os.Stat(filepath.Join(r.GitDir, "MERGE_HEAD"))
	return err == nil
}

func (r *Repo) AbortMerge(ctx context.Context) error {
	_, err := r.run(ctx, "merge", "--abort")
	return err
}

func (r *Repo) RebaseInProgress() bool {
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(filepath.Join(r.GitDir, name)); err == nil {
			return true
		}
	}
	return false
}

func (r *Repo) Rebase(ctx context.Context, step gitstate.RebaseStep) error {
	_, err := r.run(ctx, "rebase", string(step))
	return err
}

func (r *Repo) OperationInProgress() bool {
	for _, name := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply"} {
		if _, err := os.Stat(filepath.Join(r.GitDir, name)); err == nil {
			return true
		}
	}
	return false
}

func (r *Repo) WatchPaths() []string {
	paths := []string{r.GitDir, filepath.Join(r.CommonDir, "refs", "heads")}
	if r.CommonDir != r.GitDir {
		paths = append(paths, r.CommonDir)
	}
	return paths
}
