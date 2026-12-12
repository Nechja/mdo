package gitstate

import (
	"context"
	"errors"
	"strings"
	"time"
)

var (
	ErrNoGit              = errors.New("git is not installed or not on PATH")
	ErrNotRepo            = errors.New("not a git repository")
	ErrRepoRemoteCommands = errors.New("this repository's own config sets commands for remote access")
	ErrNotInRevision      = errors.New("not in that revision")
)

type CommitOptions struct {
	Message string
	Amend   bool
	All     bool
	Paths   []string
	Name    string
	Email   string
}

type Git interface {
	Available() bool
	Open(ctx context.Context, dir string) (Repo, error)
	Init(ctx context.Context, dir string) (Repo, error)
	Watch(gitPaths []string, worktree string) (Watcher, error)
}

type Watcher interface {
	Events() <-chan struct{}
	Close()
}

type RepoMeta interface {
	Root() string
	GitDir() string
	Bare() bool
	Untrusted() Repo
	Rel(path string) (string, bool)
	Abs(rel string) string
	WatchPaths() []string
}

type IndexOps interface {
	Status(ctx context.Context) (Status, error)
	Stage(ctx context.Context, paths ...string) error
	StageAll(ctx context.Context) error
	Unstage(ctx context.Context, paths ...string) error
	HasHead(ctx context.Context) bool
	Discard(ctx context.Context, tracked, untracked []string) error
	RestoreFromHead(ctx context.Context, paths ...string) error
	WriteIndex(ctx context.Context, path string, content []byte) error
	Commit(ctx context.Context, o CommitOptions) (string, error)
	LastMessage(ctx context.Context) string
	EnsureIdentity(ctx context.Context, name, email string) error
	ExcludeLocally(ctx context.Context, pattern string) error
}

type HistoryReader interface {
	Show(ctx context.Context, rev, path string) ([]byte, error)
	Exists(ctx context.Context, rev, path string) bool
	Refs(ctx context.Context) ([]Ref, error)
	Switch(ctx context.Context, ref Ref) error
	CreateBranch(ctx context.Context, name string) error
	DeleteBranch(ctx context.Context, name string, unmerged bool) error
	Log(ctx context.Context, path string, limit int) ([]Commit, error)
	RootCommits(ctx context.Context) ([]Commit, error)
	LogSince(ctx context.Context, start string) ([]Commit, error)
	LogRange(ctx context.Context, from, to string, limit int) ([]Commit, error)
	CommitFiles(ctx context.Context, rev string) ([]string, error)
	ShowCommit(ctx context.Context, rev string) ([]byte, error)
	MergeBase(ctx context.Context, a, b string) (string, error)
	DiffNames(ctx context.Context, base, head string) ([]ChangedFile, error)
	Blame(ctx context.Context, path string, contents []byte) ([]BlameLine, error)
	TreeFiles(ctx context.Context, rev string) ([]string, error)
	CommitBefore(ctx context.Context, date string) (string, error)
}

type RemoteOps interface {
	Remotes(ctx context.Context) []string
	AddRemote(ctx context.Context, name, url string) error
	RemoveRemote(ctx context.Context, name string) error
	RemoteURL(ctx context.Context, name string) string
	Fetch(ctx context.Context) error
	FetchRemote(ctx context.Context, remote string) error
	Pull(ctx context.Context) error
	Push(ctx context.Context) error
	Publish(ctx context.Context, remote, branch string) error
	Upstream(ctx context.Context) (Upstream, error)
	FastForward(ctx context.Context) error
	ReplaceUpstream(ctx context.Context, u Upstream) error
}

type MergeOps interface {
	Merge(ctx context.Context, ref Ref) (string, error)
	MergeInProgress() bool
	AbortMerge(ctx context.Context) error
	RebaseInProgress() bool
	Rebase(ctx context.Context, step RebaseStep) error
	RebaseOnto(ctx context.Context, onto, from string) error
	OperationInProgress() bool
	Operation(ctx context.Context) Operation
	Sequence(ctx context.Context, kind OpKind, step RebaseStep) error
	MergeUnrelated(ctx context.Context, rev, message, name, email string) error
	Unmerge(ctx context.Context, path string, base, ours, theirs []byte) error
	MergeUpstream(ctx context.Context, message string) error
}

type StashOps interface {
	Stash(ctx context.Context, message string) error
	Stashes(ctx context.Context) ([]Stash, error)
	ApplyStash(ctx context.Context, ref string) error
	StaleLock(maxAge time.Duration) (string, bool)
	RemoveStaleLock(maxAge time.Duration) error
}

type Repo interface {
	RepoMeta
	IndexOps
	HistoryReader
	RemoteOps
	MergeOps
	StashOps
}

type Upstream struct {
	Name      string
	Tip       string
	Head      string
	Fork      string
	Author    string
	Ahead     int
	Behind    int
	Rewritten bool
	Replaced  bool
	Lost      int
	Mine      int
}

func (u Upstream) Branch() string {
	if _, b, ok := strings.Cut(u.Name, "/"); ok {
		return b
	}
	return u.Name
}

type RebaseStep string

const (
	RebaseContinue RebaseStep = "--continue"
	RebaseSkip     RebaseStep = "--skip"
	RebaseAbort    RebaseStep = "--abort"
)

type failure interface {
	FailureKind() FailureKind
	FailureOutput() string
}

func KindOf(err error) FailureKind {
	var f failure
	if errors.As(err, &f) {
		return f.FailureKind()
	}
	return FailUnknown
}

func Output(err error) string {
	var f failure
	if !errors.As(err, &f) {
		return err.Error()
	}
	return f.FailureOutput()
}
