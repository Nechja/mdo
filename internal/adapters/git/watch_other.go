//go:build !linux

package git

import (
	"os"
	"path/filepath"
	"sync"
	"time"
)

const pollInterval = 200 * time.Millisecond

type Watcher struct {
	events chan struct{}
	stop   chan struct{}
	once   sync.Once
}

func Watch(gitPaths []string, worktree string) (*Watcher, error) {
	paths := append([]string(nil), gitPaths...)
	if worktree != "" {
		paths = append(paths, worktree)
	}
	w := &Watcher{
		events: make(chan struct{}, 1),
		stop:   make(chan struct{}),
	}
	go w.loop(paths)
	return w, nil
}

func (w *Watcher) loop(paths []string) {
	defer close(w.events)
	prev := snapshotPaths(paths)
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-w.stop:
			return
		case <-ticker.C:
			next := snapshotPaths(paths)
			if !sameSnapshot(prev, next) {
				prev = next
				select {
				case w.events <- struct{}{}:
				default:
				}
			}
		}
	}
}

type pathStamp struct {
	mod  int64
	size int64
}

func snapshotPaths(paths []string) map[string]pathStamp {
	out := make(map[string]pathStamp)
	for _, p := range paths {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		out[p] = pathStamp{mod: info.ModTime().UnixNano(), size: info.Size()}
		if info.IsDir() {
			entries, err := os.ReadDir(p)
			if err != nil {
				continue
			}
			for _, e := range entries {
				fi, err := e.Info()
				if err != nil {
					continue
				}
				out[filepath.Join(p, e.Name())] = pathStamp{mod: fi.ModTime().UnixNano(), size: fi.Size()}
			}
		}
	}
	return out
}

func sameSnapshot(a, b map[string]pathStamp) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func (w *Watcher) Events() <-chan struct{} { return w.events }

func (w *Watcher) Close() {
	w.once.Do(func() { close(w.stop) })
}
