package app

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"mdoffice/internal/ports"
)

const (
	fileListMaxAge = 10 * time.Second
	dirSettleTime  = 2 * time.Second
)

type cachedDir struct {
	mod     time.Time
	key     string
	entries []Entry
}

type listings struct {
	mu      sync.Mutex
	dirs    map[string]cachedDir
	seen    map[string]time.Time
	moves   uint64
	files   []string
	settled chan struct{}
	key     string
	built   time.Time
	stale   bool
	walking bool
	gen     uint64
}

func (l *listings) changes() uint64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.moves
}

func ignoreKey(globs []string) string { return strings.Join(globs, "\x00") }

func (l *listings) dir(dir, key string, mod time.Time) ([]Entry, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.dirs[dir]
	if !ok || c.key != key || !c.mod.Equal(mod) {
		return nil, false
	}
	return c.entries, true
}

func (l *listings) keepDir(dir, key string, mod, now time.Time, entries []Entry, walk func() []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.seen == nil {
		l.seen = map[string]time.Time{}
	}
	if before, ok := l.seen[dir]; ok && !before.Equal(mod) {
		l.stale = true
		l.gen++
		l.moves++
		if l.files != nil && l.key == key && !l.walking {
			l.refreshLocked(key, walk)
		}
	}
	l.seen[dir] = mod
	if mod.IsZero() || now.Sub(mod) < dirSettleTime {
		return
	}
	if l.dirs == nil {
		l.dirs = map[string]cachedDir{}
	}
	l.dirs[dir] = cachedDir{mod: mod, key: key, entries: entries}
}

func (l *listings) changed() {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.dirs)
	l.gen++
}

func (l *listings) added(p string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.files == nil {
		clear(l.dirs)
		l.gen++
		return
	}
	if i, found := slices.BinarySearch(l.files, p); !found {
		clear(l.dirs)
		l.gen++
		l.files = slices.Insert(slices.Clip(l.files), i, p)
	}
}

func (l *listings) removed(p string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.dirs)
	l.gen++
	if l.files == nil {
		return
	}
	l.files = slices.DeleteFunc(slices.Clone(l.files), func(f string) bool { return isAtOrBelow(f, p) })
}

func (l *listings) moved(from, to string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.dirs)
	l.gen++
	if l.files == nil {
		return
	}
	next := make([]string, 0, len(l.files))
	for _, f := range l.files {
		if isAtOrBelow(f, from) {
			f = to + strings.TrimPrefix(f, from)
		}
		next = append(next, f)
	}
	slices.Sort(next)
	l.files = slices.Compact(next)
}

func (l *listings) fileList(key string, now time.Time, walk func() []string) []string {
	l.mu.Lock()
	if l.files != nil && l.key == key {
		files := l.files
		if (l.stale || now.Sub(l.built) > fileListMaxAge) && !l.walking {
			l.refreshLocked(key, walk)
		}
		l.mu.Unlock()
		return files
	}
	started := l.gen
	l.mu.Unlock()
	files := walk()
	l.mu.Lock()
	if l.gen == started {
		l.files, l.key, l.built, l.stale = files, key, now, false
	} else {
		l.stale = true
	}
	l.mu.Unlock()
	return files
}

func (l *listings) fresher(key string, now time.Time, walk func() []string) ([]string, func() []string) {
	files := l.fileList(key, now, walk)
	l.mu.Lock()
	walking := l.walking
	l.mu.Unlock()
	if !walking {
		return files, nil
	}
	return files, func() []string {
		for {
			l.mu.Lock()
			if !l.walking {
				files := l.files
				l.mu.Unlock()
				return files
			}
			settled := l.settled
			l.mu.Unlock()
			<-settled
		}
	}
}

func (l *listings) warm(key string, walk func() []string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if (l.files == nil || l.key != key) && !l.walking {
		l.refreshLocked(key, walk)
	}
}

func (l *listings) refreshLocked(key string, walk func() []string) {
	l.walking = true
	started := l.gen
	settled := make(chan struct{})
	l.settled = settled
	go func() {
		files := walk()
		l.mu.Lock()
		defer l.mu.Unlock()
		defer close(settled)
		l.walking = false
		if l.gen != started {
			l.stale = true
			l.refreshLocked(key, walk)
			return
		}
		l.files, l.key, l.built, l.stale = files, key, time.Now(), false
	}()
}

type trackedFS struct {
	ports.FS
	w *Workspace
}

func (w *Workspace) TrackedFS(fsys ports.FS) ports.FS { return trackedFS{FS: fsys, w: w} }

func (t trackedFS) CanWrite(p string) bool { return ports.CanWrite(t.FS, p) }

func (t trackedFS) MkdirPrivate(p string) error {
	f, ok := t.FS.(ports.PrivateWriter)
	if !ok {
		return errors.New("no private folders on this file system: " + p)
	}
	return f.MkdirPrivate(p)
}

func (t trackedFS) WritePrivate(p string, data []byte) error {
	f, ok := t.FS.(ports.PrivateWriter)
	if !ok {
		return errors.New("no private files on this file system: " + p)
	}
	return f.WritePrivate(p, data)
}

func (t trackedFS) WriteFile(p string, data []byte) error {
	err := t.FS.WriteFile(p, data)
	if err != nil {
		return err
	}
	t.track(p)
	return nil
}

func (t trackedFS) WriteFileIf(p string, data []byte, unchanged func(current []byte) bool) error {
	if err := ports.WriteFileIf(t.FS, p, data, unchanged); err != nil {
		return err
	}
	t.track(p)
	return nil
}

func (t trackedFS) CreateExclusive(p string, data []byte) error {
	if err := ports.CreateExclusive(t.FS, p, data); err != nil {
		return err
	}
	t.track(p)
	return nil
}

func (t trackedFS) track(p string) {
	if rel, ok := t.w.relative(t.w.absolute(p)); ok && !strings.HasPrefix(rel, ".") && !strings.Contains(rel, "/.") {
		t.w.listings.added(t.w.absolute(p))
	} else {
		t.w.listings.changed()
	}
}

func (t trackedFS) MkdirAll(p string) error {
	err := t.FS.MkdirAll(p)
	t.w.listings.changed()
	return err
}

func (t trackedFS) Rename(oldPath, newPath string) error {
	err := t.FS.Rename(oldPath, newPath)
	if err == nil {
		t.w.listings.moved(t.w.absolute(oldPath), t.w.absolute(newPath))
	}
	return err
}

func (t trackedFS) RenameNoReplace(oldPath, newPath string) error {
	err := ports.RenameNoReplace(t.FS, oldPath, newPath)
	if err == nil {
		t.w.listings.moved(t.w.absolute(oldPath), t.w.absolute(newPath))
	}
	return err
}

func (t trackedFS) Remove(p string) error {
	err := t.FS.Remove(p)
	if err == nil {
		t.w.listings.removed(t.w.absolute(p))
	}
	return err
}
