package gitstate

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
)

const BackupsFile = "git-backups"

type Backups map[string]string

func ParseBackups(text string) Backups {
	b := Backups{}
	for _, line := range strings.Split(text, "\n") {
		start, root, ok := strings.Cut(line, "\t")
		if ok && start != "" && isHex(start) && root != "" {
			b[root] = start
		}
	}
	return b
}

func (b Backups) Start(root string) (string, bool) {
	start, ok := b[root]
	return start, ok
}

func (b Backups) With(root, start string) Backups {
	out := Backups{}
	for k, v := range b {
		out[k] = v
	}
	out[root] = start
	return out
}

func (b Backups) String() string {
	roots := make([]string, 0, len(b))
	for root := range b {
		roots = append(roots, root)
	}
	slices.Sort(roots)
	var out strings.Builder
	for _, root := range roots {
		out.WriteString(b[root] + "\t" + root + "\n")
	}
	return out.String()
}

type Authorship int

const (
	HistoryUnknown Authorship = iota
	HistoryEmpty
	HistoryByMDO
	HistoryByPeople
)

type Since struct {
	Start  string
	Legacy bool
}

type History struct {
	Authorship Authorship
	Recent     []Commit
	People     []Commit
}

var ErrHistoryUnread = errors.New("could not read the history")

func (c Commit) ByMDO() bool { return c.Author == BackupName && c.Email == BackupEmail }

func (c Commit) MadeByBackup(legacy bool) bool {
	return c.ByMDO() || legacy && c.BackupSubject()
}

const peopleProbe = 200

func ReadHistory(ctx context.Context, repo Repo, since Since) (History, error) {
	if since.Start == "" {
		if recent, err := repo.Log(ctx, "", peopleProbe); err == nil && len(peopleIn(recent, since.Legacy)) >= 2 {
			return History{Authorship: HistoryByPeople, Recent: recent, People: peopleIn(recent, since.Legacy)}, nil
		}
	}
	commits, err := repo.LogSince(ctx, since.Start)
	if err != nil {
		if since.Start == "" && ctx.Err() == nil {
			if s, serr := repo.Status(ctx); serr == nil && s.Branch.Initial {
				return History{Authorship: HistoryEmpty}, nil
			}
		}
		return History{}, errors.Join(ErrHistoryUnread, err)
	}
	h := History{Recent: commits, People: peopleIn(commits, since.Legacy)}
	switch {
	case len(h.People) > 0:
		h.Authorship = HistoryByPeople
	case since.Start == "" && len(commits) == 0:
		h.Authorship = HistoryEmpty
	default:
		h.Authorship = HistoryByMDO
	}
	return h, nil
}

func peopleIn(commits []Commit, legacy bool) []Commit {
	var out []Commit
	for _, c := range commits {
		if !c.MadeByBackup(legacy) {
			out = append(out, c)
		}
	}
	return out
}

func StarterCommit(ctx context.Context, repo Repo, h History) (Commit, bool) {
	if len(h.People) != 1 {
		return Commit{}, false
	}
	c := h.People[0]
	roots, err := repo.RootCommits(ctx)
	if err != nil || !slices.ContainsFunc(roots, func(r Commit) bool { return r.Hash == c.Hash }) {
		return Commit{}, false
	}
	files, err := repo.CommitFiles(ctx, c.Hash)
	if err != nil || len(files) == 0 {
		return Commit{}, false
	}
	for _, f := range files {
		if !starterFile(f) {
			return Commit{}, false
		}
	}
	return c, true
}

func OnlyStarterFiles(files []string) bool {
	for _, f := range files {
		if !starterFile(f) {
			return false
		}
	}
	return len(files) > 0
}

func starterFile(name string) bool {
	if strings.Contains(name, "/") {
		return false
	}
	switch name {
	case ".gitignore", ".gitattributes":
		return true
	}
	stem := strings.ToUpper(strings.TrimSuffix(name, path.Ext(name)))
	return stem == "README" || stem == "LICENSE" || stem == "LICENCE" || stem == "COPYING"
}
