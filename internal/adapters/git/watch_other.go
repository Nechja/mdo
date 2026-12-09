//go:build !linux

package git

type Watcher struct{ events chan struct{} }

func Watch(gitPaths []string, worktree string) (*Watcher, error) {
	return &Watcher{events: make(chan struct{})}, nil
}

func (w *Watcher) Events() <-chan struct{} { return w.events }

func (w *Watcher) Close() {}
