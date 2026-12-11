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
	before  string
	files   []string
	authors []string
	moved   bool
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
	p.syncAttempt(r, quiet, thenPush, 0)
}

func (p *Plugin) syncAttempt(r *repoState, quiet, thenPush bool, attempt int) {
	if r.operation.Active() {
		p.h.Toast(plugin.ToastWarn, "Finish the "+r.operation.Noun()+" first: Continue or Abort it, then pull.")
		return
	}
	repo := r.repo
	if quiet {
		repo = p.automatic(r)
	}
	var plan dirtySync
	label := "Pulling…"
	if thenPush {
		label = "Syncing…"
	}
	r.run(label, remoteTimeout, func(ctx context.Context) error {
		if err := repo.Fetch(ctx); err != nil {
			return err
		}
		u, err := repo.Upstream(ctx)
		plan.upstream = u
		if err != nil {
			return err
		}
		plan, err = readDirty(ctx, repo, u, false)
		if err == nil && u.Behind > 0 {
			_, plan.authors = changesBetween(ctx, repo, u.Head, u.Tip)
		}
		return err
	}, func(err error) {
		u := plan.upstream
		switch {
		case errors.Is(err, gitstate.ErrRepoRemoteCommands):
			p.h.Toast(plugin.ToastInfo, "Pull on open skipped: "+err.Error()+". Use Git: Pull to pull it yourself.")
		case gitstate.KindOf(err) == gitstate.FailNoUpstream:
			if !quiet {
				p.noUpstream(r, thenPush)
			}
		case err != nil:
			p.failSync(r, "pull", err)
		case len(plan.conflicts) > 0:
			if !quiet {
				p.h.Toast(plugin.ToastWarn, "Resolve the conflicts in "+strings.Join(plan.conflicts, ", ")+" first, then "+syncVerb(thenPush)+" again.")
			}
		case u.Rewritten:
			p.offerRewrite(r, u)
		case u.Replaced:
			p.offerReplace(r, u)
		case u.Ahead > 0 && u.Behind > 0 && quiet:
			p.offerMerge(r, u, false)
		case u.Behind > 0:
			if p.keptDirty(plan, quiet) {
				p.integrate(r, plan, quiet, thenPush, attempt)
			}
		default:
			p.dismissFailures(r)
			switch {
			case thenPush && u.Ahead > 0:
				p.later(func() { p.pushRepo(r, false) })
			case thenPush:
				p.h.SetStatusMessage("In sync with " + u.Name)
			case !quiet:
				p.h.SetStatusMessage("Already up to date with " + u.Name)
			}
		}
	})
}

func syncVerb(thenPush bool) string {
	if thenPush {
		return "Sync"
	}
	return "pull"
}

func (p *Plugin) noUpstream(r *repoState, thenPush bool) {
	if len(r.repo.Remotes(context.Background())) == 0 {
		p.h.Toast(plugin.ToastInfo, noRemote)
		return
	}
	if thenPush && !r.status.Branch.Detached {
		p.publish(r, r.status.Branch.Head)
		return
	}
	p.h.Toast(plugin.ToastInfo, "This branch has no upstream to pull from. Push it first to publish it.")
}

const noRemote = "This repository is only on this computer: it has no remote to sync with. To add one, run git remote add origin <url> in a terminal."

func (p *Plugin) keptDirty(plan dirtySync, quiet bool) bool {
	err := keepDirty(plan, p.h.KeepsVersions(), p.h.KeepVersion)
	if err == nil {
		return true
	}
	var names []string
	for _, f := range plan.touched() {
		names = append(names, f.rel)
	}
	p.h.Logf("git: keep set-aside edits: %v", err)
	if quiet {
		return false
	}
	if errors.Is(err, errHistoryOff) {
		p.h.Toast(plugin.ToastWarn, "Nothing changed: your edits in "+strings.Join(names, ", ")+" would be set aside while their changes come in, and Local History is off, so there is nowhere to keep a copy. Turn on Local History in Preferences, then try again.")
		return false
	}
	p.h.Toast(plugin.ToastWarn, "Nothing changed: your edits in "+strings.Join(names, ", ")+" could not be kept in Local History first ("+err.Error()+").")
	return false
}

func theirsMarker(plan dirtySync) string {
	if len(plan.authors) == 0 {
		return plan.upstream.Name
	}
	return whom(plan.authors) + " (" + plan.upstream.Name + ")"
}

func plainMergeMessage(plan dirtySync) string {
	if len(plan.authors) == 0 {
		return "Merge changes from " + plan.upstream.Name
	}
	return "Merge changes from " + whom(plan.authors)
}

func (p *Plugin) integrate(r *repoState, plan dirtySync, quiet, thenPush bool, attempt int) {
	repo := r.repo
	if quiet {
		repo = p.automatic(r)
	}
	u := plan.upstream
	merging := u.Ahead > 0
	var got pulled
	var res applied
	var stopped []string
	label := "Pulling…"
	if merging {
		label = "Merging " + u.Name + "…"
	}
	w := p.worktree(repo, history.BeforePulled(whom(plan.authors)))
	r.run(label, localTimeout, func(ctx context.Context) error {
		var err error
		got, res, stopped, err = integrateWork(ctx, w, plan, merging)
		return err
	}, func(err error) {
		switch {
		case err == errChangedMeanwhile && attempt < 2:
			p.later(func() { p.syncAttempt(r, quiet, thenPush, attempt+1) })
		case err == errChangedMeanwhile:
			p.h.Toast(plugin.ToastWarn, "Not synced: files kept changing. Nothing changed.")
		case err != nil && repo.MergeInProgress():
			r.held, r.heldPush = &plan, thenPush
			p.reloadAll(r)
			text := "The merge stopped at conflicts. Resolve them, then use Commit Merge, or Abort Merge to undo it."
			if n := len(plan.touched()); n > 0 {
				text += " Your edits in " + plural(n, "file") + " are set aside and come back when the merge is finished or aborted."
			}
			p.h.Toast(plugin.ToastWarn, text)
			if len(stopped) > 0 {
				p.openFirstConflict(r, stopped[0])
			}
		case err != nil:
			p.failSync(r, "pull", err)
		default:
			p.dismissFailures(r)
			got.before, got.moved = u.Head, true
			p.reloadPulled(r, got)
			p.notePulledDirty(r, got, res, merging)
			if thenPush && (merging || u.Ahead > 0) {
				p.later(func() { p.pushRepo(r, false) })
			}
		}
	})
}

func (p *Plugin) notePulledDirty(r *repoState, got pulled, res applied, merged bool) {
	text := "Pulled " + countedFiles(got.files) + " from " + whom(got.authors)
	if merged {
		text = "Merged " + countedFiles(got.files) + " from " + whom(got.authors)
	}
	if len(res.merged) > 0 {
		text += " · your edits kept in " + strings.Join(res.merged, ", ")
	}
	if len(res.kept) > 0 {
		text += " · kept your " + strings.Join(res.kept, ", ") + " (removed or replaced on their side)"
	}
	if len(res.returned) > 0 {
		text += " · " + strings.Join(res.returned, ", ") + " came back: they changed what you deleted"
	}
	if len(res.conflict) > 0 {
		p.h.Toast(plugin.ToastWarn, text+". Your edits and theirs overlap in "+strings.Join(res.conflict, ", ")+": choose at the markers.")
		p.openFirstConflict(r, res.conflict[0])
		return
	}
	if !p.gitTools() || got.before == "" {
		p.h.Toast(plugin.ToastSuccess, text+".")
		return
	}
	before := got.before
	p.h.ToastWithAction(plugin.ToastSuccess, text, plugin.ToastAction{Label: "View Changes", Run: func() {
		p.compareWith(r, shortRev(before), "HEAD", false)
	}})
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

func (p *Plugin) reloadPulled(r *repoState, got pulled) {
	author := whom(got.authors)
	changed := map[string]bool{}
	for _, f := range got.files {
		changed[f] = true
	}
	var unkept, stale []string
	for _, ds := range p.docs {
		if ds.repo != r || ds.doc.Modified() {
			continue
		}
		if !changed[ds.rel] {
			_ = p.h.ReloadDocument(ds.doc)
			continue
		}
		if plugin.KeepBeforeReplacing(p.h, ds.doc, history.BeforePulled(author)) != plugin.VersionKept {
			unkept = append(unkept, ds.rel)
		}
		if err := p.h.ReloadDocument(ds.doc); err != nil {
			p.h.Logf("git: reload %s: %v", ds.rel, err)
			stale = append(stale, ds.rel+" ("+plugin.ErrorReason(err)+")")
			continue
		}
		ds.pulledFrom, ds.pulledV = author, ds.doc.Buffer().Version()
	}
	switch {
	case len(stale) > 0:
		p.h.Toast(plugin.ToastWarn, "Not reloaded: "+strings.Join(stale, ", ")+".")
	case len(unkept) > 0:
		p.h.Toast(plugin.ToastWarn, "No earlier version saved for "+strings.Join(unkept, ", ")+". It is still in git.")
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
	var plan dirtySync
	r.run("Moving onto "+u.Name+"…", localTimeout, func(ctx context.Context) error {
		var err error
		plan, err = readDirty(ctx, repo, u, true)
		if err == nil {
			_, plan.authors = changesBetween(ctx, repo, u.Head, u.Tip)
		}
		return err
	}, func(err error) {
		switch {
		case err != nil:
			p.failSync(r, "rebase", err)
		case len(plan.conflicts) > 0:
			p.h.Toast(plugin.ToastWarn, "Resolve the conflicts in "+strings.Join(plan.conflicts, ", ")+" first, then sync again.")
		case p.keptDirty(plan, false):
			p.moveOnto(r, plan)
		}
	})
}

func (p *Plugin) moveOnto(r *repoState, plan dirtySync) {
	repo, u := r.repo, plan.upstream
	var got pulled
	var res applied
	w := p.worktree(repo, history.BeforePulled(whom(plan.authors)))
	r.run("Moving onto "+u.Name+"…", localTimeout, func(ctx context.Context) error {
		var err error
		got, res, err = replayWork(ctx, w, plan)
		return err
	}, func(err error) {
		switch {
		case err == errChangedMeanwhile:
			p.h.Toast(plugin.ToastWarn, "Not moved: files kept changing. Nothing changed.")
		case err != nil && repo.OperationInProgress():
			r.held, r.heldPush = &plan, false
			p.reloadAll(r)
			text := "One of your commits conflicts with " + nonEmpty(u.Author, "their") + " version. Resolve it, then Continue, Skip or Abort."
			if n := len(plan.touched()); n > 0 {
				text += " Your edits in " + plural(n, "file") + " are set aside and come back when the rebase is finished or aborted."
			}
			p.h.Toast(plugin.ToastWarn, text)
		case err != nil:
			p.reloadAll(r)
			p.failSync(r, "rebase", err)
		default:
			p.dismissFailures(r)
			p.reloadPulled(r, got)
			if len(res.conflict) > 0 {
				p.h.Toast(plugin.ToastWarn, "Your copy now matches "+u.Name+". Your edits and theirs overlap in "+strings.Join(res.conflict, ", ")+": choose at the markers.")
				p.openFirstConflict(r, res.conflict[0])
				return
			}
			p.h.Toast(plugin.ToastSuccess, "Your copy now matches "+u.Name+" with "+plural(u.Mine, "commit")+" of yours on top.")
		}
	})
}

func (p *Plugin) offerMerge(r *repoState, u gitstate.Upstream, thenPush bool) {
	text := "Your " + u.Branch() + " and " + u.Name + " both have new commits (" + itoa(u.Ahead) + " of yours, " + itoa(u.Behind) + " of theirs)."
	p.h.ToastWithAction(plugin.ToastWarn, text, plugin.ToastAction{Label: "Merge Their Changes", Run: func() { p.mergeUpstream(r, u, thenPush) }})
}

func (p *Plugin) mergeUpstream(r *repoState, u gitstate.Upstream, thenPush bool) {
	repo := r.repo
	var plan dirtySync
	r.run("Merging "+u.Name+"…", localTimeout, func(ctx context.Context) error {
		var err error
		plan, err = readDirty(ctx, repo, u, false)
		if err == nil {
			_, plan.authors = changesBetween(ctx, repo, u.Head, u.Tip)
		}
		return err
	}, func(err error) {
		switch {
		case err != nil:
			p.failSync(r, "merge", err)
		case len(plan.conflicts) > 0:
			p.h.Toast(plugin.ToastWarn, "Resolve the conflicts in "+strings.Join(plan.conflicts, ", ")+" first, then merge again.")
		case u.Behind == 0:
			p.h.SetStatusMessage("Already up to date with " + u.Name)
		case p.keptDirty(plan, false):
			p.integrate(r, plan, false, thenPush, 2)
		}
	})
}

func (p *Plugin) dismissFailures(*repoState) {
	if d, ok := p.h.(interface{ DismissProblems() }); ok {
		d.DismissProblems()
	}
}

func unmergedPaths(ctx context.Context, repo gitstate.Repo) []string {
	s, err := repo.Status(ctx)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range s.Conflicts() {
		out = append(out, e.Path)
	}
	return out
}

func (p *Plugin) failSync(r *repoState, op string, err error) {
	if gitstate.KindOf(err) == gitstate.FailOverwrite {
		p.notOverwritten(err)
		return
	}
	p.fail(r, op, err)
}

func (p *Plugin) notOverwritten(err error) {
	p.h.Logf("git: sync refused to overwrite: %v", err)
	p.h.Toast(plugin.ToastWarn, overwriteRefused(gitstate.Output(err)))
}

func overwriteRefused(output string) string {
	var files []string
	for _, line := range strings.Split(output, "\n") {
		if strings.HasPrefix(line, "\t") {
			files = append(files, strings.TrimSpace(line))
		}
	}
	where := "your edits"
	if len(files) > 0 {
		where += " in " + strings.Join(files, ", ")
	}
	return "Nothing changed: git stopped rather than write over " + where + ". Your files are as they were; sync again."
}
