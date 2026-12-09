package git

import (
	"context"
	"errors"
	"mdoffice/internal/core/trust"
	"path"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

func (p *Plugin) fetch() {
	r, ok := p.requireRepo()
	if !ok {
		return
	}
	repo := r.repo
	r.run("Fetching…", remoteTimeout, func(ctx context.Context) error { return repo.Fetch(ctx) }, func(err error) {
		if err != nil {
			p.fail(r, "fetch", err)
			return
		}
		p.h.SetStatusMessage("Fetched")
	})
}

func (p *Plugin) pull() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	p.pullRepo(r, false)
}

func (p *Plugin) pullRepo(r *repoState, quiet bool) {
	repo := r.repo
	if quiet {
		repo = p.automatic(r)
	} else {
		p.saveRepoDocs(r)
	}
	r.run("Pulling…", remoteTimeout, func(ctx context.Context) error { return repo.Pull(ctx) }, func(err error) {
		if errors.Is(err, gitstate.ErrRepoRemoteCommands) {
			p.h.Toast(plugin.ToastInfo, "Pull on open skipped: "+err.Error()+". Use Git: Pull to pull it yourself.")
			return
		}
		if gitstate.KindOf(err) == gitstate.FailNoUpstream {
			if !quiet {
				p.h.Toast(plugin.ToastInfo, "This branch has no upstream to pull from. Push it first to publish it.")
			}
			return
		}
		if err != nil {
			p.fail(r, "pull", err)
			return
		}
		p.reloadAll(r)
		if !quiet {
			p.h.Toast(plugin.ToastSuccess, "Pulled.")
		}
	})
}

func (p *Plugin) push() {
	r, ok := p.requireRepo()
	if !ok {
		return
	}
	p.pushRepo(r, false)
}

func (p *Plugin) pushRepo(r *repoState, quiet bool) {
	b := r.status.Branch
	if b.Detached {
		p.h.Toast(plugin.ToastWarn, "You are not on a branch (detached HEAD). Create a branch to push.")
		return
	}
	if b.Upstream == "" && r.loaded && quiet {
		return
	}
	repo := r.repo
	if quiet {
		repo = p.automatic(r)
	}
	r.run("Pushing…", remoteTimeout, func(ctx context.Context) error { return repo.Push(ctx) }, func(err error) {
		if errors.Is(err, gitstate.ErrRepoRemoteCommands) {
			p.h.Toast(plugin.ToastInfo, "Automatic push skipped: "+err.Error()+". Use Git: Push to push it yourself.")
			return
		}
		if gitstate.KindOf(err) == gitstate.FailNoUpstream && !quiet {
			p.publish(r, b.Head)
			return
		}
		if err != nil {
			p.fail(r, "push", err)
			return
		}
		if !quiet {
			p.h.Toast(plugin.ToastSuccess, "Pushed.")
		}
	})
}

func (p *Plugin) publish(r *repoState, branch string) {
	remotes := r.repo.Remotes(context.Background())
	if len(remotes) == 0 {
		p.h.Toast(plugin.ToastInfo, gitstate.Friendly(gitstate.FailNoRemote, "push to")+" Add one with `git remote add origin <url>` in a terminal.")
		return
	}
	remote := remotes[0]
	for _, name := range remotes {
		if name == "origin" {
			remote = name
		}
	}
	repo := r.repo
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Publish Branch", Message: "The branch " + branch + " has no upstream. Push it to " + remote + " and track it there?",
		Buttons: []plugin.Button{{Label: "Publish", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			r.run("Publishing "+branch+"…", remoteTimeout, func(ctx context.Context) error { return repo.Publish(ctx, remote, branch) }, func(err error) {
				if err != nil {
					p.fail(r, "push", err)
					return
				}
				p.h.Toast(plugin.ToastSuccess, "Published "+branch+" to "+remote+".")
			})
		},
	})
}

func (p *Plugin) cancel() {
	r := p.current()
	if r == nil || !r.cancelOp() {
		p.h.SetStatusMessage("No git operation is running")
		return
	}
	if r.cancel != nil {
		r.cancel()
	}
}

const (
	saveCommitDelay = 3 * time.Second
	quitDeadline    = 1800 * time.Millisecond
	quitPoll        = 25 * time.Millisecond
)

func (p *Plugin) quitting(done func()) {
	p.quitCommit(done, time.Now().Add(quitDeadline))
}

func (p *Plugin) quitCommit(done func(), until time.Time) {
	r := p.vault
	if !p.boolOption(optionAutoCommit, false) || r == nil || r.repo == nil || r.repo.Bare() {
		done()
		return
	}
	left := time.Until(until)
	if r.busy() {
		if left <= 0 {
			done()
			return
		}
		p.h.After(quitPoll, func() { p.quitCommit(done, until) })
		return
	}
	repo, now, scope, skip := p.automatic(r), p.now(), p.vaultScope(r), p.autoSkip()
	p.h.Go(func() any {
		finished := make(chan struct{})
		go func() {
			defer close(finished)
			_ = commitVault(context.Background(), repo, now, scope, skip)
		}()
		select {
		case <-finished:
		case <-time.After(max(left, 0)):
		}
		return nil
	}, func(any) { done() })
}

func commitVault(ctx context.Context, repo gitstate.Repo, now time.Time, scope string, skip []string) error {
	s, err := repo.Status(ctx)
	if err != nil {
		return err
	}
	changed, left := splitSkipped(inScope(s.Entries, scope), skip)
	if len(changed) == 0 {
		return errNothing
	}
	if len(s.Conflicts()) > 0 || repo.OperationInProgress() {
		return errUnfinished
	}
	if s.Branch.Detached {
		return errDetached
	}
	paths := []string{nonEmpty(scope, ".")}
	for _, e := range left {
		paths = append(paths, ":(exclude,literal)"+e.Path)
	}
	if err := repo.Stage(ctx, paths...); err != nil {
		return err
	}
	o := gitstate.CommitOptions{Message: gitstate.AutoCommitMessage(now, changed)}
	if scope != "" {
		o.Paths = []string{scope}
	}
	_, err = repo.Commit(ctx, o)
	return err
}

func inScope(entries []gitstate.Entry, scope string) []gitstate.Entry {
	var out []gitstate.Entry
	for _, e := range entries {
		if e.Kind != gitstate.Ignored && (scope == "" || strings.HasPrefix(e.Path, scope+"/")) {
			out = append(out, e)
		}
	}
	return out
}

func splitSkipped(entries []gitstate.Entry, patterns []string) (kept, skipped []gitstate.Entry) {
	for _, e := range entries {
		if e.Untracked() && matchesAny(path.Base(e.Path), patterns) {
			skipped = append(skipped, e)
			continue
		}
		kept = append(kept, e)
	}
	return kept, skipped
}

func matchesAny(name string, patterns []string) bool {
	for _, pattern := range patterns {
		if ok, _ := path.Match(strings.ToLower(pattern), strings.ToLower(name)); ok {
			return true
		}
	}
	return false
}

func (p *Plugin) autoSkip() []string {
	return p.h.Options().Strings(optionAutoSkip, []string{"*.pdf"})
}

func (p *Plugin) vaultScope(r *repoState) string {
	rel, _ := r.repo.Rel(p.h.VaultRoot())
	return rel
}

type autoCommit struct {
	timer  func()
	armed  bool
	pulled bool
	on     bool
	last   time.Time
}

func (a *autoCommit) noteSave(p *Plugin) {
	if !p.boolOption(optionAutoCommit, false) || a.armed || p.vault == nil || p.vault.repo == nil || p.vault.repo.Bare() {
		return
	}
	a.armed = true
	delay := saveCommitDelay
	if minutes := p.intOption(optionAutoMinutes, defaultAutoMinutes); minutes > 0 {
		delay = time.Duration(minutes) * time.Minute
	}
	a.timer = p.h.After(delay, func() {
		a.armed = false
		p.autoCommitVault(true)
	})
}

func (p *Plugin) vaultOpened(r *repoState) {
	p.loadLastBackup(r)
	if p.auto.pulled || r.repo.Bare() || !p.boolOption(optionPullOnOpen, false) {
		return
	}
	p.auto.pulled = true
	p.later(func() { p.pullRepo(r, true) })
}

func (p *Plugin) autoCommitNow() {
	if p.vault == nil || p.vault.repo == nil {
		p.offerSetUp("The vault folder is not a git repository.")
		return
	}
	p.autoCommitVault(false)
}

func (p *Plugin) autoCommitVault(quiet bool) {
	r := p.vault
	if r == nil || r.repo == nil || r.repo.Bare() {
		return
	}
	if r.busy() {
		p.auto.noteSave(p)
		return
	}
	repo, now, push, scope, skip := r.repo, p.now(), p.boolOption(optionPushAfter, false), p.vaultScope(r), p.autoSkip()
	if quiet {
		repo = p.automatic(r)
	} else {
		p.saveRepoDocs(r)
	}
	r.run("Committing vault…", localTimeout, func(ctx context.Context) error {
		return commitVault(ctx, repo, now, scope, skip)
	}, func(err error) {
		switch {
		case err == errNothing:
			if !quiet {
				p.h.Toast(plugin.ToastInfo, "Nothing to commit: the vault is clean.")
			}
		case err == errUnfinished:
			p.h.Toast(plugin.ToastWarn, "Vault not committed: finish or abort the merge, rebase or cherry-pick first.")
		case err == errDetached:
			p.h.Toast(plugin.ToastWarn, "Vault not committed: HEAD is detached. Switch to a branch first.")
		case err != nil:
			p.fail(r, "commit", err)
		default:
			p.auto.last = now
			p.h.SetStatusMessage("Vault committed")
			if push && r.status.Branch.Upstream != "" {
				p.later(func() { p.pushRepo(r, true) })
			}
		}
	})
}

type sentinel string

func (s sentinel) Error() string { return string(s) }

const (
	errNothing    = sentinel("nothing to commit")
	errUnfinished = sentinel("a merge, rebase or cherry-pick is in progress")
	errDetached   = sentinel("HEAD is detached")
)

func (p *Plugin) automatic(r *repoState) gitstate.Repo {
	if p.h.OptionsOf("code").Bool("trust_all", false) || p.trusted(r.repo.Root()) || r == p.vault && p.trusted(p.h.VaultRoot()) {
		return r.repo
	}
	return r.repo.Untrusted()
}

func (p *Plugin) trusted(root string) bool {
	dir := p.h.StateDir()
	if dir == "" {
		return false
	}
	data, err := p.h.FS().ReadFile(path.Join(dir, trust.File))
	if err != nil {
		return false
	}
	return trust.Parse(string(data)).Trusted(root)
}
