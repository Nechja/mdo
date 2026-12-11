package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"mdoffice/internal/core/gitstate"
)

func (r *Repo) Operation(ctx context.Context) gitstate.Operation {
	o := gitstate.ParseOperation(func(name string) (string, bool) {
		data, err := os.ReadFile(filepath.Join(r.GitDir, filepath.FromSlash(name)))
		return string(data), err == nil
	})
	if !o.Active() {
		return o
	}
	if c, ok := r.commitInfo(ctx, o.Commit); ok {
		o.Author, o.Subject = c.Author, c.Subject
	}
	if o.Kind == gitstate.OpMerge && o.Merging == "" && validRev(o.Commit) {
		o.Merging = r.nameOf(ctx, o.Commit)
	}
	if o.Kind == gitstate.OpRebase {
		if c, ok := r.commitInfo(ctx, o.Onto); ok {
			o.Author = c.Author
		}
		o.Onto = r.nameOf(ctx, o.Onto)
	}
	return o
}

func validRev(rev string) bool {
	return rev != "" && !strings.HasPrefix(rev, "-")
}

func (r *Repo) commitInfo(ctx context.Context, rev string) (gitstate.Commit, bool) {
	if !validRev(rev) {
		return gitstate.Commit{}, false
	}
	out, err := r.read(ctx, "log", "-1", "-z", "--format="+gitstate.LogFormat, rev, "--")
	if err != nil {
		return gitstate.Commit{}, false
	}
	commits := gitstate.ParseLog(out)
	if len(commits) == 0 {
		return gitstate.Commit{}, false
	}
	return commits[0], true
}

func (r *Repo) nameOf(ctx context.Context, sha string) string {
	if !validRev(sha) {
		return sha
	}
	for _, refs := range []string{"refs/heads", "refs/remotes"} {
		out, err := r.read(ctx, "for-each-ref", "--points-at="+sha, "--format=%(refname:short)", refs)
		if err != nil {
			continue
		}
		for _, name := range strings.Fields(string(out)) {
			if !strings.HasSuffix(name, "/HEAD") {
				return name
			}
		}
	}
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

func (r *Repo) Sequence(ctx context.Context, kind gitstate.OpKind, step gitstate.RebaseStep) error {
	verb := map[gitstate.OpKind]string{gitstate.OpMerge: "merge", gitstate.OpRebase: "rebase", gitstate.OpCherryPick: "cherry-pick", gitstate.OpRevert: "revert"}[kind]
	if verb == "" {
		return errors.New("no operation in progress")
	}
	_, err := r.run(ctx, verb, string(step))
	return err
}

func (r *Repo) count(ctx context.Context, rng string) int {
	out, err := r.read(ctx, "rev-list", "--count", rng, "--")
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return n
}

func (r *Repo) equivalent(ctx context.Context) bool {
	out, err := r.read(ctx, "rev-list", "--count", "--cherry-pick", "--right-only", "HEAD...@{upstream}", "--")
	return err == nil && strings.TrimSpace(string(out)) == "0"
}

func (r *Repo) revParse(ctx context.Context, rev string) (string, error) {
	out, err := r.read(ctx, "rev-parse", "--verify", "-q", rev)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *Repo) Upstream(ctx context.Context) (gitstate.Upstream, error) {
	name, err := r.read(ctx, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if err != nil {
		return gitstate.Upstream{}, &Error{Args: []string{"rev-parse", "@{upstream}"}, Stderr: "There is no tracking information for the current branch.", Kind: gitstate.FailNoUpstream}
	}
	u := gitstate.Upstream{Name: strings.TrimSpace(string(name))}
	if u.Tip, err = r.revParse(ctx, "@{upstream}"); err != nil {
		return u, err
	}
	if u.Head, err = r.revParse(ctx, "HEAD"); err != nil {
		return u, err
	}
	u.Ahead = r.count(ctx, "@{upstream}..HEAD")
	u.Behind = r.count(ctx, "HEAD..@{upstream}")
	if c, ok := r.commitInfo(ctx, u.Tip); ok {
		u.Author = c.Author
	}
	if u.Ahead > 0 && u.Behind > 0 {
		u.Replaced = r.equivalent(ctx)
	}
	fork, err := r.read(ctx, "merge-base", "--fork-point", "@{upstream}", "HEAD")
	if err != nil {
		return u, nil
	}
	u.Fork = strings.TrimSpace(string(fork))
	if _, err := r.read(ctx, "merge-base", "--is-ancestor", u.Fork, u.Tip); err == nil {
		return u, nil
	}
	u.Rewritten = true
	u.Lost = r.count(ctx, u.Tip+".."+u.Fork)
	u.Mine = r.count(ctx, u.Fork+"..HEAD")
	return u, nil
}

func (r *Repo) RebaseOnto(ctx context.Context, onto, from string) error {
	if !validRev(onto) || !validRev(from) {
		return errors.New("bad revision")
	}
	_, err := r.run(ctx, "rebase", "--onto", onto, from)
	return err
}

func (r *Repo) FastForward(ctx context.Context) error {
	_, err := r.run(ctx, "merge", "--ff-only", "--quiet", "@{upstream}")
	return err
}

func (r *Repo) LogRange(ctx context.Context, from, to string, limit int) ([]gitstate.Commit, error) {
	if !validRev(from) || !validRev(to) {
		return nil, errors.New("bad revision")
	}
	out, err := r.read(ctx, "log", "-z", "--format="+gitstate.LogFormat, "-n", strconv.Itoa(limit), from+".."+to, "--")
	if err != nil {
		return nil, err
	}
	return gitstate.ParseLog(out), nil
}

func (r *Repo) RemoteURL(ctx context.Context, name string) string {
	out, err := r.read(ctx, "remote", "get-url", "--", name)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (r *Repo) RemoveRemote(ctx context.Context, name string) error {
	_, err := r.run(ctx, "remote", "remove", "--", name)
	return err
}

func (r *Repo) FetchRemote(ctx context.Context, remote string) error {
	_, err := r.c.run(ctx, call{dir: r.Root, args: []string{"fetch", "--quiet", "--", remote}, retry: true})
	return err
}

func (r *Repo) TreeFiles(ctx context.Context, rev string) ([]string, error) {
	if !validRev(rev) {
		return nil, errors.New("bad revision")
	}
	out, err := r.read(ctx, "ls-tree", "-r", "-z", "--name-only", rev, "--")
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

func (r *Repo) MergeUnrelated(ctx context.Context, rev, message, name, email string) error {
	if !validRev(rev) {
		return errors.New("bad revision")
	}
	args := []string{"-c", "user.name=" + name, "-c", "user.email=" + email, "merge", "--allow-unrelated-histories", "--no-edit", "-X", "ours", "-m", message, rev}
	env := []string{"GIT_AUTHOR_NAME=" + name, "GIT_AUTHOR_EMAIL=" + email, "GIT_COMMITTER_NAME=" + name, "GIT_COMMITTER_EMAIL=" + email}
	_, err := r.write(ctx, call{dir: r.Root, args: args, env: env, retry: true})
	return err
}
