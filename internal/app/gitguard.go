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

const peopleLogDepth = 50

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
	if err != nil || repo.Bare() {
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
	commits, err := repo.Log(ctx, "", peopleLogDepth)
	if err != nil {
		return mergeFreely
	}
	for _, c := range commits {
		if !c.ByBackup() {
			return askFirst
		}
	}
	return mergeFreely
}

func (w *Workspace) insideGitFolder(dir string) gitVerdict {
	top := ignore.RepoTop(dir, w.fs.ReadFile, w.ceilings)
	if _, err := w.fs.Stat(path.Join(top, ".git")); err == nil {
		return askFirst
	}
	return mergeFreely
}
