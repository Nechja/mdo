package git

import (
	"context"

	"mdoffice/internal/core/gitstate"
)

type port struct{ c *Client }

func NewPort() gitstate.Git { return port{New()} }

func (p port) Available() bool { return p.c.Available() }

func (p port) Open(ctx context.Context, dir string) (gitstate.Repo, error) {
	r, err := p.c.Open(ctx, dir)
	if err != nil {
		return nil, err
	}
	return repoPort{r}, nil
}

func (p port) Init(ctx context.Context, dir string) (gitstate.Repo, error) {
	r, err := p.c.Init(ctx, dir)
	if err != nil {
		return nil, err
	}
	return repoPort{r}, nil
}

func (p port) Watch(gitPaths []string, worktree string) (gitstate.Watcher, error) {
	w, err := Watch(gitPaths, worktree)
	if err != nil {
		return nil, err
	}
	return w, nil
}

type repoPort struct{ *Repo }

func (r repoPort) Root() string { return r.Repo.Root }

func (r repoPort) GitDir() string { return r.Repo.GitDir }

func (r repoPort) Bare() bool { return r.Repo.Bare }

func (r repoPort) Untrusted() gitstate.Repo { return repoPort{r.Repo.Untrusted()} }

var _ gitstate.Repo = repoPort{}
