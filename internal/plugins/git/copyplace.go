package git

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
)

const (
	errOtherHistory = sentinel("that place already has its own history")
	errStarterFiles = sentinel("that place has only the files it was created with")
)

type copyTarget struct {
	branch string
	files  []string
}

func (t copyTarget) ref() string { return backupRemote + "/" + t.branch }

func (p *Plugin) startCopying(url string) {
	r := p.vault
	repo := r.repo
	var target copyTarget
	done := p.h.Busy("Copying your notes…")
	plugin.Async(p.h, func() (struct{}, error) {
		ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
		defer cancel()
		var err error
		target, err = copyBackup(ctx, repo, url)
		if err != nil && err != errStarterFiles {
			_ = repo.RemoveRemote(ctx, backupRemote)
		}
		return struct{}{}, err
	}, func(_ struct{}, err error) {
		done()
		switch {
		case err == errStarterFiles:
			p.confirmStarterFiles(r, target)
		case err == errOtherHistory:
			p.h.Toast(plugin.ToastWarn, "Nothing was copied: that place already has other notes or code in its history. Use a new, empty repository.")
		case err != nil:
			p.h.Toast(plugin.ToastWarn, "Could not copy your notes there: "+plainCopyError(err))
		default:
			p.copied()
		}
	})
}

func copyBackup(ctx context.Context, repo gitstate.Repo, url string) (copyTarget, error) {
	var target copyTarget
	switch existing := repo.RemoteURL(ctx, backupRemote); existing {
	case url:
	case "":
		if err := repo.AddRemote(ctx, backupRemote, url); err != nil {
			return target, err
		}
	default:
		if err := repo.RemoveRemote(ctx, backupRemote); err != nil {
			return target, err
		}
		if err := repo.AddRemote(ctx, backupRemote, url); err != nil {
			return target, err
		}
	}
	s, err := repo.Status(ctx)
	if err != nil || s.Branch.Detached || s.Branch.Head == "" {
		return target, err
	}
	target.branch = s.Branch.Head
	err = repo.Publish(ctx, backupRemote, target.branch)
	if gitstate.KindOf(err) != gitstate.FailRejected {
		return target, err
	}
	if err := repo.FetchRemote(ctx, backupRemote); err != nil {
		return target, err
	}
	if _, err := repo.MergeBase(ctx, "HEAD", target.ref()); err == nil {
		return target, errOtherHistory
	}
	target.files, err = repo.TreeFiles(ctx, target.ref())
	if err != nil || !gitstate.OnlyStarterFiles(target.files) {
		return target, errors.Join(errOtherHistory, err)
	}
	return target, errStarterFiles
}

func plainCopyError(err error) string {
	switch gitstate.KindOf(err) {
	case gitstate.FailAuth:
		return "it needs a sign-in MDO cannot give. Run `git push` in a terminal once, then try again."
	case gitstate.FailNetwork:
		return "it could not be reached. Check the address and your connection."
	case gitstate.FailNoRemote:
		return "nothing is at that address. Check it, or create the repository first."
	}
	if errors.Is(err, errOtherHistory) {
		return "that place already has other notes or code in its history. Use a new, empty repository."
	}
	return lastLine(gitstate.Output(err))
}

func (p *Plugin) copied() {
	_ = p.h.SetOption(optionPushAfter, true)
	p.dismissFailures(p.vault)
	p.h.Toast(plugin.ToastSuccess, "Your notes are copied there, and each new version will be too.")
}

func (p *Plugin) confirmStarterFiles(r *repoState, target copyTarget) {
	names := make([]string, len(target.files))
	for i, f := range target.files {
		names[i] = path.Base(f)
	}
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Keep Its Files Too?",
		Message: "That place already has " + strings.Join(names, ", ") + " from when it was created. Keep those next to your notes and copy your notes there? Where both have a file with the same name, yours is kept.",
		Buttons: []plugin.Button{{Label: "Keep Both and Copy", Default: true}, {Label: "Cancel"}},
		OnChoice: func(i int) {
			if i != 0 {
				p.removeCopyPlace(r)
				return
			}
			p.mergeStarterFiles(r, target)
		},
	})
}

func (p *Plugin) removeCopyPlace(r *repoState) {
	repo := r.repo
	p.h.Go(func() any {
		ctx, cancel := context.WithTimeout(context.Background(), localTimeout)
		defer cancel()
		return repo.RemoveRemote(ctx, backupRemote)
	}, func(any) { p.h.SetStatusMessage("Nothing was copied") })
}

func (p *Plugin) mergeStarterFiles(r *repoState, target copyTarget) {
	repo := r.repo
	var start string
	r.run("Copying your notes…", remoteTimeout, func(ctx context.Context) error {
		if err := repo.MergeUnrelated(ctx, target.ref(), "Keep the files that were already there", backupName, backupEmail); err != nil {
			if repo.OperationInProgress() {
				_ = repo.AbortMerge(ctx)
			}
			_ = repo.RemoveRemote(ctx, backupRemote)
			return err
		}
		if head, err := repo.Log(ctx, "", 1); err == nil && len(head) > 0 {
			start = head[0].Hash
		}
		if err := repo.Publish(ctx, backupRemote, target.branch); err != nil {
			_ = repo.RemoveRemote(ctx, backupRemote)
			return err
		}
		return nil
	}, func(err error) {
		if start != "" {
			p.recordBackup(repo.Root(), start)
			r.history, r.starter = historyByMDO, false
			p.reloadAll(r)
		}
		if err != nil {
			p.h.Toast(plugin.ToastWarn, "Could not copy your notes there: "+plainCopyError(err))
			return
		}
		p.copied()
	})
}

const (
	copyFoldersFile = "copy-folders"
	copyRecordsDir  = "copy-folders.d"
	copyDelay       = 5 * time.Second
	namedKeptAlone  = 3
)

var copyFolderKeywords = []string{"cloud", "nube", "la nube", "drive", "google drive", "dropbox", "onedrive", "icloud", "sync folder", "off-site", "respaldo", "copia de seguridad", "copia", "carpeta", "sicherung", "datensicherung", "ordner", "sauvegarde", "dossier", "copy", "mirror"}

type copyFS interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
	Stat(path string) (fs.FileInfo, error)
	Walk(root string, fn func(path string, info fs.FileInfo) error) error
	MkdirAll(path string) error
}

type copyRecord struct {
	size int64
	mod  int64
	sum  string
}

type copyRecords map[string]copyRecord

type copyReport struct {
	copied, same int
	keptAlone    []string
}

type folderCopy struct {
	p       *Plugin
	running bool
	pending bool
	timer   func()
}

func (p *Plugin) registerCopyFolder() {
	c := &folderCopy{p: p}
	p.h.AddCommand(plugin.Command{ID: "git.copy-folder", Title: "Copy to a Folder…", Category: backupCategory, Keywords: copyFolderKeywords, Enabled: c.available, Run: c.choose})
	p.h.AddMenuItems(menuBackup, 10, plugin.MenuItem{Command: "git.copy-folder", Visible: c.available})
	p.h.AddDocumentListener(func(e plugin.DocumentEvent) {
		if e.Kind == plugin.DocumentSaved {
			c.saved(e.Doc.Path())
		}
	})
	p.h.AddQuitHook(c.quitting)
}

func (c *folderCopy) available() bool {
	root := c.p.h.VaultRoot()
	return root != "" && !c.p.homeLike(root)
}

func (c *folderCopy) placesPath() string {
	if dir := c.p.h.StateDir(); dir != "" {
		return path.Join(dir, copyFoldersFile)
	}
	return ""
}

func (c *folderCopy) places() map[string]string {
	out := map[string]string{}
	file := c.placesPath()
	if file == "" {
		return out
	}
	data, err := c.p.h.FS().ReadFile(file)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		if root, dest, ok := strings.Cut(line, "\t"); ok && root != "" && dest != "" {
			out[root] = dest
		}
	}
	return out
}

func (c *folderCopy) setPlace(root, dest string) error {
	file := c.placesPath()
	if file == "" {
		return errors.New("MDO has no folder to remember settings in")
	}
	places := c.places()
	if dest == "" {
		delete(places, root)
	} else {
		places[root] = dest
	}
	var b strings.Builder
	for _, key := range slices.Sorted(maps.Keys(places)) {
		b.WriteString(key + "\t" + places[key] + "\n")
	}
	return ports.WritePrivately(c.p.h.FS(), file, []byte(b.String()))
}

func (c *folderCopy) place() string {
	root := c.p.h.VaultRoot()
	if root == "" || c.p.homeLike(filepath.Clean(root)) {
		return ""
	}
	return c.places()[filepath.Clean(root)]
}

func (c *folderCopy) choose() {
	p := c.p
	root := p.h.VaultRoot()
	if root == "" {
		p.h.Toast(plugin.ToastInfo, "Open a notes folder first.")
		return
	}
	if p.refuseHome(filepath.Clean(root)) {
		return
	}
	initial := ""
	if dest := c.place(); dest != "" {
		initial = p.shortPath(filepath.Dir(dest))
	}
	p.h.Prompt(plugin.PromptOptions{
		Title:       "Copy to a Folder",
		Label:       "Keep a copy of your notes in a folder that goes off this computer, such as your Google Drive, Dropbox or OneDrive folder. Leave it empty to stop copying.",
		Initial:     initial,
		Placeholder: "e.g. ~/Dropbox",
		Validate:    func(value string) string { _, problem := c.destination(value); return problem },
		Complete:    c.completeFolder,
		OnAccept:    c.accept,
	})
}

func (c *folderCopy) destination(typed string) (string, string) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		return "", ""
	}
	p := c.p
	chosen := p.expandHome(typed)
	if !filepath.IsAbs(chosen) {
		return "", "Type the whole path of the folder, e.g. ~/Dropbox."
	}
	chosen = filepath.Clean(chosen)
	if info, err := p.h.FS().Stat(chosen); err != nil || !info.IsDir() {
		return "", "There is no folder " + p.shortPath(chosen) + "."
	}
	root := filepath.Clean(p.h.VaultRoot())
	if _, inside := below(root, chosen); inside {
		return "", "That folder is inside your notes folder. Pick one outside it."
	}
	if _, inside := below(chosen, root); inside {
		return "", "Your notes are already inside " + p.shortPath(chosen) + ", so that folder holds them already."
	}
	return filepath.Join(chosen, filepath.Base(root)), ""
}

func (c *folderCopy) accept(typed string) {
	p := c.p
	root := filepath.Clean(p.h.VaultRoot())
	dest, problem := c.destination(typed)
	if problem != "" {
		p.h.Toast(plugin.ToastWarn, problem)
		return
	}
	if dest == "" {
		if c.place() == "" {
			return
		}
		if err := c.setPlace(root, ""); err != nil {
			p.h.Toast(plugin.ToastWarn, "Could not stop copying: "+plugin.ErrorReason(err))
			return
		}
		p.h.Toast(plugin.ToastSuccess, "Your notes are no longer copied to a folder. The copy made so far stays where it is.")
		return
	}
	if err := c.setPlace(root, dest); err != nil {
		p.h.Toast(plugin.ToastWarn, "Could not remember that folder: "+plugin.ErrorReason(err))
		return
	}
	c.run(true, nil)
}

func (c *folderCopy) saved(file string) {
	root := c.p.h.VaultRoot()
	if root == "" || c.place() == "" {
		return
	}
	if _, inside := below(filepath.Clean(root), file); !inside {
		return
	}
	c.pending = true
	if c.timer != nil {
		c.timer()
	}
	c.timer = c.p.h.After(copyDelay, func() {
		c.timer = nil
		c.run(false, nil)
	})
}

func (c *folderCopy) quitting(done func()) {
	if !c.pending || c.place() == "" {
		done()
		return
	}
	if c.timer != nil {
		c.timer()
		c.timer = nil
	}
	c.run(false, done)
}

func (c *folderCopy) recordsPath(dest string) string {
	dir := c.p.h.StateDir()
	if dir == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(dest))
	return path.Join(dir, copyRecordsDir, hex.EncodeToString(sum[:8]))
}

func (c *folderCopy) run(asked bool, finished func()) {
	p := c.p
	dest := c.place()
	if dest == "" || c.running {
		if c.running {
			c.pending = true
		}
		if finished != nil {
			finished()
		}
		return
	}
	c.running, c.pending = true, false
	root, filter, fsys, records := filepath.Clean(p.h.VaultRoot()), p.backupFilter(), p.h.FS(), c.recordsPath(dest)
	var done func()
	if asked {
		done = p.h.Busy("Copying your notes…")
	}
	plugin.Async(p.h, func() (copyReport, error) {
		before := readCopyRecords(fsys, records)
		after, report, err := copyToFolder(fsys, root, dest, filter, before)
		if records != "" {
			err = errors.Join(err, ports.WritePrivately(fsys, records, []byte(after.String())))
		}
		return report, err
	}, func(report copyReport, err error) {
		c.running = false
		if done != nil {
			done()
		}
		c.finish(asked, dest, report, err)
		if finished != nil {
			finished()
			return
		}
		if c.pending {
			c.run(false, nil)
		}
	})
}

func (c *folderCopy) finish(asked bool, dest string, report copyReport, err error) {
	p := c.p
	where := p.shortPath(dest)
	switch {
	case err != nil:
		p.h.Toast(plugin.ToastWarn, "Could not copy your notes to "+where+": "+plugin.ErrorReason(err))
	case len(report.keptAlone) > 0:
		p.h.Toast(plugin.ToastWarn, keptAloneMessage(where, report.keptAlone))
	case asked:
		p.h.Toast(plugin.ToastSuccess, "Your notes are copied to "+where+" ("+plural(report.copied+report.same, "file")+"). Each change you save is copied there too; notes you delete here stay in the copy.")
	}
}

func keptAloneMessage(where string, kept []string) string {
	names := kept[:min(len(kept), namedKeptAlone)]
	text := strings.Join(names, ", ")
	if more := len(kept) - len(names); more > 0 {
		text += " and " + itoa(more) + " more"
	}
	return "Not copied over: " + text + " changed in " + where + " since MDO last copied there. Those copies were left alone; yours here are unchanged."
}

func copyToFolder(fsys copyFS, root, dest string, filter backupFilter, before copyRecords) (copyRecords, copyReport, error) {
	after := copyRecords{}
	for rel, r := range before {
		after[rel] = r
	}
	var report copyReport
	var problems []error
	walkErr := fsys.Walk(root, func(full string, info fs.FileInfo) error {
		rel, ok := below(root, full)
		if !ok || rel == "" || info == nil {
			return nil
		}
		if info.IsDir() {
			if filter.leftOut(rel, true) || samePath(full, dest) {
				return fs.SkipDir
			}
			return nil
		}
		if !info.Mode().IsRegular() || !filter.keeps(rel) {
			return nil
		}
		r, err := copyOne(fsys, full, filepath.Join(dest, filepath.FromSlash(rel)), info, before[rel], &report, rel)
		if err != nil {
			problems = append(problems, err)
			return nil
		}
		if r.sum != "" {
			after[rel] = r
		}
		return nil
	})
	return after, report, errors.Join(append(problems, walkErr)...)
}

func copyOne(fsys copyFS, src, dst string, info fs.FileInfo, last copyRecord, report *copyReport, rel string) (copyRecord, error) {
	mod := info.ModTime().UnixNano()
	there, missing := fsys.Stat(dst)
	if missing == nil && last.sum != "" && last.size == info.Size() && last.mod == mod && there.Size() == last.size {
		report.same++
		return last, nil
	}
	data, err := fsys.ReadFile(src)
	if err != nil {
		return copyRecord{}, err
	}
	r := copyRecord{size: int64(len(data)), mod: mod, sum: checksum(data)}
	if missing == nil {
		old, err := fsys.ReadFile(dst)
		if err != nil {
			return copyRecord{}, err
		}
		switch checksum(old) {
		case r.sum:
			report.same++
			return r, nil
		case last.sum:
		default:
			report.keptAlone = append(report.keptAlone, rel)
			return last, nil
		}
	}
	if err := fsys.MkdirAll(filepath.Dir(dst)); err != nil {
		return copyRecord{}, err
	}
	if err := fsys.WriteFile(dst, data); err != nil {
		return copyRecord{}, err
	}
	report.copied++
	return r, nil
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readCopyRecords(fsys copyFS, file string) copyRecords {
	out := copyRecords{}
	if file == "" {
		return out
	}
	data, err := fsys.ReadFile(file)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 {
			continue
		}
		size, errSize := strconv.ParseInt(fields[0], 10, 64)
		mod, errMod := strconv.ParseInt(fields[1], 10, 64)
		if errSize == nil && errMod == nil && fields[2] != "" {
			out[fields[3]] = copyRecord{size: size, mod: mod, sum: fields[2]}
		}
	}
	return out
}

func (rs copyRecords) String() string {
	var b strings.Builder
	for _, rel := range slices.Sorted(maps.Keys(rs)) {
		r := rs[rel]
		fmt.Fprintf(&b, "%d\t%d\t%s\t%s\n", r.size, r.mod, r.sum, rel)
	}
	return b.String()
}

func (c *folderCopy) completeFolder(typed string) []string {
	p := c.p
	full := p.expandHome(typed)
	if !filepath.IsAbs(full) {
		return nil
	}
	dir, prefix := full, ""
	if !strings.HasSuffix(typed, "/") {
		dir, prefix = filepath.Dir(full), filepath.Base(full)
	}
	entries, err := p.h.FS().ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || !strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
			continue
		}
		out = append(out, p.shortPath(filepath.Join(dir, name))+"/")
	}
	return out
}
