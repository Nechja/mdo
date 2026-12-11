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

func (r *Repo) Unmerge(ctx context.Context, path string, base, ours, theirs []byte) error {
	mode := "100644"
	if out, err := r.read(ctx, "ls-files", "-s", "-z", "--", path); err == nil && len(out) > 6 {
		mode = string(out[:6])
	}
	info := "0 " + strings.Repeat("0", 40) + "\t" + path + "\n"
	for i, data := range [][]byte{base, ours, theirs} {
		if data == nil {
			continue
		}
		sha, err := r.write(ctx, call{dir: r.Root, args: []string{"hash-object", "-w", "--stdin", "--path", path}, stdin: data, retry: true})
		if err != nil {
			return err
		}
		info += mode + " " + strings.TrimSpace(string(sha)) + " " + strconv.Itoa(i+1) + "\t" + path + "\n"
	}
	_, err := r.write(ctx, call{dir: r.Root, args: []string{"update-index", "--index-info"}, stdin: []byte(info), retry: true})
	return err
}

func (r *Repo) upstreamName(ctx context.Context) (string, error) {
	out, err := r.read(ctx, "rev-parse", "--abbrev-ref", "--symbolic-full-name", "@{upstream}")
	if err != nil {
		return "", err
	}
	name := strings.TrimSpace(string(out))
	return r.shortest(ctx, "refs/remotes/"+name, name), nil
}

func (r *Repo) MergeUpstream(ctx context.Context, message string) error {
	name, err := r.upstreamName(ctx)
	if err != nil {
		return err
	}
	_, err = r.run(ctx, "merge", "--no-edit", "-m", message, name)
	return err
}

func (r *Repo) ReplaceUpstream(ctx context.Context, u gitstate.Upstream) error {
	remote, branch, ok := strings.Cut(u.Name, "/")
	if !ok || !validRev(remote) || !validRev(branch) || !validRev(u.Tip) {
		return errors.New("no upstream branch to replace")
	}
	if r.untrusted {
		if err := r.refuseRemoteCommands(ctx); err != nil {
			return err
		}
	}
	lease := "--force-with-lease=refs/heads/" + branch + ":" + u.Tip
	_, err := r.write(ctx, call{dir: r.Root, args: []string{"push", "--quiet", lease, remote, "HEAD:refs/heads/" + branch}, retry: true})
	return err
}

func (r *Repo) Stash(ctx context.Context, message string) error {
	args := []string{"stash", "push", "--include-untracked", "--quiet"}
	if message != "" {
		args = append(args, "-m", message)
	}
	_, err := r.run(ctx, args...)
	return err
}

func (r *Repo) Stashes(ctx context.Context) ([]gitstate.Stash, error) {
	out, err := r.read(ctx, "stash", "list", "-z", "--format=%gd%x1f%ct%x1f%gs")
	if err != nil {
		return nil, err
	}
	return gitstate.ParseStashes(out), nil
}

func (r *Repo) ApplyStash(ctx context.Context, ref string) error {
	if !strings.HasPrefix(ref, "stash@{") {
		return errors.New("bad stash " + ref)
	}
	_, err := r.run(ctx, "stash", "pop", "--quiet", ref)
	return err
}

func (r *Repo) CommitBefore(ctx context.Context, date string) (string, error) {
	if date == "" || strings.HasPrefix(date, "-") {
		return "", errors.New("bad date")
	}
	out, err := r.read(ctx, "rev-list", "-n", "1", "--first-parent", "--before="+date, "HEAD", "--")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

func (r *Repo) ExcludeLocally(ctx context.Context, pattern string) error {
	if pattern == "" || strings.ContainsAny(pattern, "\n\r") {
		return errors.New("bad pattern")
	}
	path := filepath.Join(r.CommonDir, "info", "exclude")
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == pattern {
			return nil
		}
	}
	text := string(data)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return replaceFile(path, []byte(text+pattern+"\n"))
}

func replaceFile(path string, data []byte) (err error) {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
