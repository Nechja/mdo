package code

import (
	"io/fs"
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/ignore"
)

type WalkSource struct {
	ReadDir  func(dir string) ([]fs.FileInfo, error)
	ReadFile func(path string) ([]byte, error)
	Stop     func() bool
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
	w := walker{root: strings.TrimRight(root, "/"), src: src, limits: limits, ignore: ignore.New()}
	w.loadIgnore("", ".gitignore")
	w.loadIgnore("", ".ignore")
	w.loadIgnore("", ".git/info/exclude")
	w.dir("", 0)
	slices.Sort(w.out.Files)
	return w.out
}

type walker struct {
	root   string
	src    WalkSource
	limits WalkLimits
	ignore *ignore.Matcher
	out    WalkResult
}

func (w *walker) abs(rel string) string {
	if rel == "" {
		return w.root
	}
	return w.root + "/" + rel
}

func (w *walker) loadIgnore(rel, name string) {
	if w.src.ReadFile == nil {
		return
	}
	data, err := w.src.ReadFile(path.Join(w.abs(rel), name))
	if err != nil || len(data) > maxIgnoreBytes {
		return
	}
	w.ignore.Add(rel, string(data))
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

func (w *walker) dir(rel string, depth int) {
	if depth > w.limits.Depth || w.stopped() {
		return
	}
	entries, err := w.src.ReadDir(w.abs(rel))
	if err != nil {
		return
	}
	if rel != "" {
		for _, e := range entries {
			if !e.IsDir() && (e.Name() == ".gitignore" || e.Name() == ".ignore") {
				w.loadIgnore(rel, e.Name())
			}
		}
	}
	var dirs []string
	for _, e := range entries {
		name := e.Name()
		child := name
		if rel != "" {
			child = rel + "/" + name
		}
		if e.IsDir() {
			if name == ".git" || SkippedByDefault(name) || w.ignore.Ignored(child, true) {
				continue
			}
			dirs = append(dirs, child)
			continue
		}
		if !e.Mode().IsRegular() || w.ignore.Ignored(child, false) {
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
