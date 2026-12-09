package app

import (
	"slices"
	"strings"
	"sync"
	"time"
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
	files   []string
	key     string
	built   time.Time
	stale   bool
	walking bool
	gen     uint64
}

func ignoreKey(globs []string) string { return strings.Join(globs, "\x00") }

func (l *listings) dir(dir, key string, mod, now time.Time) ([]Entry, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	c, ok := l.dirs[dir]
	if !ok || c.key != key || !c.mod.Equal(mod) {
		return nil, false
	}
	return c.entries, true
}

func (l *listings) keepDir(dir, key string, mod, now time.Time, entries []Entry) {
	if now.Sub(mod) < dirSettleTime {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.dirs == nil {
		l.dirs = map[string]cachedDir{}
	}
	if old, ok := l.dirs[dir]; ok && !old.mod.Equal(mod) {
		l.stale = true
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
	clear(l.dirs)
	l.gen++
	if l.files == nil {
		return
	}
	if i, found := slices.BinarySearch(l.files, p); !found {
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

func (l *listings) invalidate() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.stale = true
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
	l.mu.Unlock()
	files := walk()
	l.mu.Lock()
	l.files, l.key, l.built, l.stale = files, key, time.Now(), false
	l.mu.Unlock()
	return files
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
	go func() {
		files := walk()
		l.mu.Lock()
		defer l.mu.Unlock()
		l.walking = false
		if l.gen != started {
			l.stale = true
			return
		}
		l.files, l.key, l.built, l.stale = files, key, time.Now(), false
	}()
}
