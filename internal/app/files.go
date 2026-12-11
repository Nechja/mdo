package app

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
	"sync"

	"mdoffice/internal/core/ignore"
	"mdoffice/internal/core/vault"
	"mdoffice/internal/ports"
)

type Entry struct {
	Name, Path string
	IsDir      bool
}

func (w *Workspace) Rel(p string) string {
	if rel, ok := w.relative(cleanPath(p)); ok {
		return rel
	}
	return p
}

func (w *Workspace) relative(p string) (string, bool) {
	if !isBelow(p, w.root) {
		return "", false
	}
	return strings.TrimPrefix(p[len(w.root):], "/"), true
}

func childPrefix(dir string) string {
	if strings.HasSuffix(dir, "/") {
		return dir
	}
	return dir + "/"
}

func (w *Workspace) exists(p string) bool {
	_, err := w.fs.Stat(p)
	return err == nil
}

func (w *Workspace) CreateFile(p string) error {
	p = w.absolute(p)
	if w.exists(p) || w.Find(p) != nil {
		return &fs.PathError{Op: "create", Path: p, Err: ErrExists}
	}
	if err := w.fs.MkdirAll(path.Dir(p)); err != nil {
		return err
	}
	if err := w.fs.WriteFile(p, nil); err != nil {
		return err
	}
	info, _ := w.fs.Stat(p)
	w.indexNote(p, nil, info)
	w.listings.added(p)
	return nil
}

func (w *Workspace) CreateFolder(p string) error {
	p = w.absolute(p)
	if w.exists(p) {
		return &fs.PathError{Op: "create", Path: p, Err: ErrExists}
	}
	if err := w.fs.MkdirAll(p); err != nil {
		return err
	}
	w.listings.changed()
	w.rememberFolder(p)
	return nil
}

func (w *Workspace) rememberFolder(p string) {
	w.folders[p] = struct{}{}
	for dir := path.Dir(p); w.inRoot(dir); dir = path.Dir(dir) {
		w.folders[dir] = struct{}{}
	}
}

func (w *Workspace) forgetFoldersBelow(p string) {
	for dir := range w.folders {
		if isAtOrBelow(dir, p) {
			delete(w.folders, dir)
		}
	}
}

func (w *Workspace) Delete(p string) error {
	p = w.absolute(p)
	if p == w.root {
		return fmt.Errorf("delete %s: refusing to delete the vault root", p)
	}
	if !w.WaitAutosaves() {
		return ErrStillWriting
	}
	info, err := w.fs.Stat(p)
	if err != nil {
		return err
	}
	if info.IsDir() {
		err = w.removeTree(p)
	} else {
		err = w.fs.Remove(p)
	}
	w.dropDeleted(p)
	w.listings.removed(p)
	return err
}

type treeRemover interface {
	RemoveAll(dir string) error
}

func (w *Workspace) removeTree(dir string) error {
	if remover, ok := w.fs.(treeRemover); ok {
		return remover.RemoveAll(dir)
	}
	var files []string
	dirs := map[string]struct{}{}
	err := w.fs.Walk(dir, func(p string, _ fs.FileInfo) error {
		p = cleanPath(p)
		files = append(files, p)
		for parent := path.Dir(p); isBelow(parent, dir); parent = path.Dir(parent) {
			dirs[parent] = struct{}{}
		}
		return nil
	})
	if err != nil {
		return err
	}
	for folder := range w.folders {
		if isBelow(folder, dir) {
			dirs[folder] = struct{}{}
		}
	}
	for _, f := range files {
		if err := w.fs.Remove(f); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	for _, d := range deepestFirst(dirs) {
		if err := w.fs.Remove(d); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return w.fs.Remove(dir)
}

func deepestFirst(dirs map[string]struct{}) []string {
	out := make([]string, 0, len(dirs))
	for d := range dirs {
		out = append(out, d)
	}
	slices.SortFunc(out, func(a, b string) int {
		return cmp.Or(cmp.Compare(strings.Count(b, "/"), strings.Count(a, "/")), strings.Compare(a, b))
	})
	return out
}

func (w *Workspace) dropDeleted(p string) {
	for _, d := range slices.Clone(w.docs) {
		if isAtOrBelow(d.path, p) && !w.exists(d.path) {
			w.Close(d)
		}
	}
	for _, n := range w.vault.Notes() {
		if isAtOrBelow(n.Path, p) && !w.exists(n.Path) {
			w.vault.Remove(n.Path)
		}
	}
	if !w.exists(p) {
		w.forgetFoldersBelow(p)
	}
}

func (w *Workspace) List(dir string) ([]Entry, error) { return w.DirLister()(dir) }

func (w *Workspace) SetShowHidden(on bool) (changed bool) {
	if w.showHidden.Swap(on) == on {
		return false
	}
	w.listings.changed()
	return true
}

func (w *Workspace) ShowsHidden() bool { return w.showHidden.Load() }

func (w *Workspace) listingKey() string {
	key := ignoreKey(w.settings().Vault.Ignore)
	if w.showHidden.Load() {
		key += "\x01hidden"
	}
	return key
}

func hiddenPath(rel string) bool {
	return strings.HasPrefix(rel, ".") || strings.Contains(rel, "/.")
}

func (w *Workspace) DirLister() func(dir string) ([]Entry, error) {
	visible, key, fsys, now, walk := w.visibility(), w.listingKey(), w.fs, w.now, w.FileLister()
	if w.showHidden.Load() {
		shown, root, ceilings := visible, w.root, w.ceilings
		var mu sync.Mutex
		var ignored *ignore.Tree
		visible = func(p string) bool {
			if !shown(p) {
				return false
			}
			rel, ok := w.relative(p)
			if !ok || !hiddenPath(rel) {
				return true
			}
			info, err := fsys.Stat(p)
			if err != nil {
				return false
			}
			mu.Lock()
			defer mu.Unlock()
			if ignored == nil {
				ignored = ignore.NewTree(root, ignore.RepoTop(root, fsys.ReadFile, ceilings), fsys.ReadFile)
			}
			return !ignored.Ignored(p, info.IsDir())
		}
	}
	return func(dir string) ([]Entry, error) {
		dir = w.absolute(dir)
		info, err := fsys.Stat(dir)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("list %s: not a directory", dir)
		}
		if entries, ok := w.listings.dir(dir, key, info.ModTime()); ok {
			return slices.Clone(entries), nil
		}
		entries, err := listDirectory(fsys, dir, childPrefix(dir), visible)
		if err == nil {
			w.listings.keepDir(dir, key, info.ModTime(), now(), slices.Clone(entries), walk)
		}
		return entries, err
	}
}

func listDirectory(reader ports.FS, dir, prefix string, visible func(p string) bool) ([]Entry, error) {
	infos, err := reader.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var dirs, files []Entry
	for _, info := range infos {
		entry := Entry{Name: info.Name(), Path: prefix + info.Name(), IsDir: info.IsDir()}
		switch {
		case !visible(entry.Path):
		case entry.IsDir:
			dirs = append(dirs, entry)
		default:
			files = append(files, entry)
		}
	}
	sortEntries(dirs)
	sortEntries(files)
	return append(dirs, files...), nil
}

func sortEntries(entries []Entry) {
	slices.SortFunc(entries, func(a, b Entry) int { return compareNatural(a.Name, b.Name) })
}

func (w *Workspace) Files() []string { return w.CachedFileLister()() }

func (w *Workspace) CachedFileLister() func() []string {
	key, now, walk := w.listingKey(), w.now(), w.FileLister()
	return func() []string { return slices.Clone(w.listings.fileList(key, now, walk)) }
}

func (w *Workspace) FreshFileLister() func() ([]string, func() []string) {
	key, now, walk := w.listingKey(), w.now(), w.FileLister()
	return func() ([]string, func() []string) {
		files, wait := w.listings.fresher(key, now, walk)
		return slices.Clone(files), wait
	}
}

func (w *Workspace) FolderChanges() uint64 { return w.listings.changes() }

func (w *Workspace) WarmFiles() {
	w.listings.warm(w.listingKey(), w.FileLister())
}

func (w *Workspace) FileLister() func() []string {
	visible, fsys, root, ceilings := w.visibility(), w.fs, w.root, w.ceilings
	return func() []string {
		ignored := ignore.NewTree(root, ignore.RepoTop(root, fsys.ReadFile, ceilings), fsys.ReadFile)
		visibleDirs := map[string]bool{}
		var out []string
		fsys.Walk(root, func(p string, _ fs.FileInfo) error {
			p = cleanPath(p)
			dir := path.Dir(p)
			ok, known := visibleDirs[dir]
			if !known {
				ok = dir == root || (visible(dir) && !ignored.Ignored(dir, true))
				visibleDirs[dir] = ok
			}
			if !ok {
				return fs.SkipDir
			}
			if visible(p) && !ignored.Ignored(p, false) {
				out = append(out, p)
			}
			return nil
		})
		slices.Sort(out)
		return out
	}
}

func (w *Workspace) visibility() func(p string) bool {
	rules := ignore.Globs(w.settings().Vault.Ignore)
	hidden := w.showHidden.Load()
	return func(p string) bool {
		rel, ok := w.relative(p)
		if !ok {
			return !strings.HasPrefix(path.Base(p), ".")
		}
		segments := strings.Split(rel, "/")
		for _, s := range segments {
			if strings.HasPrefix(s, ".") && (!hidden || s == ".git") {
				return false
			}
		}
		return !rules.Covers(rel, false)
	}
}

func compareNatural(a, b string) int {
	if c := compareNaturalFolded(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

func compareNaturalFolded(a, b string) int {
	for len(a) > 0 && len(b) > 0 {
		if isDigit(a[0]) && isDigit(b[0]) {
			an, bn := digitRunLength(a), digitRunLength(b)
			if c := compareNumerals(a[:an], b[:bn]); c != 0 {
				return c
			}
			a, b = a[an:], b[bn:]
			continue
		}
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		a, b = a[1:], b[1:]
	}
	return cmp.Compare(len(a), len(b))
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

func digitRunLength(s string) int {
	n := 0
	for n < len(s) && isDigit(s[n]) {
		n++
	}
	return n
}

func compareNumerals(a, b string) int {
	a, b = strings.TrimLeft(a, "0"), strings.TrimLeft(b, "0")
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}

func notesBelow(v *vault.Vault, dir string) []string {
	var out []string
	for _, n := range v.Notes() {
		if isBelow(n.Path, dir) {
			out = append(out, n.Path)
		}
	}
	slices.Sort(out)
	return out
}
