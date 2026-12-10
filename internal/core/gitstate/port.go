package gitstate

import (
	"context"
	"errors"
	"time"
)

var (
	ErrNoGit              = errors.New("git is not installed or not on PATH")
	ErrNotRepo            = errors.New("not a git repository")
	ErrRepoRemoteCommands = errors.New("this repository's own config sets commands for remote access")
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

type Repo interface {
	Root() string
	GitDir() string
	Bare() bool
	Untrusted() Repo
	Rel(path string) (string, bool)
	Abs(rel string) string
	Status(ctx context.Context) (Status, error)
	Show(ctx context.Context, rev, path string) ([]byte, error)
	Exists(ctx context.Context, rev, path string) bool
	Stage(ctx context.Context, paths ...string) error
	StageAll(ctx context.Context) error
	Unstage(ctx context.Context, paths ...string) error
	HasHead(ctx context.Context) bool
	Discard(ctx context.Context, tracked, untracked []string) error
	RestoreFromHead(ctx context.Context, paths ...string) error
	WriteIndex(ctx context.Context, path string, content []byte) error
	Commit(ctx context.Context, o CommitOptions) (string, error)
	LastMessage(ctx context.Context) string
	Refs(ctx context.Context) ([]Ref, error)
	Switch(ctx context.Context, ref Ref) error
	CreateBranch(ctx context.Context, name string) error
	DeleteBranch(ctx context.Context, name string, unmerged bool) error
	Log(ctx context.Context, path string, limit int) ([]Commit, error)
	RootCommits(ctx context.Context) ([]Commit, error)
	LogSince(ctx context.Context, start string) ([]Commit, error)
	CommitFiles(ctx context.Context, rev string) ([]string, error)
	ShowCommit(ctx context.Context, rev string) ([]byte, error)
	MergeBase(ctx context.Context, a, b string) (string, error)
	DiffNames(ctx context.Context, base, head string) ([]ChangedFile, error)
	Blame(ctx context.Context, path string, contents []byte) ([]BlameLine, error)
	Remotes(ctx context.Context) []string
	AddRemote(ctx context.Context, name, url string) error
	EnsureIdentity(ctx context.Context, name, email string) error
	Fetch(ctx context.Context) error
	Pull(ctx context.Context) error
	Push(ctx context.Context) error
	Publish(ctx context.Context, remote, branch string) error
	Merge(ctx context.Context, ref Ref) (string, error)
	MergeInProgress() bool
	AbortMerge(ctx context.Context) error
	RebaseInProgress() bool
	Rebase(ctx context.Context, step RebaseStep) error
	OperationInProgress() bool
	WatchPaths() []string
	StaleLock(maxAge time.Duration) (string, bool)
	RemoveStaleLock(maxAge time.Duration) error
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
