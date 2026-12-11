package git

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/ignore"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const (
	backupRemote  = "origin"
	backupMessage = gitstate.BackupStart
	backupName    = gitstate.BackupName
	backupEmail   = gitstate.BackupEmail
	stageChunk    = 200
)

var noteExts = map[string]bool{
	".md": true, ".markdown": true, ".mdown": true, ".mkd": true, ".mkdn": true, ".mdwn": true, ".mdtxt": true, ".mdtext": true,
}

var pictureExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".bmp": true, ".avif": true,
}

var setUpBackupKeywords = []string{"back up", "backup", "git", "github", "version control", "cloud", "nube", "respaldo", "respaldar", "copia de seguridad", "sicherung", "datensicherung", "sauvegarde", "sauvegarder"}

var backupIgnore = []string{
	".*",
	"!.gitignore",
	"mdo.log",
	"session.toml",
	"session.toml.bak",
	"*.lock",
	"Thumbs.db",
	"desktop.ini",
}

func (p *Plugin) registerBackup() {
	p.h.AddStatusSegment(plugin.StatusSegment{
		ID: ID + ".backup", Side: plugin.SideLeft, Priority: 72, Role: theme.StatusMuted, HasRole: true,
		Text: p.backupText, OnClick: p.autoCommitNow,
	})
	p.migrateBackup()
	p.registerCopyFolder()
	p.auto.on = p.boolOption(optionAutoCommit, false)
	p.h.AddSettingsListener(func(settings.Settings) {
		p.autoCommitToggled()
		p.ensureRegistered()
	})
}

func (p *Plugin) backupText() string {
	if p.auto.last.IsZero() || !p.backingUp() || p.vault == nil || p.vault.repo == nil {
		return ""
	}
	now, when := p.now(), p.auto.last.Local()
	stamp := when.Format("15:04")
	if y, m, d := now.Date(); when.Year() != y || when.Month() != m || when.Day() != d {
		stamp = when.Format("Jan 2 15:04")
	}
	if p.notesOnly() {
		return "Backed up " + stamp
	}
	return p.h.Icons().Glyph(icons.Clock) + " last backup " + stamp
}

type authorship = gitstate.Authorship

const (
	historyUnknown  = gitstate.HistoryUnknown
	historyEmpty    = gitstate.HistoryEmpty
	historyByMDO    = gitstate.HistoryByMDO
	historyByPeople = gitstate.HistoryByPeople
)

const historyUnread = "Couldn't check this folder's history; not backed up."

func (p *Plugin) loadLastBackup(r *repoState) {
	repo := r.repo
	since := p.sinceFor()(repo.Root())
	plugin.Async(p.h, func() (historyProbe, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return probeHistory(ctx, repo, since)
	}, func(found historyProbe, err error) {
		commits := found.recent
		r.history, r.starter = found.history, found.starter
		if err == nil && since.Legacy && found.history != historyByPeople && len(commits) > 0 {
			p.recordBackup(repo.Root(), commits[0].Hash)
		}
		p.ensureRegistered()
		if r == p.vault {
			p.offerMigration(r)
			p.warnPaused()
		}
		if err == nil && len(commits) > 0 && p.backingUp() && commits[0].When.After(p.auto.last) {
			p.auto.last = commits[0].When
		}
		p.h.Redraw()
	})
}

type historyProbe struct {
	recent  []gitstate.Commit
	history authorship
	starter bool
}

func probeHistory(ctx context.Context, repo gitstate.Repo, since gitstate.Since) (historyProbe, error) {
	h, err := gitstate.ReadHistory(ctx, repo, since)
	if err != nil {
		return historyProbe{history: historyUnknown}, err
	}
	_, starter := gitstate.StarterCommit(ctx, repo, h)
	return historyProbe{recent: h.Recent, history: h.Authorship, starter: starter && h.Authorship == historyByPeople}, nil
}

func readHistory(ctx context.Context, repo gitstate.Repo, since gitstate.Since) ([]gitstate.Commit, authorship, error) {
	h, err := gitstate.ReadHistory(ctx, repo, since)
	if err != nil {
		return nil, historyUnknown, err
	}
	return h.Recent, h.Authorship, nil
}

func (p *Plugin) ledger() gitstate.Backups {
	dir := p.h.StateDir()
	if dir == "" {
		return gitstate.Backups{}
	}
	data, err := p.h.FS().ReadFile(path.Join(dir, gitstate.BackupsFile))
	if err != nil {
		return gitstate.Backups{}
	}
	return gitstate.ParseBackups(string(data))
}

func (p *Plugin) recordBackup(root, start string) {
	dir := p.h.StateDir()
	if dir == "" || root == "" || start == "" {
		return
	}
	if err := p.h.FS().MkdirAll(dir); err != nil {
		p.h.Logf("git: record backup start: %v", err)
		return
	}
	if err := p.h.FS().WriteFile(path.Join(dir, gitstate.BackupsFile), []byte(p.ledger().With(root, start).String())); err != nil {
		p.h.Logf("git: record backup start: %v", err)
	}
}

func (p *Plugin) sinceFor() func(root string) gitstate.Since {
	ledger := p.ledger()
	var folders []string
	for _, folder := range p.backupFolders() {
		folders = append(folders, p.expandHome(folder))
	}
	return func(root string) gitstate.Since {
		if start, ok := ledger.Start(root); ok {
			return gitstate.Since{Start: start}
		}
		for _, folder := range folders {
			if _, ok := below(root, folder); ok {
				return gitstate.Since{Legacy: true}
			}
		}
		return gitstate.Since{}
	}
}

func (p *Plugin) backupFolders() []string {
	return p.h.Options().Strings(optionBackupFolders, nil)
}

func (p *Plugin) backingUp() bool {
	return p.backupListed() && !p.peoplesHistory()
}

func (p *Plugin) backupListed() bool {
	return p.boolOption(optionAutoCommit, false) && p.listed(p.h.VaultRoot())
}

func (p *Plugin) peoplesHistory() bool {
	return p.vault != nil && p.vault.repo != nil && p.vault.history == historyByPeople
}

const pausedWarning = "Backup is paused here: this folder has commits by people. MDO leaves its history alone; Backup: Turn Off Backup removes it from the list."

func (p *Plugin) warnPaused() {
	if p.auto.pausedWarned || !p.backupListed() || !p.peoplesHistory() {
		return
	}
	p.auto.pausedWarned = true
	p.later(func() { p.h.Toast(plugin.ToastWarn, pausedWarning) })
}

func (p *Plugin) listed(root string) bool {
	if root == "" {
		return false
	}
	for _, folder := range p.backupFolders() {
		if samePath(p.expandHome(folder), root) {
			return true
		}
	}
	return false
}

func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	if a == b {
		return true
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	return errA == nil && errB == nil && ra == rb
}

func (p *Plugin) expandHome(dir string) string {
	if dir == "~" || strings.HasPrefix(dir, "~/") {
		if home := p.home(); home != "" {
			return filepath.Join(home, strings.TrimPrefix(dir, "~"))
		}
	}
	return dir
}

func (p *Plugin) home() string {
	if home := p.h.Getenv("HOME"); home != "" {
		return home
	}
	return p.h.Getenv("USERPROFILE")
}

func (p *Plugin) shortPath(dir string) string {
	home := p.home()
	if home == "" {
		return dir
	}
	if rel, ok := below(filepath.Clean(home), dir); ok {
		if rel == "" {
			return "~"
		}
		return "~/" + rel
	}
	return dir
}

func below(dir, target string) (string, bool) {
	rel, err := filepath.Rel(dir, filepath.Clean(target))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false
	}
	if rel == "." {
		return "", true
	}
	return filepath.ToSlash(rel), true
}

func (p *Plugin) homeLike(root string) bool { return settings.HomeLike(root, p.h.Getenv) }

func (p *Plugin) refuseHome(root string) bool {
	if p.homeLike(root) {
		p.h.Toast(plugin.ToastWarn, "Pick a notes folder, not your whole home folder. "+p.shortPath(root)+" holds settings and keys that must not be backed up: open the folder that has your notes and set up backup there.")
		return true
	}
	if r := p.vault; r != nil && r.repo != nil && p.homeLike(r.repo.Root()) {
		p.h.Toast(plugin.ToastWarn, "Pick a notes folder, not your whole home folder. "+p.shortPath(root)+" sits inside a git repository that covers "+p.shortPath(r.repo.Root())+", so backing it up could take your settings and keys too.")
		return true
	}
	return false
}

func (p *Plugin) migrateBackup() {
	if !p.boolOption(optionAutoCommit, false) || p.boolOption(optionBackupMigrated, false) {
		return
	}
	_ = p.h.SetOption(optionBackupMigrated, true)
	if _, set := p.h.Options().Value(optionBackupFolders); set {
		return
	}
	if root := p.expandHome(p.h.Settings().Vault.Root); root != "" && filepath.IsAbs(root) {
		_ = p.h.SetOption(optionBackupFolders, []string{filepath.Clean(root)})
	}
}

func (p *Plugin) offerMigration(r *repoState) {
	if p.auto.migrationOffered || !p.boolOption(optionAutoCommit, false) || len(p.backupFolders()) > 0 || r.repo.Bare() || r.history == historyByPeople || !plugin.FolderWritable(p.h) {
		return
	}
	p.auto.migrationOffered = true
	p.later(func() {
		p.h.ToastWithAction(plugin.ToastInfo, "Git backup only runs in folders you set up, so this folder is not backed up with git.",
			plugin.ToastAction{Label: "Back Up This Folder", Run: p.setUpBackup})
	})
}

func (p *Plugin) autoCommitToggled() {
	on := p.boolOption(optionAutoCommit, false)
	turnedOn := on && !p.auto.on
	p.auto.on = on
	if turnedOn && !p.listed(p.h.VaultRoot()) && p.canSetUpBackup() {
		p.offerSetUp("MDO already keeps earlier versions of every note. To also back up this folder with git, set it up for backup.")
	}
}

func (p *Plugin) canSetUpBackup() bool {
	root := p.h.VaultRoot()
	if root == "" || !p.client.Available() || p.backingUp() || !plugin.FolderWritable(p.h) {
		return false
	}
	if r := p.vault; r != nil && (r.opening || r.repo != nil && (r.repo.Bare() || r.history == historyByPeople && !r.starter)) {
		return false
	}
	return true
}

func (p *Plugin) offerSetUp(text string) {
	if !p.canSetUpBackup() {
		p.h.Toast(plugin.ToastInfo, text)
		return
	}
	p.h.ToastWithAction(plugin.ToastInfo, text, plugin.ToastAction{Label: "Set Up Backup", Run: p.setUpBackup})
}

type backupFilter struct {
	skip    *ignore.Matcher
	private []string
	text    func(rel string) bool
}

var internalFiles = ignore.Globs(backupIgnore)

const (
	textSniff   = 8000
	textMaxSize = 5 << 20
)

func textFiles(root string, fsys interface {
	Stat(string) (fs.FileInfo, error)
	ReadFile(string) ([]byte, error)
}) func(rel string) bool {
	return func(rel string) bool {
		full := filepath.Join(root, filepath.FromSlash(rel))
		info, err := fsys.Stat(full)
		if err != nil || !info.Mode().IsRegular() || info.Size() > textMaxSize {
			return false
		}
		data, err := fsys.ReadFile(full)
		if err != nil {
			return false
		}
		return looksLikeText(data)
	}
}

func looksLikeText(data []byte) bool {
	return !bytes.Contains(data[:min(len(data), textSniff)], []byte{0})
}

func (p *Plugin) backupFilter() backupFilter {
	var skip []string
	for _, pattern := range p.autoSkip() {
		skip = append(skip, strings.ToLower(pattern))
	}
	root := filepath.Clean(p.h.VaultRoot())
	f := backupFilter{skip: ignore.Globs(skip), text: textFiles(root, p.h.FS())}
	for _, dir := range []string{p.h.StateDir(), filepath.Dir(filepath.FromSlash(p.h.SettingsPath()))} {
		if dir == "" || dir == "." {
			continue
		}
		if rel, ok := below(root, dir); ok && rel != "" {
			f.private = append(f.private, rel)
		}
	}
	return f
}

func (f backupFilter) leftOut(rel string, isDir bool) bool {
	for _, segment := range strings.Split(rel, "/") {
		if strings.HasPrefix(segment, ".") {
			return true
		}
	}
	for _, dir := range f.private {
		if rel == dir || strings.HasPrefix(rel, dir+"/") {
			return true
		}
	}
	return f.skip.Covers(strings.ToLower(rel), isDir)
}

type fileKind int

const (
	kindNone fileKind = iota
	kindNote
	kindPicture
	kindText
)

func (f backupFilter) kind(rel string) fileKind {
	if f.leftOut(rel, false) || internalFiles.Covers(rel, false) {
		return kindNone
	}
	ext := strings.ToLower(path.Ext(rel))
	switch {
	case noteExts[ext]:
		return kindNote
	case pictureExts[ext]:
		return kindPicture
	case f.text != nil && f.text(rel):
		return kindText
	}
	return kindNone
}

func (f backupFilter) keeps(rel string) bool { return f.kind(rel) != kindNone }

func (f backupFilter) unseen(rel string) bool {
	return internalFiles.Covers(rel, false) || backupFilter{private: f.private}.leftOut(rel, false)
}

type backupCount struct {
	notes, pictures int
	texts           int
	left            []string
	remotes         int
	history         authorship
	unread          bool
	starter         *gitstate.Commit
	branch          string
	repoRoot        string
}

func countBackup(root string, f backupFilter) backupCount {
	var c backupCount
	_ = filepath.WalkDir(root, func(full string, d fs.DirEntry, err error) error {
		rel, ok := below(root, full)
		if !ok || rel == "" {
			return nil
		}
		if d == nil {
			return nil
		}
		if d.IsDir() {
			if err != nil || f.leftOut(rel, true) {
				return filepath.SkipDir
			}
			return nil
		}
		switch f.kind(rel) {
		case kindNote:
			c.notes++
		case kindPicture:
			c.pictures++
		case kindText:
			c.texts++
		default:
			if !f.unseen(rel) {
				c.left = append(c.left, rel)
			}
		}
		return nil
	})
	return c
}

func (p *Plugin) setUpBackup() {
	root := filepath.Clean(p.h.VaultRoot())
	if p.h.VaultRoot() == "" {
		p.h.Toast(plugin.ToastInfo, "Open a notes folder first.")
		return
	}
	if p.refuseHome(root) {
		return
	}
	if !p.canSetUpBackup() {
		switch {
		case p.backingUp():
			p.h.Toast(plugin.ToastInfo, "This folder is already backed up.")
		case !plugin.FolderWritable(p.h):
			p.h.Toast(plugin.ToastWarn, cannotWrite)
		default:
			p.h.Toast(plugin.ToastInfo, "Backup needs git, and git is not available here.")
		}
		return
	}
	var repo gitstate.Repo
	if p.vault != nil && p.vault.repo != nil {
		repo = p.vault.repo
	}
	filter := p.backupFilter()
	plugin.Async(p.h, func() (backupCount, error) {
		c := countBackup(root, filter)
		if repo != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			c.remotes = len(repo.Remotes(ctx))
			h, err := gitstate.ReadHistory(ctx, repo, gitstate.Since{})
			c.history, c.unread = h.Authorship, err != nil
			if starter, ok := gitstate.StarterCommit(ctx, repo, h); ok && h.Authorship == historyByPeople {
				c.starter = &starter
			}
			c.repoRoot = repo.Root()
			if s, err := repo.Status(ctx); err == nil {
				c.branch = s.Branch.Name()
			}
		}
		return c, nil
	}, func(c backupCount, _ error) {
		switch {
		case c.unread:
			p.h.Toast(plugin.ToastWarn, historyUnread)
		case c.starter != nil:
			p.confirmBackup(root, true, c)
		case c.history == historyByPeople:
			p.refuseCodeRepo(root, c)
		default:
			p.confirmBackup(root, repo != nil, c)
		}
	})
}

func (p *Plugin) refuseCodeRepo(root string, c backupCount) {
	if p.vault != nil && p.vault.repo != nil && p.vault.repo.Root() == c.repoRoot {
		p.vault.history = historyByPeople
	}
	p.h.Toast(plugin.ToastWarn, codeRepoReason(!samePath(root, c.repoRoot), filepath.Base(c.repoRoot), c.branch))
}

func codeRepoReason(nested bool, repoName, branch string) string {
	on := "its current branch"
	if branch != "" {
		on = "its branch " + branch
	}
	where := "This folder is a code repository"
	if nested {
		where = "This folder is inside the code repository " + repoName
	}
	return where + " with commits by people. Backup would add its commits onto " + on + ", so it stays off here. Keep the notes you want backed up in a folder of their own."
}

func (p *Plugin) confirmBackup(root string, existing bool, c backupCount) {
	where := p.shortPath(root)
	what := plural(c.notes, "note") + ", " + plural(c.pictures, "picture")
	if c.texts > 0 {
		what += ", " + plural(c.texts, "other text file")
	}
	message := what + " in " + where + " will be backed up." + leftOutNames(c.left) + " Hidden folders and exports stay out."
	if c.notes == 0 && c.pictures == 0 && c.texts == 0 {
		message = "There are no notes in " + where + " yet. Back up the notes you write here?"
	}
	accepted := ""
	if c.starter != nil {
		accepted = c.starter.Hash
		message = "This repository has 1 commit by you (" + c.starter.Subject + "). Back up into it? " + message
	} else if existing {
		message += " This folder already uses git, so MDO will add its backups there."
		if c.remotes > 0 && p.boolOption(optionPushAfter, false) {
			message += " Each backup is also copied to the other place set for it."
		}
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Set Up Backup", Message: message,
		Buttons: []plugin.Button{{Label: "Back Up", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i == 0 {
				p.initVault(accepted)
			}
		},
	})
}

const namedLeftOut = 4

func leftOutNames(left []string) string {
	if len(left) == 0 {
		return ""
	}
	names := left[:min(len(left), namedLeftOut)]
	text := " Left out: " + strings.Join(names, ", ")
	if more := len(left) - len(names); more > 0 {
		text += " and " + itoa(more) + " more"
	}
	return text + "."
}

type backupResult struct {
	committed bool
	start     string
	refused   *backupCount
	repo      gitstate.Repo
}

func (p *Plugin) adopt(dir string, repo gitstate.Repo) *repoState {
	pending := &repoState{p: p, opening: true}
	p.dirs[dir] = pending
	p.vault = pending
	p.opened(dir, pending, openedRepo{repo: repo, history: historyByMDO}, nil)
	return p.dirs[dir]
}

func (p *Plugin) initVault(accepted string) {
	root := filepath.Clean(p.h.VaultRoot())
	if p.refuseHome(root) {
		return
	}
	var existing gitstate.Repo
	if p.vault != nil && p.vault.repo != nil {
		existing = p.vault.repo
	}
	p.saveAll()
	client, filter, fsys := p.client, p.backupFilter(), p.h.FS()
	exports := p.h.Settings().Notes.ExportsDir()
	ignoreFile := func(rel string) error { return writeBackupIgnore(fsys.ReadFile, fsys.WriteFile, rel, exports) }
	done := p.h.Busy("Setting up backup…")
	plugin.Async(p.h, func() (backupResult, error) {
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		repo := existing
		if repo == nil {
			var err error
			if repo, err = client.Init(ctx, root); err != nil {
				return backupResult{}, err
			}
		}
		res, err := startBackup(ctx, repo, root, filter, ignoreFile, gitstate.Since{}, accepted)
		res.repo = repo
		return res, err
	}, func(res backupResult, err error) {
		done()
		if res.refused != nil {
			p.refuseCodeRepo(root, *res.refused)
			return
		}
		if errors.Is(err, gitstate.ErrHistoryUnread) {
			p.h.Toast(plugin.ToastWarn, historyUnread)
			delete(p.dirs, root)
			p.vault = p.discover(root)
			return
		}
		if err != nil {
			p.failSetUp(err)
			delete(p.dirs, root)
			p.vault = p.discover(root)
			return
		}
		p.recordBackup(res.repo.Root(), res.start)
		p.vault = p.adopt(root, res.repo)
		if p.vault != nil {
			p.vault.history, p.vault.starter = historyByMDO, false
		}
		p.addBackupFolder(root)
		_ = p.h.SetOption(optionAutoCommit, true)
		p.auto.on = true
		if res.committed {
			p.auto.last = p.now()
		}
		if p.canCopyElsewhere() {
			p.h.ToastWithAction(plugin.ToastSuccess, "Backup is set up: MDO saves the history of your notes inside this folder every few minutes.",
				plugin.ToastAction{Label: "Copy to Another Place…", Run: p.copyElsewhere})
			return
		}
		p.h.Toast(plugin.ToastSuccess, "Backup is set up: MDO saves the history of your notes inside this folder every few minutes.")
	})
}

func (p *Plugin) addBackupFolder(root string) {
	folders := []string{}
	for _, folder := range p.backupFolders() {
		if !samePath(p.expandHome(folder), root) {
			folders = append(folders, folder)
		}
	}
	_ = p.h.SetOption(optionBackupFolders, append(folders, root))
}

const (
	copyElsewhereLabel   = "Copy each backup to another place, such as a private repository you made:"
	copyElsewhereExample = "e.g. https://github.com/you/notes.git"
)

func (p *Plugin) canCopyElsewhere() bool {
	return p.backsUpVault() && !p.boolOption(optionPushAfter, false)
}

func (p *Plugin) copyElsewhere() {
	if !p.canCopyElsewhere() {
		p.h.Toast(plugin.ToastInfo, "This folder is not backed up, or it is already copied to another place.")
		return
	}
	p.h.Prompt(plugin.PromptOptions{
		Title: "Copy Backup to Another Place", Label: copyElsewhereLabel, Placeholder: copyElsewhereExample,
		OnAccept: func(url string) {
			if url = strings.TrimSpace(url); url != "" {
				p.startCopying(url)
			}
		},
	})
}

const cannotWrite = "Backup cannot be set up here: MDO cannot write to this folder."

func (p *Plugin) failSetUp(err error) {
	said := strings.ToLower(gitstate.Output(err) + " " + err.Error())
	if errors.Is(err, fs.ErrPermission) || strings.Contains(said, "permission denied") || strings.Contains(said, "read-only file system") {
		p.h.Toast(plugin.ToastWarn, cannotWrite)
		return
	}
	p.fail(nil, "init", err)
}

func (p *Plugin) turnOffBackup() {
	root := p.h.VaultRoot()
	if !p.listed(root) {
		p.h.Toast(plugin.ToastInfo, "This folder is not backed up.")
		return
	}
	var folders []string
	for _, folder := range p.backupFolders() {
		if !samePath(p.expandHome(folder), root) {
			folders = append(folders, folder)
		}
	}
	if folders == nil {
		folders = []string{}
	}
	_ = p.h.SetOption(optionBackupFolders, folders)
	if len(folders) == 0 {
		_ = p.h.SetOption(optionAutoCommit, false)
		p.auto.on = false
	}
	if p.auto.timer != nil {
		p.auto.timer()
		p.auto.timer, p.auto.armed = nil, false
	}
	p.auto.last = time.Time{}
	p.h.Toast(plugin.ToastSuccess, "Backup is off for this folder. The versions saved so far stay in its history.")
}

func writeBackupIgnore(read func(string) ([]byte, error), write func(string, []byte) error, rel, exports string) error {
	name := path.Join(rel, ".gitignore")
	old, _ := read(name)
	have := map[string]bool{}
	for _, line := range strings.Split(string(old), "\n") {
		have[strings.TrimSpace(line)] = true
	}
	var add []string
	for _, rule := range append(slices.Clone(backupIgnore), exports+"/") {
		if !have[rule] {
			add = append(add, rule)
		}
	}
	if len(add) == 0 {
		return nil
	}
	text := string(old)
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return write(name, []byte(text+strings.Join(add, "\n")+"\n"))
}

func startBackup(ctx context.Context, repo gitstate.Repo, root string, filter backupFilter, ignoreFile func(rel string) error, since gitstate.Since, accepted string) (backupResult, error) {
	var res backupResult
	h, err := gitstate.ReadHistory(ctx, repo, since)
	if err != nil {
		return res, err
	}
	if starter, ok := gitstate.StarterCommit(ctx, repo, h); h.Authorship == historyByPeople && (!ok || accepted == "" || starter.Hash != accepted) {
		c := backupCount{history: historyByPeople, repoRoot: repo.Root()}
		if s, err := repo.Status(ctx); err == nil {
			c.branch = s.Branch.Name()
		}
		res.refused = &c
		return res, nil
	}
	if !repo.HasHead(ctx) {
		if err := ignoreFile(""); err != nil {
			return res, err
		}
		if err := firstCommit(ctx, repo, root, filter); err != nil {
			return res, err
		}
		res.committed = true
	}
	res.start = since.Start
	if res.start == "" {
		if head, err := repo.Log(ctx, "", 1); err == nil && len(head) > 0 {
			res.start = head[0].Hash
		}
	}
	return res, nil
}

func firstCommit(ctx context.Context, repo gitstate.Repo, root string, filter backupFilter) error {
	scope, _ := repo.Rel(root)
	s, err := repo.Status(ctx)
	if err != nil {
		return err
	}
	if len(s.Staged()) > 0 {
		if err := repo.Unstage(ctx, nonEmpty(scope, ".")); err != nil {
			return err
		}
		if s, err = repo.Status(ctx); err != nil {
			return err
		}
	}
	paths := []string{path.Join(scope, ".gitignore")}
	for _, e := range backupEntries(s.Entries, scope, filter) {
		paths = append(paths, e.Path)
	}
	if err := stageLiteral(ctx, repo, paths); err != nil {
		return err
	}
	o := gitstate.CommitOptions{Message: backupMessage, Name: backupName, Email: backupEmail}
	if scope != "" {
		o.Paths = []string{scope}
	}
	_, err = repo.Commit(ctx, o)
	return err
}

func stageLiteral(ctx context.Context, repo gitstate.Repo, paths []string) error {
	for start := 0; start < len(paths); start += stageChunk {
		chunk := paths[start:min(len(paths), start+stageChunk)]
		specs := make([]string, len(chunk))
		for i, p := range chunk {
			specs[i] = ":(literal)" + p
		}
		if err := repo.Stage(ctx, specs...); err != nil {
			return err
		}
	}
	return nil
}

func backupEntries(entries []gitstate.Entry, scope string, filter backupFilter) []gitstate.Entry {
	var out []gitstate.Entry
	for _, e := range entries {
		if e.Kind == gitstate.Ignored || scope != "" && !strings.HasPrefix(e.Path, scope+"/") {
			continue
		}
		if e.Untracked() && !filter.keeps(strings.TrimPrefix(e.Path, scope+"/")) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func (p *Plugin) saveAll() {
	for _, d := range p.h.Documents() {
		if d.Modified() && !d.Untitled() && d.Path() != "" {
			_ = p.h.SaveDocument(d)
		}
	}
}
