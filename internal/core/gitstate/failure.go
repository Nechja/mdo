package gitstate

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

type FailureKind int

const (
	FailUnknown FailureKind = iota
	FailAuth
	FailNetwork
	FailRejected
	FailNoUpstream
	FailNoRemote
	FailIndexLocked
	FailNotRepo
	FailNothingToCommit
	FailNoIdentity
	FailOverwrite
	FailNotFullyMerged
	FailDiverged
	FailConflict
	FailUnmerged
	FailBranchExists
	FailBadName
	FailHook
)

var failurePatterns = []struct {
	kind     FailureKind
	patterns []string
}{
	{FailIndexLocked, []string{"index.lock", "another git process seems to be running"}},
	{FailAuth, []string{"Authentication failed", "could not read Username", "could not read Password", "terminal prompts disabled", "Permission denied (publickey", "Host key verification failed", "invalid username or password", "HTTP Basic: Access denied", "returned error: 403", "returned error: 401"}},
	{FailNoRemote, []string{"No configured push destination", "does not appear to be a git repository", "No remote repository specified"}},
	{FailNetwork, []string{"Could not resolve host", "Connection refused", "Connection timed out", "Network is unreachable", "unable to access", "Operation timed out"}},
	{FailNoUpstream, []string{"has no upstream branch", "no tracking information", "There is no tracking information"}},
	{FailRejected, []string{"[rejected]", "non-fast-forward", "fetch first", "Updates were rejected"}},
	{FailDiverged, []string{"Not possible to fast-forward", "Diverging branches can't be fast-forwarded", "fatal: Not possible to fast-forward"}},
	{FailOverwrite, []string{"would be overwritten", "Please commit your changes or stash them"}},
	{FailNotFullyMerged, []string{"is not fully merged"}},
	{FailBranchExists, []string{"already exists"}},
	{FailBadName, []string{"is not a valid branch name", "not a valid branch name"}},
	{FailUnmerged, []string{"you need to resolve your current index first", "Committing is not possible because you have unmerged files", "unmerged files"}},
	{FailConflict, []string{"CONFLICT", "Automatic merge failed"}},
	{FailNothingToCommit, []string{"nothing to commit", "no changes added to commit", "nothing added to commit"}},
	{FailNoIdentity, []string{"Please tell me who you are", "unable to auto-detect email address", "empty ident name"}},
	{FailNotRepo, []string{"not a git repository"}},
}

func Classify(stderr string) FailureKind {
	for _, p := range failurePatterns {
		for _, pattern := range p.patterns {
			if strings.Contains(stderr, pattern) {
				return p.kind
			}
		}
	}
	return FailUnknown
}

const CredentialsHint = "git needs credentials: run `git push` in a terminal once, or set up a credential helper"

func Friendly(kind FailureKind, op string) string {
	switch kind {
	case FailAuth:
		return CredentialsHint
	case FailNetwork:
		return "Could not reach the remote. Check your network connection and try " + op + " again."
	case FailRejected:
		return "The remote has commits you don't have yet. Pull first, then push again."
	case FailNoUpstream:
		return "This branch has no upstream yet."
	case FailNoRemote:
		return "This repository has no remote to " + op + "."
	case FailIndexLocked:
		return "Another git process is using this repository (index.lock). Wait for it to finish, or delete .git/index.lock if it crashed."
	case FailNotRepo:
		return "This folder is not a git repository."
	case FailNothingToCommit:
		return "Nothing to commit."
	case FailNoIdentity:
		return "git doesn't know who you are yet: run `git config --global user.name \"Your Name\"` and `git config --global user.email you@example.com` in a terminal."
	case FailOverwrite:
		return "Your local changes would be overwritten. Commit or discard them first."
	case FailNotFullyMerged:
		return "That branch has commits that are not merged anywhere else."
	case FailDiverged:
		return "Your branch and its upstream have diverged, so a fast-forward pull is not possible. Merge or rebase in a terminal."
	case FailConflict:
		return "The merge stopped with conflicts. Resolve them, then stage the files."
	case FailUnmerged:
		return "Resolve the merge conflicts and stage the files before committing."
	case FailBranchExists:
		return "A branch with that name already exists."
	case FailBadName:
		return "That is not a valid branch name."
	case FailHook:
		return "A git hook rejected the " + op + "."
	}
	return "git " + op + " failed."
}

func ValidBranchName(name string) string {
	switch {
	case strings.TrimSpace(name) == "":
		return "Type a branch name"
	case strings.ContainsAny(name, " ~^:?*[\\\x7f") || strings.Contains(name, ".."), strings.Contains(name, "@{"):
		return "Branch names can't contain spaces or any of ~ ^ : ? * [ \\ .. @{"
	case strings.HasPrefix(name, "-"), strings.HasPrefix(name, "/"), strings.HasSuffix(name, "/"), strings.HasSuffix(name, "."), strings.HasSuffix(name, ".lock"), strings.Contains(name, "//"):
		return "That is not a valid branch name"
	}
	for _, r := range name {
		if r < 0x20 {
			return "Branch names can't contain control characters"
		}
	}
	return ""
}

func SummaryHint(message string) (length int, over bool) {
	summary, _, _ := strings.Cut(message, "\n")
	n := len([]rune(strings.TrimSpace(summary)))
	return n, n > 72
}

func AutoCommitMessage(now time.Time, changed []Entry) string {
	paths := make([]string, 0, len(changed))
	for _, e := range changed {
		paths = append(paths, e.Path)
	}
	sort.Strings(paths)
	head := "vault backup: " + now.Format("2006-01-02 15:04")
	switch len(paths) {
	case 0:
		return head
	case 1:
		return head + " (" + paths[0] + ")"
	}
	var b strings.Builder
	b.WriteString(head + " (" + strconv.Itoa(len(paths)) + " files)\n")
	for i, p := range paths {
		if i == 20 {
			b.WriteString("\n… and " + strconv.Itoa(len(paths)-20) + " more")
			break
		}
		b.WriteString("\n" + p)
	}
	return b.String()
}
