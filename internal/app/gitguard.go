package app

import (
	"bytes"
	"context"
	"errors"
	"path"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/ignore"
)

const gitGuardWait = 3 * time.Second

type gitVerdict int

const (
	mergeFreely gitVerdict = iota
	askFirst
	gitCopy
)

func (w *Workspace) keptByGit(p string, data []byte) gitVerdict {
	dir := path.Dir(p)
	if w.git == nil || !w.git.Available() {
		return w.insideGitFolder(dir)
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitGuardWait)
	defer cancel()
	repo, err := w.git.Open(ctx, dir)
	if errors.Is(err, gitstate.ErrNotRepo) {
		return mergeFreely
	}
	if err != nil {
		return askFirst
	}
	if repo.Bare() {
		return w.insideGitFolder(dir)
	}
	repo = repo.Untrusted()
	if rel, ok := repo.Rel(p); ok {
		for _, rev := range []string{"HEAD", ""} {
			if kept, err := repo.Show(ctx, rev, rel); err == nil && bytes.Equal(kept, data) {
				return gitCopy
			}
		}
	}
	return w.historyVerdict(ctx, repo)
}

func (w *Workspace) historyVerdict(ctx context.Context, repo gitstate.Repo) gitVerdict {
	h, err := gitstate.ReadHistory(ctx, repo, gitstate.Since{Start: w.backupStart(repo.Root())})
	if err != nil || h.Authorship == gitstate.HistoryByPeople || h.Authorship == gitstate.HistoryUnknown {
		return askFirst
	}
	return mergeFreely
}

func (w *Workspace) SharedHistory(dir string) bool {
	if dir == "" {
		return false
	}
	if w.git == nil || !w.git.Available() {
		return w.insideGitFolder(dir) == askFirst
	}
	ctx, cancel := context.WithTimeout(context.Background(), gitGuardWait)
	defer cancel()
	repo, err := w.git.Open(ctx, dir)
	switch {
	case errors.Is(err, gitstate.ErrNotRepo):
		return false
	case err != nil:
		return true
	case repo.Bare():
		return w.insideGitFolder(dir) == askFirst
	}
	return w.historyVerdict(ctx, repo.Untrusted()) == askFirst
}

func (w *Workspace) backupStart(root string) string {
	if w.stateDir == "" {
		return ""
	}
	data, err := w.fs.ReadFile(path.Join(w.stateDir, gitstate.BackupsFile))
	if err != nil {
		return ""
	}
	start, _ := gitstate.ParseBackups(string(data)).Start(root)
	return start
}

func (w *Workspace) insideGitFolder(dir string) gitVerdict {
	top := ignore.RepoTop(dir, w.fs.ReadFile, w.ceilings)
	if _, err := w.fs.Stat(path.Join(top, ".git")); err == nil {
		return askFirst
	}
	return mergeFreely
}
