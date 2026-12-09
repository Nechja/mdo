package git

import (
	"os"
	"path/filepath"
	"time"
)

const stopGrace = 5 * time.Second

var gitRunningIn = runningGitIn

func (r *Repo) StaleLock(maxAge time.Duration) (string, bool) {
	path := filepath.Join(r.GitDir, "index.lock")
	info, err := os.Stat(path)
	if err != nil || time.Since(info.ModTime()) < maxAge {
		return "", false
	}
	if gitRunningIn([]string{r.Root, r.GitDir, r.CommonDir}) {
		return "", false
	}
	return path, true
}

func (r *Repo) RemoveStaleLock(maxAge time.Duration) error {
	path, ok := r.StaleLock(maxAge)
	if !ok {
		return os.ErrExist
	}
	return os.Remove(path)
}
