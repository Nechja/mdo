package code

import (
	"io/fs"
	"slices"
	"strings"

	"mdoffice/internal/core/ignore"
)

type WalkSource struct {
	ReadDir  func(dir string) ([]fs.FileInfo, error)
	ReadFile func(path string) ([]byte, error)
	Stop     func() bool
	Real     func(dir string) (string, error)
	Ceilings []string
}

type WalkLimits struct {
	Files int
	Depth int
}

type WalkResult struct {
	Files     []string
	Truncated bool
	Stopped   bool
}

const (
	DefaultFileLimit = 200_000
	DefaultDepth     = 32
	maxIgnoreBytes   = 256 << 10
)

func WalkProject(root string, src WalkSource, limits WalkLimits) WalkResult {
	if limits.Files <= 0 {
		limits.Files = DefaultFileLimit
	}
	if limits.Depth <= 0 {
		limits.Depth = DefaultDepth
	}
	root = strings.TrimRight(root, "/")
	top := ignore.RepoTop(root, src.ReadFile, src.Ceilings)
	w := walker{root: root, src: src, limits: limits, ignore: ignore.NewTree(root, top, src.ReadFile), seen: map[string]bool{}}
	w.dir("", 0)
	slices.Sort(w.out.Files)
	return w.out
}

type walker struct {
	root   string
	src    WalkSource
	limits WalkLimits
	ignore *ignore.Tree
	seen   map[string]bool
	out    WalkResult
}

func (w *walker) abs(rel string) string {
	if rel == "" {
		return w.root
	}
	return w.root + "/" + rel
}

func (w *walker) stopped() bool {
	if w.out.Stopped || w.out.Truncated {
		return true
	}
	if w.src.Stop != nil && w.src.Stop() {
		w.out.Stopped = true
	}
	return w.out.Stopped
}

func (w *walker) visited(rel string) bool {
	if w.src.Real == nil {
		return false
	}
	real, err := w.src.Real(w.abs(rel))
	if err != nil {
		return false
	}
	if w.seen[real] {
		return true
	}
	w.seen[real] = true
	return false
}

func (w *walker) dir(rel string, depth int) {
	if depth > w.limits.Depth || w.stopped() || w.visited(rel) {
		return
	}
	entries, err := w.src.ReadDir(w.abs(rel))
	if err != nil {
		return
	}
	var dirs []string
	for _, e := range entries {
		name := e.Name()
		child := name
		if rel != "" {
			child = rel + "/" + name
		}
		if e.IsDir() {
			if name == ".git" || SkippedByDefault(name) || w.ignore.Ignored(w.abs(child), true) {
				continue
			}
			dirs = append(dirs, child)
			continue
		}
		if !e.Mode().IsRegular() || w.ignore.Ignored(w.abs(child), false) {
			continue
		}
		if len(w.out.Files) >= w.limits.Files {
			w.out.Truncated = true
			return
		}
		w.out.Files = append(w.out.Files, w.abs(child))
	}
	for _, d := range dirs {
		w.dir(d, depth+1)
		if w.stopped() {
			return
		}
	}
}
