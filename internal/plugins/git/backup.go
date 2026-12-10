package git

import (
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

const historyProbe = 200

type authorship int

const (
	historyUnknown authorship = iota
	historyEmpty
	historyByMDO
	historyByPeople
)

func (p *Plugin) loadLastBackup(r *repoState) {
	repo := r.repo
	type probe struct {
		recent  []gitstate.Commit
		history authorship
	}
	plugin.Async(p.h, func() (probe, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		recent, history, err := readHistory(ctx, repo)
		return probe{recent, history}, err
	}, func(found probe, err error) {
		commits := found.recent
		r.history = found.history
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

func readHistory(ctx context.Context, repo gitstate.Repo) ([]gitstate.Commit, authorship, error) {
	recent, err := repo.Log(ctx, "", historyProbe)
	if err != nil || len(recent) < historyProbe {
		return recent, historyOf(recent), err
	}
	roots, _ := repo.RootCommits(ctx)
	return recent, historyOf(append(slices.Clone(recent), roots...)), nil
}

func historyOf(commits []gitstate.Commit) authorship {
	if len(commits) == 0 {
		return historyEmpty
	}
	for _, c := range commits {
		if !c.ByBackup() && !c.BackupSubject() {
			return historyByPeople
		}
	}
	return historyByMDO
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
	if r := p.vault; r != nil && (r.opening || r.repo != nil && (r.repo.Bare() || r.history == historyByPeople)) {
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
}

func (p *Plugin) backupFilter() backupFilter {
	var skip []string
	for _, pattern := range p.autoSkip() {
		skip = append(skip, strings.ToLower(pattern))
	}
	f := backupFilter{skip: ignore.Globs(skip)}
	root := filepath.Clean(p.h.VaultRoot())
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

func (f backupFilter) kind(rel string) (note, picture bool) {
	if f.leftOut(rel, false) {
		return false, false
	}
	ext := strings.ToLower(path.Ext(rel))
	return noteExts[ext], pictureExts[ext]
}

func (f backupFilter) keeps(rel string) bool {
	note, picture := f.kind(rel)
	return note || picture
}

type backupCount struct {
	notes, pictures int
	remotes         int
	history         authorship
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
		note, picture := f.kind(rel)
		if note {
			c.notes++
		}
		if picture {
			c.pictures++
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
			_, c.history, _ = readHistory(ctx, repo)
			c.repoRoot = repo.Root()
			if s, err := repo.Status(ctx); err == nil {
				c.branch = s.Branch.Name()
			}
		}
		return c, nil
	}, func(c backupCount, _ error) {
		if c.history == historyByPeople {
			p.refuseCodeRepo(root, c)
			return
		}
		p.confirmBackup(root, repo != nil, c)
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
	what := plural(c.notes, "note") + ", " + plural(c.pictures, "picture") + " in " + where
	message := what + " will be backed up. Hidden folders, exports and other files stay out."
	if c.notes == 0 && c.pictures == 0 {
		message = "There are no notes in " + where + " yet. Back up the notes you write here?"
	}
	if existing {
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
				p.initVault()
			}
		},
	})
}

type backupResult struct {
	committed bool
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

func (p *Plugin) initVault() {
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
		res, err := startBackup(ctx, repo, root, filter, ignoreFile)
		res.repo = repo
		return res, err
	}, func(res backupResult, err error) {
		done()
		if res.refused != nil {
			p.refuseCodeRepo(root, *res.refused)
			return
		}
		if err != nil {
			p.failSetUp(err)
			delete(p.dirs, root)
			p.vault = p.discover(root)
			return
		}
		p.vault = p.adopt(root, res.repo)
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

func (p *Plugin) startCopying(url string) {
	repo := p.vault.repo
	done := p.h.Busy("Copying your notes…")
	plugin.Async(p.h, func() (struct{}, error) {
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		if err := repo.AddRemote(ctx, backupRemote, url); err != nil {
			return struct{}{}, err
		}
		s, err := repo.Status(ctx)
		if err != nil || s.Branch.Detached || s.Branch.Head == "" {
			return struct{}{}, err
		}
		return struct{}{}, repo.Publish(ctx, backupRemote, s.Branch.Head)
	}, func(_ struct{}, err error) {
		done()
		if err != nil {
			p.h.Toast(plugin.ToastWarn, "Could not copy your notes there: "+lastLine(gitstate.Output(err)))
			return
		}
		_ = p.h.SetOption(optionPushAfter, true)
		p.h.Toast(plugin.ToastSuccess, "Your notes are copied there, and each new version will be too.")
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

func startBackup(ctx context.Context, repo gitstate.Repo, root string, filter backupFilter, ignoreFile func(rel string) error) (backupResult, error) {
	var res backupResult
	if _, history, err := readHistory(ctx, repo); err == nil && history == historyByPeople {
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
