package git

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/history"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const (
	ID             = "git"
	panelID        = "git.panel"
	category       = "Git"
	backupCategory = "Backup"
	menuGit        = "Git"
	menuBackup     = "Backup"

	refreshDelay = 150 * time.Millisecond
	diffDelay    = 120 * time.Millisecond
	idleRefresh  = 3 * time.Second
	statTick     = 2 * time.Second
)

type Plugin struct {
	h           plugin.Host
	client      gitstate.Git
	repos       map[string]*repoState
	dirs        map[string]*repoState
	docs        map[int]*docState
	diffTabs    map[int]*diffTab
	revTabs     map[int]*revTab
	patches     map[int]*patchDoc
	vault       *repoState
	panel       *panel
	registered  bool
	noGitNoted  bool
	blameOn     bool
	ignoreSpace bool
	now         func() time.Time
	auto        autoCommit
	stopFetch   func()
}

func New(c gitstate.Git) *Plugin {
	return &Plugin{client: c, repos: map[string]*repoState{}, dirs: map[string]*repoState{}, docs: map[int]*docState{}, diffTabs: map[int]*diffTab{}, revTabs: map[int]*revTab{}, patches: map[int]*patchDoc{}, now: time.Now}
}

func (p *Plugin) Manifest() plugin.Manifest {
	return plugin.Manifest{ID: ID, Name: "Git", Description: "Source control: status, gutter changes, staging, commits, branches, history, blame and sync"}
}

func (p *Plugin) Activate(h plugin.Host) {
	p.h = h
	p.panel = newPanel(p)
	p.declareOptions()
	p.registerCommands()
	p.registerMerge()
	p.registerStatus()
	p.registerBackup()
	p.registerPatchDocs()
	p.registerVersions()
	p.registerReview()
	h.AddDecorator(p.decorate)
	h.AddDocumentListener(p.documentEvent)
	h.AddCursorListener(p.cursorMoved)
	h.AddHoverProvider(p.hover)
	h.AddClickHandler(p.click)
	h.AddContextMenu(plugin.ContextEditor, p.editorContextMenu)
	h.AddIdleListener(idleRefresh, p.refreshAll)
	h.AddVaultListener(p.refreshAll)
	h.AddFocusListener(p.focusChanged)
	h.AddGutterClickHandler(p.gutterClick)
	h.AddKeyInterceptor(lensKeyOrder, p.editorKey)
	h.AddTreeDecorator(p.treeBadges)
	h.AddQuitHook(p.quitting)
	h.AddDeactivateHook(p.deactivate)
	p.registerMenu()
	h.ShowMenuWhen(menuGit, func() bool { r := p.current(); return r != nil && r.repo != nil && !p.notesOnly() })
	h.ShowMenuWhen(menuBackup, func() bool { return p.vaultIsRepo() && p.notesOnly() })
	if root := h.VaultRoot(); root != "" {
		p.vault = p.discover(root)
	}
	p.startFetching()
}

func dotGitAbove(dir, ceilingEnv string) bool {
	ceilings := filepath.SplitList(ceilingEnv)
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		if isBareDir(dir) {
			return true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return false
		}
		for _, c := range ceilings {
			if c != "" && filepath.Clean(c) == parent {
				return false
			}
		}
		dir = parent
	}
}

func isBareDir(dir string) bool {
	for _, name := range []string{"HEAD", "objects", "refs"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return false
		}
	}
	return true
}

func (p *Plugin) discover(dir string) *repoState {
	dir = filepath.Clean(dir)
	if r, ok := p.dirs[dir]; ok {
		return r
	}
	p.dirs[dir] = nil
	if !dotGitAbove(dir, p.h.Getenv("GIT_CEILING_DIRECTORIES")) {
		return nil
	}
	if !p.client.Available() {
		p.noteNoGit()
		return nil
	}
	pending := &repoState{p: p, opening: true}
	p.dirs[dir] = pending
	sinceOf := p.sinceFor()
	plugin.Async(p.h, func() (openedRepo, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		repo, err := p.client.Open(ctx, dir)
		if err != nil {
			return openedRepo{}, err
		}
		found, _ := probeHistory(ctx, repo, sinceOf(repo.Root()))
		return openedRepo{repo: repo, history: found.history, starter: found.starter}, nil
	}, func(o openedRepo, err error) { p.opened(dir, pending, o, err) })
	return pending
}

type openedRepo struct {
	repo    gitstate.Repo
	history authorship
	starter bool
}

func (p *Plugin) opened(dir string, pending *repoState, o openedRepo, err error) {
	repo := o.repo
	pending.opening = false
	if err != nil {
		p.dirs[dir] = nil
		if !errors.Is(err, gitstate.ErrNotRepo) {
			pending.failed = friendlyOpenError(err)
			p.h.Logf("git: open %s: %v", dir, err)
		}
		if p.vault == pending {
			p.vault = nil
		}
		p.forgetDocsOf(pending)
		return
	}
	if existing, ok := p.repos[repo.Root()]; ok {
		p.dirs[dir] = existing
		if p.vault == pending {
			p.vault = existing
		}
		p.rebindDocs(pending, existing)
		existing.scheduleRefresh()
		return
	}
	pending.repo, pending.history, pending.starter = repo, o.history, o.starter
	p.repos[repo.Root()] = pending
	pending.refresh = p.h.Debounce(refreshDelay, pending.load)
	p.ensureRegistered()
	pending.watch()
	pending.load()
	p.attachOpenDocuments()
	if p.vault == pending {
		p.vaultOpened(pending)
	}
	p.prune()
}

func friendlyOpenError(err error) string {
	text := gitstate.Output(err)
	if strings.Contains(text, "dubious ownership") {
		return "git refuses this folder because another user owns it (safe.directory)."
	}
	return text
}

func (p *Plugin) noteNoGit() {
	if p.noGitNoted {
		return
	}
	p.noGitNoted = true
	p.later(func() { p.h.Toast(plugin.ToastInfo, "Git features are off: the git program was not found on PATH.") })
}

func (p *Plugin) prune() {
	used := map[*repoState]bool{p.vault: true}
	for _, ds := range p.docs {
		used[ds.repo] = true
	}
	for _, t := range p.diffTabs {
		used[t.tab.req.repo] = true
	}
	for _, t := range p.revTabs {
		used[t.tab.req.repo] = true
	}
	for root, r := range p.repos {
		if !used[r] && !r.busy() {
			r.close()
			delete(p.repos, root)
		}
	}
	for dir, r := range p.dirs {
		if r == nil || r.closed || (!r.opening && r.repo == nil && !used[r]) {
			delete(p.dirs, dir)
		}
	}
}

func (p *Plugin) deactivate() {
	plugin.RemoveVersionSource(p.h, ID)
	plugin.RemoveVersionSource(p.h, ID+".history")
	for _, r := range p.repos {
		r.close()
	}
	for _, r := range p.dirs {
		if r != nil {
			r.close()
		}
	}
	if p.auto.timer != nil {
		p.auto.timer()
	}
	if p.stopFetch != nil {
		p.stopFetch()
	}
	p.repos, p.dirs, p.vault = map[string]*repoState{}, map[string]*repoState{}, nil
	p.docs, p.diffTabs, p.revTabs, p.patches = map[int]*docState{}, map[int]*diffTab{}, map[int]*revTab{}, map[int]*patchDoc{}
}

func (p *Plugin) forgetDocsOf(r *repoState) {
	for id, d := range p.docs {
		if d.repo == r {
			delete(p.docs, id)
		}
	}
}

func (p *Plugin) rebindDocs(from, to *repoState) {
	for _, d := range p.docs {
		if d.repo == from {
			d.repo = to
			d.rel = ""
		}
	}
	p.attachOpenDocuments()
}

func (p *Plugin) ensureRegistered() {
	if p.registered || len(p.repos) == 0 || p.notesOnly() {
		return
	}
	p.registered = true
	p.registerPanel()
}

func (p *Plugin) focusChanged(focused bool) {
	if !focused {
		return
	}
	for _, r := range p.repos {
		r.scheduleRefresh()
	}
}

func (p *Plugin) current() *repoState {
	if d := p.h.ActiveDocument(); d != nil {
		if ds, ok := p.docs[d.ID()]; ok && ds.repo != nil && ds.repo.repo != nil {
			return ds.repo
		}
	}
	if p.vault != nil && p.vault.repo != nil {
		return p.vault
	}
	for _, r := range p.repos {
		return r
	}
	return nil
}

func (p *Plugin) refreshAll() {
	for _, r := range p.repos {
		r.checkStat()
	}
}

func (p *Plugin) requireRepo() (*repoState, bool) {
	r := p.current()
	if r == nil || r.repo == nil {
		switch {
		case !p.client.Available():
			p.h.Toast(plugin.ToastInfo, "git is not installed or not on PATH.")
		default:
			p.h.Toast(plugin.ToastInfo, "This folder is not a git repository.")
		}
		return nil, false
	}
	return r, true
}

func (p *Plugin) requireWorkTree() (*repoState, bool) {
	r, ok := p.requireRepo()
	if !ok {
		return nil, false
	}
	if r.repo.Bare() {
		p.h.Toast(plugin.ToastInfo, "This is a bare repository: it has no working tree to change.")
		return nil, false
	}
	return r, true
}

func (p *Plugin) worktree(repo gitstate.Repo, reason history.Reason) worktree {
	return worktree{repo: repo, fs: p.h.FS(), keep: p.h.KeepVersion, reason: reason}
}

func (p *Plugin) fail(r *repoState, op string, err error) {
	if err == nil {
		return
	}
	var unkept *unkeptError
	var unread *unreadError
	kind := gitstate.KindOf(err)
	switch {
	case errors.As(err, &unkept):
		p.h.Toast(plugin.ToastWarn, unkept.rel+" not updated: version not saved.")
		return
	case errors.As(err, &unread) && unread.restored:
		p.h.Toast(plugin.ToastError, "Your edits are back unmerged: git could not read "+unread.rel+".")
		return
	case errors.As(err, &unread):
		p.h.Toast(plugin.ToastError, "Nothing changed: git could not read "+unread.rel+".")
		return
	case errors.Is(err, ports.ErrChangedMeanwhile):
		p.h.Toast(plugin.ToastWarn, "Not written: a file changed meanwhile.")
		return
	case errors.Is(err, gitstate.ErrNoGit):
		p.h.Toast(plugin.ToastError, "git is not installed or not on PATH.")
		return
	case errors.Is(err, context.Canceled):
		p.h.Toast(plugin.ToastInfo, "Cancelled.")
		return
	case errors.Is(err, context.DeadlineExceeded):
		p.h.Toast(plugin.ToastError, "git "+op+" took too long and was stopped.")
		return
	}
	message := gitstate.Friendly(kind, op)
	if kind == gitstate.FailUnknown || kind == gitstate.FailHook {
		if detail := lastLine(gitstate.Output(err)); detail != "" {
			message += " " + detail
		}
	}
	p.h.Toast(plugin.ToastError, message)
	if kind == gitstate.FailIndexLocked && r != nil && r.repo != nil {
		p.offerUnlock(r)
	}
}

const staleLockAge = 3 * time.Minute

func (p *Plugin) offerUnlock(r *repoState) {
	repo := r.repo
	p.h.Go(func() any {
		_, stale := repo.StaleLock(staleLockAge)
		return stale
	}, func(v any) {
		if stale, _ := v.(bool); !stale {
			return
		}
		p.h.Confirm(plugin.ConfirmOptions{
			Title:   "Stale Git Lock",
			Message: "An old index.lock in " + filepath.Base(repo.Root()) + " is blocking git, and no git process is using it. Remove the lock?",
			Buttons: []plugin.Button{{Label: "Remove Lock", Danger: true}, {Label: "Keep", Default: true}},
			OnChoice: func(i int) {
				if i != 0 {
					return
				}
				if err := repo.RemoveStaleLock(staleLockAge); err != nil {
					p.h.Toast(plugin.ToastError, "Could not remove the lock: "+err.Error())
					return
				}
				p.h.Toast(plugin.ToastSuccess, "Removed the stale git lock.")
				r.scheduleRefresh()
			},
		})
	})
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(lines[i], "fatal: "), "error: ")); l != "" {
			return l
		}
	}
	return ""
}

func (p *Plugin) later(fn func()) { p.h.After(0, fn) }

func contextBackground() context.Context { return context.Background() }
