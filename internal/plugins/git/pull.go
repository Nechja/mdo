package git

import (
	"context"
	"errors"
	"path"
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
)

type pulled struct {
	upstream gitstate.Upstream
	before   string
	after    string
	files    []string
	authors  []string
	moved    bool
}

func (p *Plugin) pullRepo(r *repoState, quiet bool) {
	p.syncRepo(r, quiet, false)
}

func (p *Plugin) sync() {
	r, ok := p.requireWorkTree()
	if !ok {
		return
	}
	p.syncRepo(r, false, true)
}

func (p *Plugin) syncRepo(r *repoState, quiet, thenPush bool) {
	if r.operation.Active() {
		p.h.Toast(plugin.ToastWarn, "Finish the "+r.operation.Noun()+" first: Continue or Abort it, then pull.")
		return
	}
	repo := r.repo
	if quiet {
		repo = p.automatic(r)
	}
	var got pulled
	label := "Pulling…"
	if thenPush {
		label = "Syncing…"
	}
	r.run(label, remoteTimeout, func(ctx context.Context) error {
		var err error
		got, err = fetchAndFastForward(ctx, repo)
		return err
	}, func(err error) {
		switch {
		case errors.Is(err, gitstate.ErrRepoRemoteCommands):
			p.h.Toast(plugin.ToastInfo, "Pull on open skipped: "+err.Error()+". Use Git: Pull to pull it yourself.")
		case gitstate.KindOf(err) == gitstate.FailNoUpstream:
			if !quiet {
				p.h.Toast(plugin.ToastInfo, "This branch has no upstream to pull from. Push it first to publish it.")
			}
		case err != nil:
			p.fail(r, "pull", err)
		case got.upstream.Rewritten:
			p.offerRewrite(r, got.upstream)
		case got.upstream.Ahead > 0 && got.upstream.Behind > 0:
			p.offerMerge(r, got.upstream, thenPush)
		default:
			p.dismissFailures(r)
			if got.moved {
				p.notePulled(r, got)
			} else if !quiet && !thenPush {
				p.h.SetStatusMessage("Already up to date with " + got.upstream.Name)
			}
			if thenPush && got.upstream.Ahead > 0 {
				p.later(func() { p.pushRepo(r, false) })
			} else if thenPush && !got.moved {
				p.h.SetStatusMessage("In sync with " + got.upstream.Name)
			}
		}
	})
}

func fetchAndFastForward(ctx context.Context, repo gitstate.Repo) (pulled, error) {
	var got pulled
	if err := repo.Fetch(ctx); err != nil {
		return got, err
	}
	u, err := repo.Upstream(ctx)
	got.upstream = u
	if err != nil || u.Rewritten || u.Behind == 0 || u.Ahead > 0 {
		return got, err
	}
	if err := repo.FastForward(ctx); err != nil {
		return got, err
	}
	got.before, got.after, got.moved = u.Head, u.Tip, true
	got.files, got.authors = changesBetween(ctx, repo, u.Head, u.Tip)
	return got, nil
}

func changesBetween(ctx context.Context, repo gitstate.Repo, before, after string) (files, authors []string) {
	if changed, err := repo.DiffNames(ctx, before, after); err == nil {
		for _, f := range changed {
			files = append(files, f.Path)
		}
	}
	commits, _ := repo.LogRange(ctx, before, after, 200)
	seen := map[string]bool{}
	for i := len(commits) - 1; i >= 0; i-- {
		if a := commits[i].Author; a != "" && !seen[a] {
			seen[a] = true
			authors = append(authors, a)
		}
	}
	return files, authors
}

func whom(authors []string) string {
	switch len(authors) {
	case 0:
		return "the remote"
	case 1:
		return authors[0]
	case 2:
		return authors[0] + " and " + authors[1]
	}
	return authors[0] + " and " + plural(len(authors)-1, "other")
}

func countedFiles(files []string) string {
	notes := true
	for _, f := range files {
		if ext := strings.ToLower(path.Ext(f)); ext != ".md" && ext != ".markdown" {
			notes = false
		}
	}
	if notes && len(files) > 0 {
		return plural(len(files), "note")
	}
	return plural(len(files), "file")
}

func (p *Plugin) notePulled(r *repoState, got pulled) {
	p.reloadPulled(r, got)
	text := "Pulled " + countedFiles(got.files) + " from " + whom(got.authors)
	if !p.gitTools() || got.before == "" {
		p.h.Toast(plugin.ToastSuccess, text+".")
		return
	}
	before := got.before
	p.h.ToastWithAction(plugin.ToastSuccess, text, plugin.ToastAction{Label: "View Changes", Run: func() {
		p.compareWith(r, shortRev(before), "HEAD", false)
	}})
}

func (p *Plugin) reloadPulled(r *repoState, got pulled) {
	author := whom(got.authors)
	changed := map[string]bool{}
	for _, f := range got.files {
		changed[f] = true
	}
	for _, ds := range p.docs {
		if ds.repo != r || ds.doc.Modified() {
			continue
		}
		if !changed[ds.rel] {
			_ = p.h.ReloadDocument(ds.doc)
			continue
		}
		p.h.KeepVersion(ds.doc.Path(), ds.doc.Buffer().Bytes(), history.BeforePulled(author))
		if err := p.h.ReloadDocument(ds.doc); err != nil {
			p.h.Logf("git: reload %s: %v", ds.rel, err)
			continue
		}
		ds.pulledFrom, ds.pulledV = author, ds.doc.Buffer().Version()
	}
}

func (p *Plugin) offerRewrite(r *repoState, u gitstate.Upstream) {
	who := nonEmpty(u.Author, "Someone")
	gone := plural(u.Lost, "commit")
	keep := "Use Theirs and Keep My Commits puts your copy on their version"
	if u.Mine > 0 {
		keep += " and adds back only the " + plural(u.Mine, "commit") + " you made since"
	}
	message := who + " replaced the history of " + u.Branch() + " on the server: " + gone + " you had " + isAre(u.Lost) + " no longer there. " + keep + ". Merge Anyway keeps everything, which brings back what " + who + " removed."
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   who + " rewrote " + u.Branch(),
		Message: message,
		Buttons: []plugin.Button{{Label: "Use Theirs and Keep My Commits", Default: true}, {Label: "Merge Anyway", Danger: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			switch i {
			case 0:
				p.replayMine(r, u)
			case 1:
				p.mergeUpstream(r, u, false)
			}
		},
	})
}

func isAre(n int) string {
	if n == 1 {
		return "is"
	}
	return "are"
}

func (p *Plugin) replayMine(r *repoState, u gitstate.Upstream) {
	repo := r.repo
	var files, authors []string
	r.run("Moving onto "+u.Name+"…", localTimeout, func(ctx context.Context) error {
		if err := repo.RebaseOnto(ctx, u.Tip, u.Fork); err != nil {
			return err
		}
		files, authors = changesBetween(ctx, repo, u.Head, u.Tip)
		return nil
	}, func(err error) {
		switch {
		case err == nil:
			p.dismissFailures(r)
			p.reloadPulled(r, pulled{files: files, authors: authors})
			p.h.Toast(plugin.ToastSuccess, "Your copy now matches "+u.Name+" with "+plural(u.Mine, "commit")+" of yours on top.")
		case repo.OperationInProgress():
			p.reloadAll(r)
			p.h.Toast(plugin.ToastWarn, "One of your commits conflicts with "+nonEmpty(u.Author, "their")+" version. Resolve it, then Continue, Skip or Abort.")
		case gitstate.KindOf(err) == gitstate.FailOverwrite || strings.Contains(gitstate.Output(err), "unstaged changes") || strings.Contains(gitstate.Output(err), "uncommitted changes"):
			p.h.Toast(plugin.ToastWarn, "Not moved: you have changed files that are not committed yet. Commit them first, then pull again.")
		default:
			p.fail(r, "rebase", err)
		}
	})
}

func (p *Plugin) offerMerge(r *repoState, u gitstate.Upstream, thenPush bool) {
	text := "Your " + u.Branch() + " and " + u.Name + " both have new commits (" + itoa(u.Ahead) + " of yours, " + itoa(u.Behind) + " of theirs)."
	p.h.ToastWithAction(plugin.ToastWarn, text, plugin.ToastAction{Label: "Merge Their Changes", Run: func() { p.mergeUpstream(r, u, thenPush) }})
}

func (p *Plugin) mergeUpstream(r *repoState, u gitstate.Upstream, thenPush bool) {
	if r.busy() {
		p.h.Toast(plugin.ToastInfo, "Git is still busy: "+r.op)
		return
	}
	repo := r.repo
	ref := gitstate.Ref{Name: u.Name, Remote: true}
	var files, authors []string
	r.run("Merging "+u.Name+"…", localTimeout, func(ctx context.Context) error {
		_, err := repo.Merge(ctx, ref)
		if err == nil {
			files, authors = changesBetween(ctx, repo, u.Head, "HEAD")
		}
		return err
	}, func(err error) {
		switch {
		case err == nil:
			p.dismissFailures(r)
			p.reloadPulled(r, pulled{files: files, authors: authors})
			p.h.Toast(plugin.ToastSuccess, "Merged "+u.Name+" into "+u.Branch()+".")
			if thenPush {
				p.later(func() { p.pushRepo(r, false) })
			}
		case repo.MergeInProgress():
			p.reloadAll(r)
			p.h.Toast(plugin.ToastWarn, "The merge stopped at conflicts. Resolve them, then use Commit Merge, or Abort Merge to undo it.")
		default:
			p.fail(r, "merge", err)
		}
	})
}

func (p *Plugin) dismissFailures(*repoState) {
	if d, ok := p.h.(interface{ DismissProblems() }); ok {
		d.DismissProblems()
	}
}
