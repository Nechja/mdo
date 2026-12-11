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
	optionFetchMinutes   = "fetch_every_minutes"
	commitAllAsk         = "ask"
	commitAllAlways      = "commit all"
	commitAllNever       = "never"
	defaultAutoMinutes   = 10
)

var defaultAutoSkip = []string{"*.pdf"}

func (p *Plugin) declareOptions() {
	p.h.DeclareOptions(
		plugin.OptionSpec{Key: optionAutoCommit, Label: "Also back up with git", Kind: plugin.OptionBool, Default: false,
			Description: "MDO keeps earlier versions of every note either way. This also saves your changed notes and pictures in a git history every few minutes and when MDO quits, in the backed-up folders below. Backup: Set Up Backup… adds a folder; Backup: Turn Off Backup removes it."},
		plugin.OptionSpec{Key: optionBackupFolders, Label: "Backed-up folders", Kind: plugin.OptionList, Default: []string{},
			Description: "Only these folders are backed up and copied. Other folders and repositories you open are left alone."},
		plugin.OptionSpec{Key: optionPushAfter, Label: "Also copy each backup to another place", Kind: plugin.OptionBool, Default: false,
			Description: "After each backup, copy it to the place set with Backup: Copy Backup to Another Place… Never overwrites what is there."},
		plugin.OptionSpec{Key: optionAutoMinutes, Label: "Back up every (minutes)", Kind: plugin.OptionInt, Default: defaultAutoMinutes, Min: 0, Max: 1440,
			Description: "How long after the first save a backup is made. 0 backs up a few seconds after each save."},
		plugin.OptionSpec{Key: optionAutoSkip, Label: "Leave these new files out", Kind: plugin.OptionList, Default: defaultAutoSkip,
			Description: "New files matching these patterns are not backed up, e.g. *.pdf or drafts/. The exports folder, hidden folders and files that are not text or pictures always stay out."},
		plugin.OptionSpec{Key: optionShowTools, Label: "Show Git tools", Kind: plugin.OptionBool, Default: false, Hidden: p.toolsShownAnyway,
			Description: "Show branches, staging, the Git status and file badges in a notes folder MDO backs up too. Without it, such a folder only shows the Backup menu."},
		plugin.OptionSpec{Key: optionFetchMinutes, Label: "Check for teammates' changes every (minutes)", Kind: plugin.OptionInt, Default: 0, Min: 0, Max: 1440,
			Description: "In a repository with a remote, fetch in the background this often and show how many new commits wait with ↓ in the status bar. Nothing in your files changes until you pull. 0 never checks."},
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

func (p *Plugin) command(id, title string, keywords []string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: category, Keys: keys, Keywords: keywords, Enabled: p.gitTools, Run: run})
}

func (p *Plugin) editorCommand(id, title string, run func(), keys ...string) {
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: category, Keys: keys, Scope: plugin.ScopeEditor, Enabled: p.gitTools, Run: run})
}

func (p *Plugin) registerCommands() {
	h := p.h
	h.AddCommand(plugin.Command{
		ID: "git.show-scm", Title: "Show Source Control", Category: category, Keys: []string{"ctrl+shift+g", "ctrl+alt+g"},
		Keywords: []string{"status", "source control", "changes"},
		Checked:  func() bool { return p.registered && h.PanelVisible(panelID) },
		Enabled:  p.gitTools, Run: p.showPanel,
	})
	p.command("git.refresh", "Refresh", nil, p.refreshCommand)
	p.command("git.commit", "Commit…", []string{"check in", "save changes", "commit all"}, func() { p.commitCommand(false) })
	p.command("git.commit-amend", "Commit (Amend)…", []string{"amend", "squash", "fix last commit", "reword"}, func() { p.commitCommand(true) })
	p.command("git.stage-file", "Stage File", []string{"add", "stage"}, p.stageActive)
	p.command("git.unstage-file", "Unstage File", nil, p.unstageActive)
	p.command("git.discard-file", "Discard Changes in File…", nil, p.discardActive)
	p.command("git.stage-all", "Stage All Changes", []string{"add all", "stage"}, p.stageAll)
	p.command("git.unstage-all", "Unstage All Changes", nil, p.unstageAll)
	p.command("git.discard-all", "Discard All Changes…", nil, p.discardAll)
	p.editorCommand("git.next-change", "Next Change", func() { p.jumpChange(true) }, "alt+f5")
	p.editorCommand("git.prev-change", "Previous Change", func() { p.jumpChange(false) }, "alt+shift+f5")
	h.AddCommand(plugin.Command{ID: "git.peek-change", Title: "Peek Change", Category: category, Keys: []string{"alt+f3"}, Keywords: []string{"diff", "changes", "compare"}, Scope: plugin.ScopeEditor, Enabled: p.gitTools, Run: p.peekChange})
	p.editorCommand("git.revert-change", "Revert Change", p.revertChangeAtCursor)
	p.editorCommand("git.stage-change", "Stage Change", p.stageChangeAtCursor, "alt+shift+s")
	h.AddCommand(plugin.Command{ID: "git.open-changes", Title: "Open Changes", Category: category, Keywords: []string{"diff", "compare"}, Enabled: p.gitTools, Run: func() { p.openActiveDiff(false) }})
	h.AddCommand(plugin.Command{ID: "git.compare-branch", Title: "Compare with Branch…", Category: category, Keywords: []string{"review", "compare", "diff", "branch", "pr", "changes"}, Enabled: p.gitTools, Run: p.compareCommand})
	h.AddCommand(plugin.Command{ID: "git.close-compare", Title: "Close Branch Comparison", Category: category, Keywords: []string{"compare", "review"}, Enabled: p.comparing, Run: p.closeCompare})
	h.AddCommand(plugin.Command{ID: "git.open-changes-tab", Title: "Open Changes in Tab", Category: category, Enabled: p.gitTools, Run: p.openActiveDiffTab})
	p.command("git.open-staged", "Open Staged Changes", nil, func() { p.openActiveDiff(true) })
	p.command("git.open-head", "Open File at HEAD", nil, p.openActiveAtHead)
	p.command("git.branches", "Switch Branch…", []string{"branch", "checkout", "switch"}, p.branchPicker)
	p.command("git.create-branch", "Create Branch…", nil, p.createBranch)
	p.command("git.delete-branch", "Delete Branch…", nil, p.deleteBranchPicker)
	p.command("git.file-history", "File History…", []string{"log", "commits", "history"}, p.fileHistory)
	p.command("git.log", "Repository History…", []string{"log", "commits", "history"}, p.repoHistory)
	p.command("git.changes-since", "Changes Since…", []string{"what changed", "changes this week", "recent changes", "activity", "since", "last week", "today"}, p.changesSince)
	p.command("git.stash", "Stash Changes…", []string{"stash", "shelve", "wip", "set aside", "put away"}, p.stashChanges)
	p.command("git.apply-stash", "Apply Stash…", []string{"stash pop", "pop", "unstash", "unshelve", "restore stash"}, p.applyStash)
	p.h.AddCommand(plugin.Command{ID: "git.toggle-blame", Title: "Toggle Blame", Category: category, Checked: func() bool { return p.blameOn }, Enabled: p.gitTools, Run: p.toggleBlame})
	h.AddCommand(plugin.Command{ID: "git.blame-show-commit", Title: "Show This Commit", Category: category, Keywords: []string{"blame", "commit", "who changed", "patch"}, Scope: plugin.ScopeEditor, Enabled: p.gitTools, Run: p.showBlameCommit})
	p.command("git.fetch", "Fetch", []string{"check for updates", "check remote"}, p.fetch)
	p.command("git.pull", "Pull", []string{"sync", "get latest", "latest", "update", "download", "pull changes"}, p.pull)
	p.command("git.push", "Push", []string{"sync", "publish", "upload", "share", "send"}, p.push)
	h.AddCommand(plugin.Command{ID: "git.sync", Title: "Sync", Category: category, Keywords: []string{"pull", "push", "get latest", "update", "upload", "download", "share", "publish", "send"}, Enabled: p.gitTools, Run: p.sync})
	p.command("git.cancel", "Cancel Running Operation", nil, p.cancel)
	h.AddCommand(plugin.Command{ID: "git.conflict-resolve", Title: "Resolve Conflict…", Category: category, Keywords: []string{"conflict", "merge"}, Scope: plugin.ScopeEditor, Enabled: p.activeConflicted, Run: p.resolveAtCursor})
	p.conflictCommand("git.conflict-current", "Keep Yours", sideYours, "accept current change", "ours", "mine")
	p.conflictCommand("git.conflict-incoming", "Use Theirs", sideTheirs, "accept incoming change", "theirs")
	p.conflictCommand("git.conflict-both", "Keep Both", sideBoth, "accept both changes")
	h.AddCommand(plugin.Command{ID: "git.conflict-compare", Title: "Compare Yours and Theirs", Category: category, Keywords: []string{"conflict", "diff", "merge", "side by side"}, Scope: plugin.ScopeEditor, Enabled: p.activeConflicted, Run: p.compareConflictAtCursor})
	h.AddCommand(plugin.Command{ID: "git.mark-resolved", Title: "Mark Resolved", Category: category, Keywords: []string{"conflict", "resolved"}, Enabled: p.activeUnmerged, Run: p.markResolved})
	p.registerConflictFile()
	h.AddCommand(plugin.Command{ID: "git.back-up-now", Title: "Back Up Now", Category: backupCategory, Keywords: []string{"backup", "save a version", "snapshot"}, Enabled: p.backsUpVault, Run: p.autoCommitNow})
	h.AddCommand(plugin.Command{ID: "git.copy-backup", Title: "Copy Backup to Another Place…", Category: backupCategory, Keywords: []string{"remote", "push", "copy", "sync", "github", "gitlab", "upload", "publish", "off-site"}, Enabled: p.canCopyElsewhere, Run: p.copyElsewhere})
	h.AddCommand(plugin.Command{ID: "git.setup-backup", Title: "Set Up Backup…", Category: backupCategory, Keywords: setUpBackupKeywords, Enabled: p.canSetUpBackup, Run: p.setUpBackup})
	h.AddCommand(plugin.Command{ID: "git.turn-off-backup", Title: "Turn Off Backup", Category: backupCategory, Keywords: []string{"stop", "disable", "auto-commit"}, Enabled: p.backupListed, Run: p.turnOffBackup})
}

func (p *Plugin) vaultIsRepo() bool { return p.vault != nil && p.vault.repo != nil }

func (p *Plugin) backsUpVault() bool { return p.vaultIsRepo() && p.backingUp() }

func (p *Plugin) inRepo() bool { r := p.current(); return r != nil && r.repo != nil }

func (p *Plugin) notesOnly() bool {
	return !p.boolOption(optionShowTools, false) && p.backupOnly()
}

func (p *Plugin) toolsShownAnyway() bool {
	return !p.vaultIsRepo() || !p.backupOnly()
}

func (p *Plugin) backupOnly() bool {
	if p.backingUp() {
		return p.vault == nil || p.vault.history != historyByPeople
	}
	h := p.vaultHistory()
	return p.vaultIsRepo() && (h == historyByMDO || h == historyUnknown)
}

func (p *Plugin) vaultHistory() authorship {
	if !p.vaultIsRepo() {
		return historyUnknown
	}
	return p.vault.history
}

func (p *Plugin) gitTools() bool { return p.inRepo() && !p.notesOnly() }

func (p *Plugin) registerPanel() {
	p.h.AddPanel(plugin.Panel{ID: panelID, Title: "Source Control", Icon: icons.GitBranch, Dock: plugin.DockLeft, Order: 15, Component: p.panel})
}

func (p *Plugin) registerMenu() {
	backup := []plugin.MenuItem{
		{Command: "git.back-up-now", Visible: p.backsUpVault},
		{Command: "compare.previous", Visible: p.backingUp},
		{Command: "git.setup-backup", Visible: p.canSetUpBackup},
		{Command: "git.copy-backup", Visible: p.canCopyElsewhere},
		{Command: "git.turn-off-backup", Visible: p.backupListed},
	}
	p.h.AddMenuItems(menuBackup, 10, backup...)
	items := func(ids ...string) []plugin.MenuItem {
		out := make([]plugin.MenuItem, len(ids))
		for i, id := range ids {
			out[i] = plugin.MenuItem{Command: id, Visible: p.gitTools}
		}
		return out
	}
	submenu := func(title string, visible func() bool, children ...plugin.MenuItem) plugin.MenuItem {
		item := plugin.Submenu(title, children...)
		item.Visible = visible
		return item
	}
	anyVisible := func(children []plugin.MenuItem) func() bool {
		return func() bool {
			for _, c := range children {
				if c.Visible == nil || c.Visible() {
					return true
				}
			}
			return false
		}
	}
	p.h.AddMenuItems(menuGit, 10, items("git.show-scm", "git.refresh")...)
	p.h.AddMenuItems(menuGit, 20, items("git.commit", "git.commit-amend", "git.stage-all", "git.unstage-all", "git.discard-all")...)
	p.h.AddMenuItems(menuGit, 40,
		submenu("Changes", p.gitTools, items("git.open-changes", "git.open-changes-tab", "git.open-staged", "git.next-change", "git.prev-change", "git.peek-change", "git.stage-change", "git.revert-change", "git.compare-branch")...),
		submenu("Branches", p.gitTools, items("git.branches", "git.create-branch", "git.delete-branch", "git.merge-branch")...),
		submenu("History", p.gitTools, items("git.file-history", "git.log", "git.changes-since", "git.toggle-blame", "git.blame-show-commit")...),
		submenu("Stash", p.gitTools, items("git.stash", "git.apply-stash")...),
		plugin.MenuItem{Command: "git.close-compare", Visible: func() bool { return p.comparing() && p.gitTools() }},
	)
	p.h.AddMenuItems(menuGit, 60, items("git.sync", "git.pull", "git.push", "git.fetch", "git.cancel")...)
	p.h.AddMenuItems(menuGit, 70, submenu("Backup", anyVisible(backup), backup...))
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
	switch {
	case r.operation.Active():
		text = p.progress(r)
	case b.Detached:
		text = "(detached " + text + ")"
	}
	text = ic.Glyph(icons.GitBranch) + " " + text
	if r.op != "" {
		text += " " + ic.Glyph(icons.Clock) + " " + r.op
	}
	if r.operation.Active() {
		if c := conflictsLeft(r); c > 0 {
			text += " · " + plural(c, "conflict")
		}
		return text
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
	if c := conflictsLeft(r); c > 0 {
		text += " " + plural(c, "conflict")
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
			plugin.ActionItem("Keep Yours", func() { p.acceptSide(doc, line, sideYours) }),
			plugin.ActionItem("Use Theirs", func() { p.acceptSide(doc, line, sideTheirs) }),
			plugin.ActionItem("Keep Both", func() { p.acceptSide(doc, line, sideBoth) }),
			plugin.ActionItem("Compare Yours and Theirs", func() { p.compareConflict(doc, line) }),
			plugin.ActionItem("Keep Yours for Whole File", func() { p.acceptFile(doc, sideYours) }),
			plugin.ActionItem("Use Theirs for Whole File", func() { p.acceptFile(doc, sideTheirs) }),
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
