package app

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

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

func (w *Workspace) isDir(p string) bool {
	info, err := w.fs.Stat(p)
	return err == nil && info.IsDir()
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

func (w *Workspace) rememberedFoldersIn(dir string) []string {
	var out []string
	for folder := range w.folders {
		if path.Dir(folder) != dir {
			continue
		}
		if !w.isDir(folder) {
			delete(w.folders, folder)
			continue
		}
		out = append(out, folder)
	}
	return out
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

func (w *Workspace) DirLister() func(dir string) ([]Entry, error) {
	visible, key, fsys, now := w.visibility(), ignoreKey(w.settings().Vault.Ignore), w.fs, w.now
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
			w.listings.keepDir(dir, key, info.ModTime(), now(), slices.Clone(entries))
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
	key, now, walk := ignoreKey(w.settings().Vault.Ignore), w.now(), w.FileLister()
	return func() []string { return slices.Clone(w.listings.fileList(key, now, walk)) }
}

func (w *Workspace) WarmFiles() {
	w.listings.warm(ignoreKey(w.settings().Vault.Ignore), w.FileLister())
}

func (w *Workspace) FilesChanged() { w.listings.invalidate() }

func (w *Workspace) FileLister() func() []string {
	visible, fsys, root := w.visibility(), w.fs, w.root
	return func() []string {
		ignored := newGitignores(fsys, root)
		visibleDirs := map[string]bool{}
		var out []string
		fsys.Walk(root, func(p string, _ fs.FileInfo) error {
			p = cleanPath(p)
			dir := path.Dir(p)
			ok, known := visibleDirs[dir]
			if !known {
				ok = dir == root || (visible(dir) && !ignored.match(dir, true))
				visibleDirs[dir] = ok
			}
			if !ok {
				return fs.SkipDir
			}
			if visible(p) && !ignored.match(p, false) {
				out = append(out, p)
			}
			return nil
		})
		slices.Sort(out)
		return out
	}
}

func (w *Workspace) visibility() func(p string) bool {
	rules := compileIgnore(w.settings().Vault.Ignore)
	return func(p string) bool {
		rel, ok := w.relative(p)
		if !ok {
			return !strings.HasPrefix(path.Base(p), ".")
		}
		segments := strings.Split(rel, "/")
		for _, s := range segments {
			if strings.HasPrefix(s, ".") {
				return false
			}
		}
		return !rules.match(segments)
	}
}

type ignoreRules [][]string

func compileIgnore(globs []string) ignoreRules {
	var rules ignoreRules
	for _, g := range globs {
		g = strings.TrimSpace(g)
		anchored := strings.HasPrefix(g, "/")
		g = strings.Trim(g, "/")
		if g == "" {
			continue
		}
		segments := strings.Split(g, "/")
		if len(segments) == 1 && !anchored {
			segments = []string{"**", g}
		}
		rules = append(rules, segments)
	}
	return rules
}

func (r ignoreRules) match(segments []string) bool {
	for n := 1; n <= len(segments); n++ {
		for _, rule := range r {
			if globMatch(rule, segments[:n]) {
				return true
			}
		}
	}
	return false
}

func globMatch(pattern, segments []string) bool {
	reach := make([]bool, len(segments)+1)
	next := make([]bool, len(segments)+1)
	reach[0] = true
	for i, p := range pattern {
		if p == "**" && i > 0 && pattern[i-1] == "**" {
			continue
		}
		clear(next)
		if p == "**" {
			seen := false
			for j := range reach {
				seen = seen || reach[j]
				next[j] = seen
			}
		} else {
			for j, seg := range segments {
				if reach[j] {
					ok, err := path.Match(p, seg)
					next[j+1] = ok && err == nil
				}
			}
		}
		reach, next = next, reach
	}
	return reach[len(segments)]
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
