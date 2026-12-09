package git

import (
	"strconv"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	optionAutoCommit   = "auto_commit"
	optionAutoMinutes  = "auto_commit_minutes"
	optionPullOnOpen   = "pull_on_open"
	optionPushAfter    = "push_after_commit"
	optionCommitAll    = "commit_when_nothing_staged"
	optionSideBySide   = "diff_side_by_side"
	optionAutoSkip     = "auto_commit_skip_new"
	commitAllAsk       = "ask"
	commitAllAlways    = "commit all"
	commitAllNever     = "never"
	defaultAutoMinutes = 10
)

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(
		plugin.OptionSpec{Key: optionAutoCommit, Label: "Auto-commit notes", Kind: plugin.OptionBool, Default: false,
			Description: "Commit every changed file in the vault repository on a timer, with a generated message. If the vault is not a repository yet, Git: Set Up Vault Backup… makes it one."},
		plugin.OptionSpec{Key: optionAutoMinutes, Label: "Auto-commit every (minutes)", Kind: plugin.OptionInt, Default: defaultAutoMinutes, Min: 0, Max: 1440,
			Description: "How long after the first save the auto-commit runs. 0 commits a few seconds after each save. With auto-commit on, changes are also committed when mdo quits."},
		plugin.OptionSpec{Key: optionAutoSkip, Label: "Keep new files out of auto-commit", Kind: plugin.OptionList, Default: []string{"*.pdf"},
			Description: "New, untracked files matching these patterns are not auto-committed, so exported PDFs stay out of the history. Files already in git are still committed."},
		plugin.OptionSpec{Key: optionPullOnOpen, Label: "Pull when the vault opens", Kind: plugin.OptionBool, Default: false,
			Description: "Run a fast-forward-only pull when mdo opens a vault that is a git repository."},
		plugin.OptionSpec{Key: optionPushAfter, Label: "Push after auto-commit", Kind: plugin.OptionBool, Default: false,
			Description: "Push to the upstream after each auto-commit. Never force-pushes."},
		plugin.OptionSpec{Key: optionCommitAll, Label: "Commit with nothing staged", Kind: plugin.OptionChoice, Default: commitAllAsk,
			Choices:     []string{commitAllAsk, commitAllAlways, commitAllNever},
			Description: "What Commit does when nothing is staged: ask, commit all changes, or refuse."},
		plugin.OptionSpec{Key: optionSideBySide, Label: "Side-by-side diffs", Kind: plugin.OptionBool, Default: false,
			Description: "Open diffs side by side when the window is wide enough."},
	)
}

func (p *Plugin) boolOption(key string, fallback bool) bool {
	return p.h.Options().Bool(key, fallback)
}

func (p *Plugin) intOption(key string, fallback int) int {
	return p.h.Options().Int(key, fallback)
}

func (p *Plugin) textOption(key, fallback string) string {
	if s := p.h.Options().String(key, ""); s != "" {
		return s
	}
	return fallback
}

func (p *Plugin) command(id, title string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: category, Keys: keys, Run: run})
}

func (p *Plugin) editorCommand(id, title string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: category, Keys: keys, Scope: plugin.ScopeEditor, Run: run})
}

func (p *Plugin) registerCommands() {
	h := p.h
	h.AddCommand(plugin.Command{
		ID: "git.show-scm", Title: "Show Source Control", Category: category, Keys: []string{"ctrl+shift+g", "ctrl+alt+g"},
		Checked: func() bool { return p.registered && h.PanelVisible(panelID) },
		Run:     p.showPanel,
	})
	p.command("git.refresh", "Refresh", p.refreshCommand)
	p.command("git.commit", "Commit…", func() { p.commitCommand(false) })
	p.command("git.commit-amend", "Commit (Amend)…", func() { p.commitCommand(true) })
	p.command("git.stage-file", "Stage File", p.stageActive)
	p.command("git.unstage-file", "Unstage File", p.unstageActive)
	p.command("git.discard-file", "Discard Changes in File…", p.discardActive)
	p.command("git.stage-all", "Stage All Changes", p.stageAll)
	p.command("git.unstage-all", "Unstage All Changes", p.unstageAll)
	p.command("git.discard-all", "Discard All Changes…", p.discardAll)
	p.editorCommand("git.next-change", "Next Change", func() { p.jumpChange(true) }, "alt+f5")
	p.editorCommand("git.prev-change", "Previous Change", func() { p.jumpChange(false) }, "alt+shift+f5")
	h.AddCommand(plugin.Command{ID: "git.peek-change", Title: "Peek Change", Category: category, Keys: []string{"alt+f3"}, Keywords: []string{"diff", "changes", "compare"}, Scope: plugin.ScopeEditor, Run: p.peekChange})
	p.editorCommand("git.revert-change", "Revert Change", p.revertChangeAtCursor)
	p.editorCommand("git.stage-change", "Stage Change", p.stageChangeAtCursor, "alt+shift+s")
	h.AddCommand(plugin.Command{ID: "git.open-changes", Title: "Open Changes", Category: category, Keywords: []string{"diff", "compare"}, Run: func() { p.openActiveDiff(false) }})
	h.AddCommand(plugin.Command{ID: "git.compare-branch", Title: "Compare with Branch…", Category: category, Keywords: []string{"review", "compare", "diff", "branch", "pr", "changes"}, Run: p.compareCommand})
	h.AddCommand(plugin.Command{ID: "git.close-compare", Title: "Close Branch Comparison", Category: category, Keywords: []string{"compare", "review"}, Enabled: p.comparing, Run: p.closeCompare})
	h.AddCommand(plugin.Command{ID: "git.open-changes-tab", Title: "Open Changes in Tab", Category: category, Keywords: []string{"diff", "compare"}, Run: p.openActiveDiffTab})
	p.command("git.open-staged", "Open Staged Changes", func() { p.openActiveDiff(true) })
	p.command("git.open-head", "Open File at HEAD", p.openActiveAtHead)
	p.command("git.branches", "Switch Branch…", p.branchPicker)
	p.command("git.create-branch", "Create Branch…", p.createBranch)
	p.command("git.delete-branch", "Delete Branch…", p.deleteBranchPicker)
	p.command("git.file-history", "File History…", p.fileHistory)
	p.command("git.log", "Repository History…", p.repoHistory)
	p.h.AddCommand(plugin.Command{ID: "git.toggle-blame", Title: "Toggle Blame", Category: category, Checked: func() bool { return p.blameOn }, Run: p.toggleBlame})
	h.AddCommand(plugin.Command{ID: "git.blame-show-commit", Title: "Show This Commit", Category: category, Keywords: []string{"blame", "commit", "who changed", "patch"}, Scope: plugin.ScopeEditor, Run: p.showBlameCommit})
	p.command("git.fetch", "Fetch", p.fetch)
	p.command("git.pull", "Pull", p.pull)
	p.command("git.push", "Push", p.push)
	p.command("git.cancel", "Cancel Running Operation", p.cancel)
	p.editorCommand("git.conflict-resolve", "Resolve Conflict…", p.resolveAtCursor)
	p.editorCommand("git.conflict-current", "Accept Current Change", func() { p.acceptAtCursor(0) })
	p.editorCommand("git.conflict-incoming", "Accept Incoming Change", func() { p.acceptAtCursor(1) })
	p.editorCommand("git.conflict-both", "Accept Both Changes", func() { p.acceptAtCursor(2) })
	p.command("git.mark-resolved", "Mark Resolved", p.markResolved)
	h.AddCommand(plugin.Command{ID: "git.auto-commit-now", Title: "Commit Vault Now", Category: category, Keywords: []string{"backup", "back up now", "snapshot"}, Run: p.autoCommitNow})
	h.AddCommand(plugin.Command{ID: "git.setup-backup", Title: "Set Up Vault Backup…", Category: category, Keywords: []string{"back up"}, Enabled: p.canSetUpBackup, Run: p.setUpBackup})
}

func (p *Plugin) registerPanel() {
	p.h.AddPanel(plugin.Panel{ID: panelID, Title: "Source Control", Icon: icons.GitBranch, Dock: plugin.DockLeft, Order: 15, Component: p.panel})
}

func (p *Plugin) registerMenu() {
	items := func(ids ...string) []plugin.MenuItem {
		out := make([]plugin.MenuItem, len(ids))
		for i, id := range ids {
			out[i] = plugin.CommandItem(id)
		}
		return out
	}
	p.h.AddMenuItems(menuGit, 10, items("git.show-scm", "git.refresh")...)
	p.h.AddMenuItems(menuGit, 20, items("git.commit", "git.commit-amend", "git.stage-all", "git.unstage-all", "git.discard-all")...)
	p.h.AddMenuItems(menuGit, 30, items("git.open-changes", "git.open-changes-tab", "git.open-staged", "git.next-change", "git.prev-change", "git.peek-change", "git.stage-change", "git.revert-change", "git.compare-branch")...)
	p.h.AddMenuItems(menuGit, 30, plugin.MenuItem{Command: "git.close-compare", Visible: p.comparing})
	p.h.AddMenuItems(menuGit, 40, items("git.branches", "git.create-branch", "git.delete-branch")...)
	p.h.AddMenuItems(menuGit, 50, items("git.file-history", "git.log", "git.toggle-blame", "git.blame-show-commit")...)
	p.h.AddMenuItems(menuGit, 60, items("git.fetch", "git.pull", "git.push", "git.cancel")...)
	p.h.AddMenuItems(menuGit, 70, plugin.MenuItem{Command: "git.setup-backup", Visible: p.canSetUpBackup})
}

func (p *Plugin) registerStatus() {
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".branch", Side: plugin.SideLeft, Priority: 88, Role: theme.StatusMuted, HasRole: true,
		Text: p.statusText, Compact: p.statusCompact, OnClick: p.showPanel,
	})
}

func (p *Plugin) statusText() string {
	r := p.current()
	if r == nil || r.repo == nil {
		return ""
	}
	if r.repo.Bare() {
		return "git: bare"
	}
	if !r.loaded {
		return "git…"
	}
	b := r.status.Branch
	ic := p.h.Icons()
	text := b.Name()
	if b.Detached {
		text = "(detached " + text + ")"
	}
	text = ic.Glyph(icons.GitBranch) + " " + text
	if r.op != "" {
		text += " " + ic.Glyph(icons.Clock) + " " + r.op
	}
	if b.Ahead > 0 {
		text += " " + ic.Glyph(icons.ArrowUp) + strconv.Itoa(b.Ahead)
	}
	if b.Behind > 0 {
		text += " " + ic.Glyph(icons.ArrowDown) + strconv.Itoa(b.Behind)
	}
	if n := r.status.Dirty(); n > 0 {
		text += " " + ic.Glyph(icons.Dirty) + strconv.Itoa(n)
	}
	if c := len(r.status.Conflicts()); c > 0 {
		text += " " + ic.Glyph(icons.Warning) + strconv.Itoa(c)
	}
	return text
}

func (p *Plugin) statusCompact() string {
	r := p.current()
	if r == nil || r.repo == nil || !r.loaded || r.repo.Bare() {
		return ""
	}
	text := r.status.Branch.Name()
	if n := r.status.Dirty(); n > 0 {
		text += " " + p.h.Icons().Glyph(icons.Dirty) + strconv.Itoa(n)
	}
	return text
}

func (p *Plugin) showPanel() {
	if _, ok := p.requireRepo(); !ok {
		return
	}
	if p.h.PanelVisible(panelID) {
		p.h.FocusPanel(panelID)
		return
	}
	p.h.ShowPanel(panelID)
	p.h.FocusPanel(panelID)
}

func (p *Plugin) refreshCommand() {
	r, ok := p.requireRepo()
	if !ok {
		return
	}
	r.stamp = ""
	r.load()
	p.h.SetStatusMessage("Refreshing git status…")
}

func (p *Plugin) editorContextMenu(ctx plugin.ContextInfo) []plugin.MenuItem {
	ds, ok := p.docState(ctx.Doc)
	if !ok {
		return nil
	}
	var out []plugin.MenuItem
	if _, inConflict := conflictAt(ds, ctx.Pos.Line); inConflict {
		line := ctx.Pos.Line
		doc := ctx.Doc
		out = append(out,
			plugin.ActionItem("Accept Current Change", func() { p.accept(doc, line, 0) }),
			plugin.ActionItem("Accept Incoming Change", func() { p.accept(doc, line, 1) }),
			plugin.ActionItem("Accept Both Changes", func() { p.accept(doc, line, 2) }),
		)
	}
	if hunks := p.freshHunks(ds); len(hunks) > 0 {
		line := ctx.Pos.Line
		if _, onChange := hunkAtLine(hunks, line); onChange {
			doc := ctx.Doc
			out = append(out,
				plugin.ActionItem("Peek Change", func() { p.peekAt(doc, line) }),
				plugin.ActionItem("Revert Change", func() { p.revertAt(doc, line) }),
				plugin.ActionItem("Stage Change", func() { p.stageAt(doc, line) }),
			)
		}
	}
	if p.blameOn {
		line, r := ctx.Pos.Line, ds.repo
		out = append(out, plugin.ActionItem("Show This Commit", func() { p.blameCommitAt(r, ds, line) }))
	}
	if len(out) > 0 {
		out = append([]plugin.MenuItem{plugin.Separator()}, out...)
	}
	return out
}
