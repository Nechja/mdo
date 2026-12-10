package gitstate

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeHistory struct {
	Repo
	all     []Commit
	since   map[string][]Commit
	roots   []Commit
	files   map[string][]string
	logErr  error
	noHead  bool
	headErr bool
}

func (r fakeHistory) LogSince(ctx context.Context, start string) ([]Commit, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if r.logErr != nil {
		return nil, r.logErr
	}
	if r.noHead {
		return nil, errors.New("does not have any commits yet")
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

func (r fakeHistory) Log(ctx context.Context, _ string, limit int) ([]Commit, error) {
	all, err := r.LogSince(ctx, "")
	return all[:min(limit, len(all))], err
}

func (r fakeHistory) Status(ctx context.Context) (Status, error) {
	if ctx.Err() != nil || r.headErr {
		return Status{}, errors.New("status failed")
	}
	return Status{Branch: Branch{Initial: r.noHead}}, nil
}

func (r fakeHistory) RootCommits(context.Context) ([]Commit, error) { return r.roots, nil }

func (r fakeHistory) CommitFiles(_ context.Context, rev string) ([]string, error) {
	if files, ok := r.files[rev]; ok {
		return files, nil
	}
	return nil, errors.New("bad revision")
}

func mdoCommit(hash, subject string) Commit {
	return Commit{Hash: hash, Author: BackupName, Email: BackupEmail, Subject: subject}
}

func person(hash, subject string) Commit {
	return Commit{Hash: hash, Author: "Ada", Email: "ada@example.com", Subject: subject}
}

func TestUJHistoryIsPeoplesOnlyForCommitsNotByMDOAfterTheStart(t *testing.T) {
	ctx := context.Background()
	fix := person("a1", "Fix intro")
	backup := mdoCommit("b2", "backup: 2026-12-08 14:03 (a.md)")
	vault := person("c3", "vault backup: 2026-12-08 14:03 (a.md)")
	imposter := Commit{Hash: "d4", Author: BackupName, Email: "ada@example.com", Subject: "backup: 2026-12-08 14:03 (a.md)"}
	for name, tc := range map[string]struct {
		repo  fakeHistory
		since Since
		want  Authorship
	}{
		"only mdo after start":       {fakeHistory{since: map[string][]Commit{"s": {backup, backup}}}, Since{Start: "s"}, HistoryByMDO},
		"nothing since start":        {fakeHistory{since: map[string][]Commit{"s": nil}}, Since{Start: "s"}, HistoryByMDO},
		"one hand commit after 300":  {fakeHistory{since: map[string][]Commit{"s": append(repeat(backup, 300), fix)}}, Since{Start: "s"}, HistoryByPeople},
		"obsidian subject by a user": {fakeHistory{since: map[string][]Commit{"s": {vault}}}, Since{Start: "s"}, HistoryByPeople},
		"mdo name, other email":      {fakeHistory{since: map[string][]Commit{"s": {imposter}}}, Since{Start: "s"}, HistoryByPeople},
		"legacy subjects migrate":    {fakeHistory{all: []Commit{vault, person("e5", "Start vault backup"), person("f6", "backup: 2026-12-08 12:00")}}, Since{Legacy: true}, HistoryByMDO},
		"legacy still sees people":   {fakeHistory{all: []Commit{vault, fix}}, Since{Legacy: true}, HistoryByPeople},
		"lookalike subject":          {fakeHistory{all: []Commit{person("g7", "backup: nightly db dump")}}, Since{Legacy: true}, HistoryByPeople},
		"no start, all mdo":          {fakeHistory{all: []Commit{backup, mdoCommit("h8", BackupStart)}}, Since{}, HistoryByMDO},
		"no start, user root":        {fakeHistory{all: []Commit{backup, fix}}, Since{}, HistoryByPeople},
		"unborn repo":                {fakeHistory{noHead: true}, Since{}, HistoryEmpty},
	} {
		h, err := ReadHistory(ctx, tc.repo, tc.since)
		if err != nil || h.Authorship != tc.want {
			t.Errorf("%s: %v %v, want %v", name, h.Authorship, err, tc.want)
		}
	}
}

func repeat(c Commit, n int) []Commit {
	out := make([]Commit, n)
	for i := range out {
		out[i] = c
	}
	return out
}

func TestUJHistoryFailsClosed(t *testing.T) {
	ctx := context.Background()
	if h, err := ReadHistory(ctx, fakeHistory{logErr: errors.New("boom")}, Since{}); err == nil || h.Authorship != HistoryUnknown {
		t.Fatalf("log error: %v %v", h.Authorship, err)
	}
	if h, err := ReadHistory(ctx, fakeHistory{logErr: errors.New("boom"), noHead: true, headErr: true}, Since{}); err == nil || h.Authorship != HistoryUnknown {
		t.Fatalf("log error with unreadable head: %v %v", h.Authorship, err)
	}
	if h, err := ReadHistory(ctx, fakeHistory{since: map[string][]Commit{}}, Since{Start: "gone"}); err == nil || h.Authorship != HistoryUnknown {
		t.Fatalf("missing start: %v %v", h.Authorship, err)
	}
	expired, cancel := context.WithTimeout(ctx, time.Nanosecond)
	defer cancel()
	time.Sleep(time.Millisecond)
	if h, err := ReadHistory(expired, fakeHistory{noHead: true}, Since{}); err == nil || h.Authorship != HistoryUnknown {
		t.Fatalf("timeout: %v %v", h.Authorship, err)
	}
}

func TestUJAStarterCommitByAPersonCanBeAccepted(t *testing.T) {
	ctx := context.Background()
	root := person("r1", "Initial commit")
	for name, tc := range map[string]struct {
		files []string
		all   []Commit
		ok    bool
	}{
		"readme":           {[]string{"README.md"}, []Commit{root}, true},
		"readme licence":   {[]string{"README", "LICENSE", ".gitignore", ".gitattributes"}, []Commit{root}, true},
		"readme then mdo":  {[]string{"README.md"}, []Commit{mdoCommit("m", "backup: 2026-12-08 12:00"), root}, true},
		"code in root":     {[]string{"README.md", "main.go"}, []Commit{root}, false},
		"nested readme":    {[]string{"docs/README.md"}, []Commit{root}, false},
		"two hand commits": {[]string{"README.md"}, []Commit{person("x", "Add notes"), root}, false},
	} {
		repo := fakeHistory{all: tc.all, roots: []Commit{root}, files: map[string][]string{"r1": tc.files}}
		h, err := ReadHistory(ctx, repo, Since{})
		if err != nil {
			t.Fatal(err)
		}
		c, ok := StarterCommit(ctx, repo, h)
		if ok != tc.ok || ok && c.Subject != "Initial commit" {
			t.Errorf("%s: %v %+v", name, ok, c)
		}
	}
	notRoot := fakeHistory{all: []Commit{root}, files: map[string][]string{"r1": {"README.md"}}}
	h, _ := ReadHistory(ctx, notRoot, Since{})
	if _, ok := StarterCommit(ctx, notRoot, h); ok {
		t.Error("a commit that is not the first was taken for a starter commit")
	}
}

func TestUJBackupsLedgerRoundTrips(t *testing.T) {
	var b Backups
	b = b.With("/home/ada/notes", "0123abcd")
	b = b.With("/home/ada/other notes", "ffee")
	b = b.With("/home/ada/notes", "4567")
	got := ParseBackups(b.String() + "junk line\n-x\t/evil\n")
	if s, ok := got.Start("/home/ada/notes"); !ok || s != "4567" {
		t.Fatalf("start = %q %v", s, ok)
	}
	if s, _ := got.Start("/home/ada/other notes"); s != "ffee" {
		t.Fatalf("spaced root = %q", s)
	}
	if _, ok := got.Start("/evil"); ok {
		t.Fatal("non-hex start accepted")
	}
}

func TestUJVersionNoteUsesTheBackupPredicate(t *testing.T) {
	if VersionNote(person("a", "backup: 2026-12-09 10:00 (a.md)")) != "Backed up" {
		t.Error("backup under the user's name not shown as a backup")
	}
	if VersionNote(person("a", "backup: nightly db script")) != "backup: nightly db script" {
		t.Error("lookalike shown as a backup")
	}
	if VersionNote(mdoCommit("a", BackupStart)) != "Backup started" || VersionNote(person("a", BackupStart)) != "Backup started" {
		t.Error("start")
	}
	if VersionNote(mdoCommit("a", "Merge notes")) != "Merge notes" {
		t.Error("mdo commit without backup subject")
	}
}
