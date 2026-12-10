package app

import (
	"context"
	"errors"
	"testing"

	"mdoffice/internal/core/gitstate"
)

type guardGit struct {
	repo    gitstate.Repo
	openErr error
}

func (g guardGit) Available() bool { return true }

func (g guardGit) Open(context.Context, string) (gitstate.Repo, error) { return g.repo, g.openErr }

func (g guardGit) Init(context.Context, string) (gitstate.Repo, error) { return nil, errors.New("no") }

func (g guardGit) Watch([]string, string) (gitstate.Watcher, error) { return nil, errors.New("no") }

type guardRepo struct {
	gitstate.Repo
	since  map[string][]gitstate.Commit
	logErr error
}

func (r guardRepo) Root() string                { return "/vault" }
func (r guardRepo) Bare() bool                  { return false }
func (r guardRepo) Untrusted() gitstate.Repo    { return r }
func (r guardRepo) Rel(p string) (string, bool) { return p[len("/vault/"):], true }
func (r guardRepo) Show(context.Context, string, string) ([]byte, error) {
	return nil, errors.New("not kept")
}

func (r guardRepo) Log(ctx context.Context, _ string, limit int) ([]gitstate.Commit, error) {
	all, err := r.LogSince(ctx, "")
	return all[:min(limit, len(all))], err
}

func (r guardRepo) LogSince(_ context.Context, start string) ([]gitstate.Commit, error) {
	if r.logErr != nil {
		return nil, r.logErr
	}
	got, ok := r.since[start]
	if !ok {
		return nil, errors.New("unknown start")
	}
	return got, nil
}

func (r guardRepo) Status(context.Context) (gitstate.Status, error) {
	return gitstate.Status{}, errors.New("status failed")
}

func TestUJOutsideChangeInAGitFolderFailsClosed(t *testing.T) {
	backup := gitstate.Commit{Hash: "b1", Author: gitstate.BackupName, Email: gitstate.BackupEmail, Subject: "backup: 2026-12-08 14:03 (a.md)"}
	hand := gitstate.Commit{Hash: "c2", Author: "Ada", Email: "ada@example.com", Subject: "Fix intro"}
	vault := gitstate.Commit{Hash: "d3", Author: "Ada", Email: "ada@example.com", Subject: "vault backup: 2026-12-08 14:03 (a.md)"}
	many := make([]gitstate.Commit, 120)
	for i := range many {
		many[i] = backup
	}
	for name, tc := range map[string]struct {
		git    guardGit
		ledger string
		want   gitVerdict
	}{
		"log fails":                 {guardGit{repo: guardRepo{logErr: context.DeadlineExceeded}}, "", askFirst},
		"open times out":            {guardGit{openErr: context.DeadlineExceeded}, "", askFirst},
		"recorded, only backups":    {guardGit{repo: guardRepo{since: map[string][]gitstate.Commit{"aa": many}}}, "aa\t/vault\n", mergeFreely},
		"recorded, then a hand one": {guardGit{repo: guardRepo{since: map[string][]gitstate.Commit{"aa": append(many, hand)}}}, "aa\t/vault\n", askFirst},
		"recorded start gone":       {guardGit{repo: guardRepo{since: map[string][]gitstate.Commit{}}}, "aa\t/vault\n", askFirst},
		"unrecorded, backups only":  {guardGit{repo: guardRepo{since: map[string][]gitstate.Commit{"": many}}}, "", mergeFreely},
		"unrecorded, obsidian-git":  {guardGit{repo: guardRepo{since: map[string][]gitstate.Commit{"": {vault, vault}}}}, "", askFirst},
	} {
		f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
		if tc.ledger != "" {
			_ = f.fs.MkdirAll("/state")
			f.write("/state/"+gitstate.BackupsFile, tc.ledger)
		}
		f.w.git = tc.git
		if got := f.w.keptByGit("/vault/a.md", []byte("b\n")); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
	f := newFixture(t, map[string]string{"/vault/a.md": "a\n"})
	f.w.git = guardGit{repo: guardRepo{since: map[string][]gitstate.Commit{"": append(append([]gitstate.Commit{}, many...), append(many, hand)...)}}}
	if got := f.w.keptByGit("/vault/a.md", []byte("b\n")); got != askFirst {
		t.Errorf("a hand commit behind 240 backups was missed: %v", got)
	}
}
