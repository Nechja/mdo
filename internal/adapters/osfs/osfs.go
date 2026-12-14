package osfs

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"mdoffice/internal/ports"
)

type FS struct {
	root          string
	followOutside atomic.Bool
	mu            sync.Mutex
	outside       map[string]bool
}

func (f *FS) FollowOutsideLinks(on bool) (changed bool) {
	return f.followOutside.Swap(on) != on
}

func (f *FS) OutsideLinks() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, 0, len(f.outside))
	for name := range f.outside {
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func (f *FS) noteOutside(name string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.outside == nil {
		f.outside = map[string]bool{}
	}
	f.outside[name] = true
}

func New(root string) *FS {
	if root == "" {
		root = "."
	}
	return &FS{root: filepath.Clean(root)}
}

func (f *FS) Root() string { return f.root }

func (f *FS) abs(p string) string {
	n := filepath.FromSlash(p)
	if filepath.IsAbs(n) {
		return filepath.Clean(n)
	}
	return filepath.Join(f.root, n)
}

func (f *FS) ReadFile(p string) ([]byte, error) { return os.ReadFile(f.abs(p)) }

func (f *FS) Stat(p string) (fs.FileInfo, error) { return os.Stat(f.abs(p)) }

func (f *FS) MkdirAll(p string) error { return os.MkdirAll(f.abs(p), 0o755) }

func (f *FS) Rename(oldPath, newPath string) error {
	return os.Rename(f.abs(oldPath), f.abs(newPath))
}

func (f *FS) Remove(p string) error { return os.Remove(f.abs(p)) }

func (f *FS) Chmod(p string, mode fs.FileMode) error { return os.Chmod(f.abs(p), mode) }

func (f *FS) MkdirPrivate(p string) error {
	if err := os.MkdirAll(f.abs(p), 0o700); err != nil {
		return err
	}
	return os.Chmod(f.abs(p), 0o700)
}

func (f *FS) WritePrivate(p string, data []byte) (err error) {
	target := f.abs(p)
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if err = tmp.Chmod(0o600); err != nil {
		return err
	}
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}

func (f *FS) RemoveAll(p string) error { return os.RemoveAll(f.abs(p)) }

func (f *FS) WriteFile(p string, data []byte) error {
	target, err := followLinks(f.abs(p))
	if err != nil {
		return writeError(target, err)
	}
	si, serr := os.Stat(target)
	if serr != nil {
		return writeError(target, writeAtomically(target, data, nil))
	}
	if si.IsDir() {
		return &fs.PathError{Op: "write", Path: filepath.ToSlash(target), Err: errors.New("is a directory")}
	}
	probe, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return writeError(target, err)
	}
	probe.Close()
	if sharedInode(target, si) {
		return writeError(target, writeInPlace(target, data))
	}
	err = writeAtomically(target, data, si)
	if err != nil && (errors.Is(err, fs.ErrPermission) || errors.Is(err, errOwnership)) {
		err = writeInPlace(target, data)
	}
	return writeError(target, err)
}

func (f *FS) CreateExclusive(p string, data []byte) (err error) {
	target := f.abs(p)
	file, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, newFileMode)
	if err != nil {
		return writeError(target, err)
	}
	defer func() {
		if err != nil {
			file.Close()
			os.Remove(target)
		}
	}()
	if _, err = file.Write(data); err != nil {
		return writeError(target, err)
	}
	if err = file.Sync(); err != nil {
		return writeError(target, err)
	}
	if err = file.Close(); err != nil {
		return writeError(target, err)
	}
	syncDir(filepath.Dir(target))
	return nil
}

var beforeReplace = func(string) {}

func (f *FS) WriteFileIf(p string, data []byte, unchanged func(current []byte) bool) error {
	target, err := followLinks(f.abs(p))
	if err != nil {
		return writeError(target, err)
	}
	si, err := os.Stat(target)
	if err != nil {
		return writeError(target, err)
	}
	if si.IsDir() {
		return &fs.PathError{Op: "write", Path: filepath.ToSlash(target), Err: errors.New("is a directory")}
	}
	check := func() error {
		beforeReplace(target)
		current, err := os.ReadFile(target)
		if err != nil {
			return err
		}
		if !unchanged(current) {
			return ports.ErrChangedMeanwhile
		}
		return nil
	}
	probe, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return writeError(target, err)
	}
	probe.Close()
	if sharedInode(target, si) {
		if err := check(); err != nil {
			return writeError(target, err)
		}
		return writeError(target, writeInPlace(target, data))
	}
	err = replaceAtomically(target, data, si, check)
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, errOwnership) {
		if err = check(); err == nil {
			err = writeInPlace(target, data)
		}
	}
	return writeError(target, err)
}

func followLinks(target string) (string, error) {
	for range 40 {
		li, err := os.Lstat(target)
		if err != nil || li.Mode()&fs.ModeSymlink == 0 {
			return target, nil
		}
		link, err := os.Readlink(target)
		if err != nil {
			return target, err
		}
		if !filepath.IsAbs(link) {
			link = filepath.Join(filepath.Dir(target), link)
		}
		target = filepath.Clean(link)
	}
	return target, errLinkLoop
}

func writeError(target string, err error) error {
	if err == nil {
		return nil
	}
	cause := err
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	switch {
	case errors.As(err, &pathErr):
		cause = pathErr.Err
	case errors.As(err, &linkErr):
		cause = linkErr.Err
	}
	return &fs.PathError{Op: "write", Path: filepath.ToSlash(target), Err: cause}
}

var errOwnership = errors.New("cannot keep the file's owner")

func writeAtomically(target string, data []byte, original fs.FileInfo) error {
	return replaceAtomically(target, data, original, nil)
}

func replaceAtomically(target string, data []byte, original fs.FileInfo, ready func() error) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()
	if _, err = tmp.Write(data); err != nil {
		return err
	}
	mode := newFileMode
	if original != nil {
		mode = original.Mode() & (fs.ModePerm | fs.ModeSetuid | fs.ModeSetgid | fs.ModeSticky)
		if err = matchOwner(tmp, original); err != nil {
			return err
		}
		copyXattrs(target, tmpName)
	}
	if err = tmp.Chmod(mode); err != nil {
		return err
	}
	if err = tmp.Sync(); err != nil {
		return err
	}
	if err = tmp.Close(); err != nil {
		return err
	}
	if ready != nil {
		if err = ready(); err != nil {
			return err
		}
	}
	if err = renameTemp(tmpName, target); err != nil {
		return err
	}
	syncDir(filepath.Dir(target))
	return nil
}

var writeAt = func(file *os.File, data []byte, offset int64) (int, error) { return file.WriteAt(data, offset) }

func writeInPlace(target string, data []byte) error {
	original, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	if len(data) > len(original) {
		if err := reserveSpace(target, data); err != nil {
			return err
		}
	}
	file, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if err = overwrite(file, data); err != nil {
		if rollback := overwrite(file, original); rollback != nil {
			cause := err
			var pathErr *fs.PathError
			if errors.As(err, &pathErr) {
				cause = pathErr.Err
			}
			err = &fs.PathError{Op: "write", Path: target, Err: errors.Join(cause, notPutBack(target, original, rollback))}
		}
	}
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	return err
}

func notPutBack(target string, original []byte, cause error) error {
	name := filepath.Base(target)
	for _, dir := range []string{filepath.Dir(target), os.TempDir()} {
		if copy, err := keepCopy(dir, name, original); err == nil {
			return fmt.Errorf("could not put %s back (%w); its earlier text is in %s", name, cause, copy)
		}
	}
	return fmt.Errorf("could not put %s back (%w), and no copy of its earlier text could be saved", name, cause)
}

func keepCopy(dir, name string, data []byte) (path string, err error) {
	file, err := os.CreateTemp(dir, name+".before-write-*")
	if err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			file.Close()
			os.Remove(file.Name())
		}
	}()
	if _, err = file.Write(data); err != nil {
		return "", err
	}
	if err = file.Sync(); err != nil {
		return "", err
	}
	if err = file.Close(); err != nil {
		return "", err
	}
	syncDir(dir)
	return file.Name(), nil
}

func overwrite(file *os.File, data []byte) error {
	if _, err := writeAt(file, data, 0); err != nil {
		return err
	}
	if err := file.Truncate(int64(len(data))); err != nil {
		return err
	}
	return file.Sync()
}

func reserveSpace(target string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		if errors.Is(err, syscall.ENOSPC) {
			return err
		}
		return nil
	}
	defer os.Remove(tmp.Name())
	if _, err = writeAt(tmp, data, 0); err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	return err
}

func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		d.Sync()
		d.Close()
	}
}

var renameTemp = os.Rename

const staleTempAge = 10 * time.Minute

const staleTempScanLimit = 200000

func (f *FS) RemoveStaleTemps(now time.Time) (removed int) {
	if home, err := os.UserHomeDir(); f.root == string(filepath.Separator) || (err == nil && filepath.Clean(home) == filepath.Clean(f.root)) {
		return 0
	}
	seen := 0
	filepath.WalkDir(f.root, func(p string, e fs.DirEntry, err error) error {
		if seen++; seen > staleTempScanLimit {
			return fs.SkipAll
		}
		if err != nil {
			return nil
		}
		if e.IsDir() {
			if p != f.root && (strings.HasPrefix(e.Name(), ".") || e.Name() == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if !e.Type().IsRegular() || !staleTempName(e.Name()) {
			return nil
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) < staleTempAge {
			return nil
		}
		if os.Remove(p) == nil {
			removed++
		}
		return nil
	})
	return removed
}

func staleTempName(name string) bool {
	if !strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".tmp") {
		return false
	}
	core := strings.TrimSuffix(strings.TrimPrefix(name, "."), ".tmp")
	dot := strings.LastIndexByte(core, '.')
	if dot <= 0 || dot == len(core)-1 {
		return false
	}
	for _, r := range core[dot+1:] {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func (f *FS) ReadDir(dir string) ([]fs.FileInfo, error) {
	start := f.abs(dir)
	entries, err := os.ReadDir(start)
	if err != nil {
		return nil, err
	}
	out := make([]fs.FileInfo, 0, len(entries))
	for _, e := range entries {
		info, _, ok := entryInfo(filepath.Join(start, e.Name()), e)
		if ok && (info.IsDir() || regular(info)) {
			out = append(out, info)
		}
	}
	return out, nil
}

func entryInfo(full string, e fs.DirEntry) (info fs.FileInfo, linked, ok bool) {
	if e.Type()&fs.ModeSymlink != 0 {
		info, err := os.Stat(full)
		return info, true, err == nil
	}
	return &lazyInfo{entry: e}, false, true
}

type lazyInfo struct {
	entry fs.DirEntry
	once  sync.Once
	info  fs.FileInfo
}

func (l *lazyInfo) load() fs.FileInfo {
	l.once.Do(func() {
		if info, err := l.entry.Info(); err == nil {
			l.info = info
		}
	})
	return l.info
}

func (l *lazyInfo) Name() string { return l.entry.Name() }

func (l *lazyInfo) IsDir() bool { return l.entry.IsDir() }

func (l *lazyInfo) Mode() fs.FileMode {
	if info := l.load(); info != nil {
		return info.Mode()
	}
	return l.entry.Type()
}

func (l *lazyInfo) Size() int64 {
	if info := l.load(); info != nil {
		return info.Size()
	}
	return 0
}

func (l *lazyInfo) ModTime() time.Time {
	if info := l.load(); info != nil {
		return info.ModTime()
	}
	return time.Time{}
}

func (l *lazyInfo) Sys() any {
	if info := l.load(); info != nil {
		return info.Sys()
	}
	return nil
}

func (f *FS) Walk(root string, fn func(path string, info fs.FileInfo) error) error {
	start := f.abs(root)
	info, err := os.Stat(start)
	if err != nil {
		return err
	}
	name := path.Clean(filepath.ToSlash(root))
	if name == "." {
		name = ""
	}
	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return nil
		}
		err = fn(name, info)
	} else {
		top, rerr := filepath.EvalSymlinks(start)
		if rerr != nil {
			return rerr
		}
		w := &walker{fs: f, top: top, follow: f.followOutside.Load(), seen: map[string]struct{}{}, fn: fn}
		if home, herr := os.UserHomeDir(); herr == nil {
			if real, rerr := filepath.EvalSymlinks(home); rerr == nil {
				w.home = real
			}
		}
		err = w.dir(start, top, name, 0)
		for err == nil && len(w.linked) > 0 {
			next := w.linked[0]
			w.linked = w.linked[1:]
			err = w.dir(next.full, "", next.name, next.depth)
		}
	}
	if err == fs.SkipAll || err == fs.SkipDir {
		return nil
	}
	return err
}

const (
	walkDepthLimit    = 64
	outsideEntryLimit = 100000
)

type walker struct {
	fs      *FS
	top     string
	home    string
	follow  bool
	seen    map[string]struct{}
	outside int
	linked  []linkedDir
	fn      func(string, fs.FileInfo) error
}

type linkedDir struct {
	full, name string
	depth      int
}

func (w *walker) admit(real, dir string) bool {
	if within(real, w.top) {
		return true
	}
	if !w.follow {
		if rel, err := filepath.Rel(w.fs.root, dir); err == nil && within(dir, w.fs.root) {
			w.fs.noteOutside(filepath.ToSlash(rel))
		}
		return false
	}
	root := filepath.VolumeName(real) + string(filepath.Separator)
	return real != root && real != w.home && !within(w.top, real) && (w.home == "" || !within(w.home, real))
}

func (w *walker) dir(dir, real, name string, depth int) error {
	if depth > walkDepthLimit {
		return nil
	}
	if real == "" {
		resolved, err := filepath.EvalSymlinks(dir)
		if err != nil || !w.admit(resolved, dir) {
			return nil
		}
		real = resolved
	}
	if _, dup := w.seen[real]; dup {
		return nil
	}
	w.seen[real] = struct{}{}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	outside := !within(real, w.top)
	for _, e := range entries {
		if outside {
			if w.outside++; w.outside > outsideEntryLimit {
				return nil
			}
		}
		nm := e.Name()
		full := filepath.Join(dir, nm)
		info, linked, ok := entryInfo(full, e)
		if !ok {
			continue
		}
		child := nm
		if name != "" {
			child = path.Join(name, nm)
		}
		switch {
		case info.IsDir():
			if strings.HasPrefix(nm, ".") {
				continue
			}
			if linked {
				w.linked = append(w.linked, linkedDir{full: full, name: child, depth: depth + 1})
				continue
			}
			if err := w.dir(full, filepath.Join(real, nm), child, depth+1); err != nil {
				return err
			}
		case regular(info):
			if err := w.fn(child, info); err != nil {
				if err == fs.SkipDir {
					return nil
				}
				return err
			}
		}
	}
	return nil
}

func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

var errLinkLoop = errors.New("too many levels of symbolic links")

func (f *FS) Resolve(p string) (string, error) { return f.resolve(p, 0) }

func (f *FS) resolve(p string, depth int) (string, error) {
	if depth > 40 {
		return "", errLinkLoop
	}
	target := f.abs(p)
	rest := []string{}
	for {
		li, err := os.Lstat(target)
		if err == nil {
			if li.Mode()&fs.ModeSymlink != 0 {
				link, lerr := os.Readlink(target)
				if lerr != nil {
					return "", lerr
				}
				if !filepath.IsAbs(link) {
					link = filepath.Join(filepath.Dir(target), link)
				}
				resolved, rerr := f.resolve(filepath.ToSlash(link), depth+1)
				if rerr != nil {
					return "", rerr
				}
				return filepath.ToSlash(filepath.Join(append([]string{resolved}, rest...)...)), nil
			}
			real, rerr := filepath.EvalSymlinks(target)
			if rerr != nil {
				return "", rerr
			}
			return filepath.ToSlash(filepath.Join(append([]string{real}, rest...)...)), nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		parent := filepath.Dir(target)
		if parent == target {
			return filepath.ToSlash(filepath.Join(append([]string{target}, rest...)...)), nil
		}
		rest = append([]string{filepath.Base(target)}, rest...)
		target = parent
	}
}

func regular(info fs.FileInfo) bool {
	if l, ok := info.(*lazyInfo); ok {
		return l.entry.Type().IsRegular()
	}
	return info.Mode().IsRegular()
}
