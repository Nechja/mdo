package git

import (
	"strconv"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	optionAutoCommit     = "auto_commit"
	optionAutoMinutes    = "auto_commit_minutes"
	optionPullOnOpen     = "pull_on_open"
	optionPushAfter      = "push_after_commit"
	optionCommitAll      = "commit_when_nothing_staged"
	optionAutoSkip       = "auto_commit_skip_new"
	optionBackupFolders  = "backup_folders"
	optionBackupMigrated = "backup_folders_migrated"
	optionShowTools      = "show_git_tools"
	commitAllAsk         = "ask"
	commitAllAlways      = "commit all"
	commitAllNever       = "never"
	defaultAutoMinutes   = 10
)

var defaultAutoSkip = []string{"*.pdf"}

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(
		plugin.OptionSpec{Key: optionAutoCommit, Label: "Keep earlier versions of my notes", Kind: plugin.OptionBool, Default: false,
			Description: "Save a version of your changed notes and pictures every few minutes and when mdo quits, in the backed-up folders below. Git: Set Up Vault Backup… adds a folder; Git: Turn Off Vault Backup removes it."},
		plugin.OptionSpec{Key: optionBackupFolders, Label: "Backed-up folders", Kind: plugin.OptionList, Default: []string{},
			Description: "Only these folders get versions saved and copied. Other folders and repositories you open are left alone."},
		plugin.OptionSpec{Key: optionPushAfter, Label: "Also copy them to the remote", Kind: plugin.OptionBool, Default: false,
			Description: "After each saved version, push it to the remote of a backed-up folder. Never force-pushes."},
		plugin.OptionSpec{Key: optionAutoMinutes, Label: "Save a version every (minutes)", Kind: plugin.OptionInt, Default: defaultAutoMinutes, Min: 0, Max: 1440,
			Description: "How long after the first save a version is kept. 0 saves one a few seconds after each save."},
		plugin.OptionSpec{Key: optionAutoSkip, Label: "Leave these new files out", Kind: plugin.OptionList, Default: defaultAutoSkip,
			Description: "New files matching these patterns are not backed up, e.g. *.pdf or drafts/. The exports folder, hidden folders and files that are not notes or pictures always stay out."},
		plugin.OptionSpec{Key: optionShowTools, Label: "Show Git tools", Kind: plugin.OptionBool, Default: false,
			Description: "Show branches, staging, the Git status and file badges in a backed-up notes folder too. Without it, a backed-up folder only shows backup commands."},
		plugin.OptionSpec{Key: optionPullOnOpen, Label: "Pull when the folder opens", Kind: plugin.OptionBool, Default: false,
			Description: "Run a fast-forward-only pull when mdo opens a folder that is a git repository."},
		plugin.OptionSpec{Key: optionCommitAll, Label: "Commit with nothing staged", Kind: plugin.OptionChoice, Default: commitAllAsk,
			Choices:     []string{commitAllAsk, commitAllAlways, commitAllNever},
			Description: "What Commit does when nothing is staged: ask, commit all changes, or refuse."},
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
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: category, Keys: keys, Enabled: p.gitTools, Run: run})
}

func (p *Plugin) editorCommand(id, title string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: category, Keys: keys, Scope: plugin.ScopeEditor, Enabled: p.gitTools, Run: run})
}

func (p *Plugin) registerCommands() {
	h := p.h
	h.AddCommand(plugin.Command{
		ID: "git.show-scm", Title: "Show Source Control", Category: category, Keys: []string{"ctrl+shift+g", "ctrl+alt+g"},
		Checked: func() bool { return p.registered && h.PanelVisible(panelID) },
		Enabled: p.gitTools, Run: p.showPanel,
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
	h.AddCommand(plugin.Command{ID: "git.peek-change", Title: "Peek Change", Category: category, Keys: []string{"alt+f3"}, Keywords: []string{"diff", "changes", "compare"}, Scope: plugin.ScopeEditor, Enabled: p.gitTools, Run: p.peekChange})
	p.editorCommand("git.revert-change", "Revert Change", p.revertChangeAtCursor)
	p.editorCommand("git.stage-change", "Stage Change", p.stageChangeAtCursor, "alt+shift+s")
	h.AddCommand(plugin.Command{ID: "git.open-changes", Title: "Open Changes", Category: category, Keywords: []string{"diff", "compare"}, Enabled: p.gitTools, Run: func() { p.openActiveDiff(false) }})
	h.AddCommand(plugin.Command{ID: "git.compare-branch", Title: "Compare with Branch…", Category: category, Keywords: []string{"review", "compare", "diff", "branch", "pr", "changes"}, Enabled: p.gitTools, Run: p.compareCommand})
	h.AddCommand(plugin.Command{ID: "git.close-compare", Title: "Close Branch Comparison", Category: category, Keywords: []string{"compare", "review"}, Enabled: p.comparing, Run: p.closeCompare})
	h.AddCommand(plugin.Command{ID: "git.open-changes-tab", Title: "Open Changes in Tab", Category: category, Enabled: p.gitTools, Run: p.openActiveDiffTab})
	p.command("git.open-staged", "Open Staged Changes", func() { p.openActiveDiff(true) })
	p.command("git.open-head", "Open File at HEAD", p.openActiveAtHead)
	p.command("git.branches", "Switch Branch…", p.branchPicker)
	p.command("git.create-branch", "Create Branch…", p.createBranch)
	p.command("git.delete-branch", "Delete Branch…", p.deleteBranchPicker)
	p.command("git.file-history", "File History…", p.fileHistory)
	p.command("git.log", "Repository History…", p.repoHistory)
	p.h.AddCommand(plugin.Command{ID: "git.toggle-blame", Title: "Toggle Blame", Category: category, Checked: func() bool { return p.blameOn }, Enabled: p.gitTools, Run: p.toggleBlame})
	h.AddCommand(plugin.Command{ID: "git.blame-show-commit", Title: "Show This Commit", Category: category, Keywords: []string{"blame", "commit", "who changed", "patch"}, Scope: plugin.ScopeEditor, Enabled: p.gitTools, Run: p.showBlameCommit})
	p.command("git.fetch", "Fetch", p.fetch)
	p.command("git.pull", "Pull", p.pull)
	p.command("git.push", "Push", p.push)
	p.command("git.cancel", "Cancel Running Operation", p.cancel)
	p.editorCommand("git.conflict-resolve", "Resolve Conflict…", p.resolveAtCursor)
	p.editorCommand("git.conflict-current", "Accept Current Change", func() { p.acceptAtCursor(0) })
	p.editorCommand("git.conflict-incoming", "Accept Incoming Change", func() { p.acceptAtCursor(1) })
	p.editorCommand("git.conflict-both", "Accept Both Changes", func() { p.acceptAtCursor(2) })
	p.command("git.mark-resolved", "Mark Resolved", p.markResolved)
	h.AddCommand(plugin.Command{ID: "git.auto-commit-now", Title: "Commit Vault Now", Category: category, Keywords: []string{"backup", "back up now", "snapshot"}, Enabled: p.commitsVault, Run: p.autoCommitNow})
	h.AddCommand(plugin.Command{ID: "git.back-up-now", Title: "Back Up Now", Category: category, Keywords: []string{"backup", "save a version", "snapshot", "vault"}, Enabled: p.backsUpVault, Run: p.autoCommitNow})
	h.AddCommand(plugin.Command{ID: "git.copy-backup", Title: "Copy Backup to Another Place…", Category: category, Keywords: []string{"remote", "push", "copy", "sync", "backup"}, Enabled: p.canCopyElsewhere, Run: p.copyElsewhere})
	h.AddCommand(plugin.Command{ID: "git.setup-backup", Title: "Set Up Vault Backup…", Category: category, Keywords: []string{"back up"}, Enabled: p.canSetUpBackup, Run: p.setUpBackup})
	h.AddCommand(plugin.Command{ID: "git.turn-off-backup", Title: "Turn Off Vault Backup", Category: category, Keywords: []string{"backup", "stop", "disable", "auto-commit"}, Enabled: p.backingUp, Run: p.turnOffBackup})
}

func (p *Plugin) vaultIsRepo() bool { return p.vault != nil && p.vault.repo != nil }

func (p *Plugin) commitsVault() bool { return p.vaultIsRepo() && !p.backingUp() }

func (p *Plugin) backsUpVault() bool { return p.vaultIsRepo() && p.backingUp() }

func (p *Plugin) inRepo() bool { r := p.current(); return r != nil && r.repo != nil }

func (p *Plugin) notesOnly() bool {
	if !p.backingUp() || p.boolOption(optionShowTools, false) {
		return false
	}
	return p.vault == nil || p.vault.history != historyByPeople
}

func (p *Plugin) gitTools() bool { return p.inRepo() && !p.notesOnly() }

func (p *Plugin) registerPanel() {
	p.h.AddPanel(plugin.Panel{ID: panelID, Title: "Source Control", Icon: icons.GitBranch, Dock: plugin.DockLeft, Order: 15, Component: p.panel})
}

func (p *Plugin) registerMenu() {
	items := func(ids ...string) []plugin.MenuItem {
		out := make([]plugin.MenuItem, len(ids))
		for i, id := range ids {
			out[i] = plugin.MenuItem{Command: id, Visible: p.gitTools}
		}
		return out
	}
	p.h.AddMenuItems(menuGit, 10, items("git.show-scm", "git.refresh")...)
	p.h.AddMenuItems(menuGit, 20, items("git.commit", "git.commit-amend", "git.stage-all", "git.unstage-all", "git.discard-all")...)
	p.h.AddMenuItems(menuGit, 30, items("git.open-changes", "git.open-changes-tab", "git.open-staged", "git.next-change", "git.prev-change", "git.peek-change", "git.stage-change", "git.revert-change", "git.compare-branch")...)
	p.h.AddMenuItems(menuGit, 30, plugin.MenuItem{Command: "git.close-compare", Visible: func() bool { return p.comparing() && p.gitTools() }})
	p.h.AddMenuItems(menuGit, 40, items("git.branches", "git.create-branch", "git.delete-branch")...)
	p.h.AddMenuItems(menuGit, 50, items("git.file-history", "git.log", "git.toggle-blame", "git.blame-show-commit")...)
	p.h.AddMenuItems(menuGit, 60, items("git.fetch", "git.pull", "git.push", "git.cancel")...)
	p.h.AddMenuItems(menuGit, 70,
		plugin.MenuItem{Command: "git.back-up-now", Visible: p.backsUpVault},
		plugin.MenuItem{Command: "compare.previous", Visible: p.backingUp},
		plugin.MenuItem{Command: "git.setup-backup", Visible: p.canSetUpBackup},
		plugin.MenuItem{Command: "git.copy-backup", Visible: p.canCopyElsewhere},
		plugin.MenuItem{Command: "git.turn-off-backup", Visible: p.backingUp},
	)
}

func (p *Plugin) registerStatus() {
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".branch", Side: plugin.SideLeft, Priority: 88, Role: theme.StatusMuted, HasRole: true,
		Text: p.statusText, Compact: p.statusCompact, OnClick: p.showPanel,
	})
}

func (p *Plugin) statusText() string {
	r := p.current()
	if r == nil || r.repo == nil || p.notesOnly() {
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
	if r == nil || r.repo == nil || !r.loaded || r.repo.Bare() || p.notesOnly() {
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
	if hunks := p.freshHunks(ds); len(hunks) > 0 && p.gitTools() {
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
	if p.blameOn && p.gitTools() {
		line, r := ctx.Pos.Line, ds.repo
		out = append(out, plugin.ActionItem("Show This Commit", func() { p.blameCommitAt(r, ds, line) }))
	}
	if len(out) > 0 {
		out = append([]plugin.MenuItem{plugin.Separator()}, out...)
	}
	return out
}
