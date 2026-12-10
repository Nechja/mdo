package git

import (
	"context"
	"errors"
	"testing"
	"time"

	"mdoffice/internal/core/gitstate"
)

type ledgerRepo struct {
	gitstate.Repo
	all       []gitstate.Commit
	since     map[string][]gitstate.Commit
	roots     []gitstate.Commit
	files     map[string][]string
	logErr    error
	committed *bool
}

func (r ledgerRepo) Root() string { return "/notes" }

func (r ledgerRepo) LogSince(_ context.Context, start string) ([]gitstate.Commit, error) {
	if r.logErr != nil {
		return nil, r.logErr
	}
	if start == "" {
		return r.all, nil
	}
	got, ok := r.since[start]
	if !ok {
		return nil, errors.New("not an ancestor")
	}
	return got, nil
}

func (r ledgerRepo) Log(ctx context.Context, _ string, limit int) ([]gitstate.Commit, error) {
	all, err := r.LogSince(ctx, "")
	return all[:min(limit, len(all))], err
}

func (r ledgerRepo) Status(context.Context) (gitstate.Status, error) {
	return gitstate.Status{}, errors.New("status unavailable")
}

func (r ledgerRepo) HasHead(context.Context) bool { return len(r.all) > 0 }

func (r ledgerRepo) RootCommits(context.Context) ([]gitstate.Commit, error) { return r.roots, nil }

func (r ledgerRepo) CommitFiles(_ context.Context, rev string) ([]string, error) {
	return r.files[rev], nil
}

func (r ledgerRepo) Stage(context.Context, ...string) error {
	*r.committed = true
	return nil
}

func (r ledgerRepo) Commit(context.Context, gitstate.CommitOptions) (string, error) {
	*r.committed = true
	return "", nil
}

func ada(hash, subject string) gitstate.Commit {
	return gitstate.Commit{Hash: hash, Author: "Ada", Email: "ada@example.com", Subject: subject}
}

func byMDO(hash, subject string) gitstate.Commit {
	return gitstate.Commit{Hash: hash, Author: backupName, Email: backupEmail, Subject: subject}
}

func TestUJBackupNeverCommitsWhenTheHistoryCannotBeRead(t *testing.T) {
	committed := false
	repo := ledgerRepo{logErr: context.DeadlineExceeded, committed: &committed}
	now := time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)
	for _, since := range []gitstate.Since{{}, {Legacy: true}, {Start: "aa"}} {
		if err := commitVault(context.Background(), repo, now, "", backupFilter{}, since); !errors.Is(err, gitstate.ErrHistoryUnread) {
			t.Fatalf("commit with unreadable history: %v", err)
		}
		if _, err := startBackup(context.Background(), repo, "/notes", backupFilter{}, func(string) error { return nil }, since, ""); !errors.Is(err, gitstate.ErrHistoryUnread) {
			t.Fatalf("setup with unreadable history: %v", err)
		}
	}
	gone := ledgerRepo{all: []gitstate.Commit{byMDO("b", "backup: 2026-12-09 10:00 (a.md)")}, since: map[string][]gitstate.Commit{}, committed: &committed}
	if err := commitVault(context.Background(), gone, now, "", backupFilter{}, gitstate.Since{Start: "aa"}); !errors.Is(err, gitstate.ErrHistoryUnread) {
		t.Fatalf("commit after the recorded start vanished: %v", err)
	}
	if committed {
		t.Fatal("staged or committed without reading the history")
	}
	if _, got, err := readHistory(context.Background(), repo, gitstate.Since{}); err == nil || got == historyEmpty {
		t.Fatalf("unreadable history read as %v", got)
	}
}

func TestUJBackupMigratesUserNamedBackupsThenWatchesFromTheStart(t *testing.T) {
	ctx := context.Background()
	old := []gitstate.Commit{ada("c3", "backup: 2026-12-08 14:03 (a.md)"), ada("b2", "vault backup: 2026-01-02 03:04 (a.md)"), ada("a1", "Start vault backup")}
	if _, got, err := readHistory(ctx, ledgerRepo{all: old}, gitstate.Since{Legacy: true}); err != nil || got != historyByMDO {
		t.Fatalf("listed folder with user-named backups = %v %v", got, err)
	}
	if _, got, _ := readHistory(ctx, ledgerRepo{all: old}, gitstate.Since{}); got != historyByPeople {
		t.Fatalf("unlisted folder with obsidian-git commits = %v", got)
	}
	after := map[string][]gitstate.Commit{"c3": {byMDO("d4", "backup: 2026-12-09 10:00 (a.md)")}}
	if _, got, _ := readHistory(ctx, ledgerRepo{since: after}, gitstate.Since{Start: "c3"}); got != historyByMDO {
		t.Fatalf("mdo backups after the start = %v", got)
	}
	after["c3"] = append(after["c3"], ada("e5", "vault backup: 2026-12-09 11:00 (a.md)"))
	if _, got, _ := readHistory(ctx, ledgerRepo{since: after}, gitstate.Since{Start: "c3"}); got != historyByPeople {
		t.Fatalf("new user-authored obsidian-git commit after the start = %v", got)
	}
}

func TestUJBackupIntoARepoWithOnlyAReadmeCommitNeedsThatCommitConfirmed(t *testing.T) {
	ctx := context.Background()
	readme := ada("r1", "Initial commit")
	ok := func(string) error { return nil }
	for name, tc := range map[string]struct {
		accepted string
		files    []string
		refused  bool
	}{
		"confirmed":     {"r1", []string{"README.md", ".gitignore"}, false},
		"not confirmed": {"", []string{"README.md"}, true},
		"other commit":  {"zz", []string{"README.md"}, true},
		"code in it":    {"r1", []string{"README.md", "main.go"}, true},
	} {
		committed := false
		repo := ledgerRepo{all: []gitstate.Commit{readme}, roots: []gitstate.Commit{readme}, files: map[string][]string{"r1": tc.files}, committed: &committed}
		res, err := startBackup(ctx, repo, "/notes", backupFilter{}, ok, gitstate.Since{}, tc.accepted)
		if err != nil || (res.refused != nil) != tc.refused || committed {
			t.Errorf("%s: refused=%v err=%v committed=%v", name, res.refused != nil, err, committed)
		}
		if !tc.refused && res.start != "r1" {
			t.Errorf("%s: start = %q", name, res.start)
		}
	}
}
