package code

import (
	"io/fs"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	cc "mdoffice/internal/core/code"
	"mdoffice/internal/plugin"
)

const indexFreshFor = 15 * time.Second

type dirReader interface {
	ReadDir(dir string) ([]fs.FileInfo, error)
}

type index struct {
	p         *Plugin
	files     []string
	truncated bool
	built     time.Time
	valid     bool
	building  bool
	stop      atomic.Bool
	waiting   []func([]string)
}

func newIndex(p *Plugin) *index {
	ix := &index{p: p}
	p.h.AddDocumentListener(func(e plugin.DocumentEvent) {
		switch e.Kind {
		case plugin.DocumentSaved:
			if _, found := slices.BinarySearch(ix.files, e.Doc.Path()); !found {
				ix.valid = false
			}
		case plugin.DocumentRenamed:
			ix.valid = false
		}
	})
	return ix
}

func (ix *index) fresh() bool {
	return ix.valid && time.Since(ix.built) < indexFreshFor
}

func (ix *index) with(fn func(files []string)) {
	if ix.fresh() {
		fn(ix.files)
		return
	}
	ix.waiting = append(ix.waiting, fn)
	if ix.building {
		return
	}
	ix.building = true
	ix.stop.Store(false)
	root := ix.p.h.VaultRoot()
	fsys := ix.p.h.FS()
	src := cc.WalkSource{ReadFile: fsys.ReadFile, Stop: ix.stop.Load}
	if r, ok := fsys.(dirReader); ok {
		src.ReadDir = r.ReadDir
	} else {
		src.ReadDir = walkedDir(fsys.Walk)
	}
	plugin.Async(ix.p.h, func() (cc.WalkResult, error) {
		return cc.WalkProject(root, src, cc.WalkLimits{}), nil
	}, func(r cc.WalkResult, _ error) {
		ix.building = false
		waiting := ix.waiting
		ix.waiting = nil
		if r.Stopped {
			return
		}
		ix.files, ix.truncated, ix.built, ix.valid = r.Files, r.Truncated, time.Now(), true
		for _, fn := range waiting {
			fn(ix.files)
		}
	})
}

func walkedDir(walk func(root string, fn func(path string, info fs.FileInfo) error) error) func(string) ([]fs.FileInfo, error) {
	return func(dir string) ([]fs.FileInfo, error) {
		var out []fs.FileInfo
		seen := map[string]bool{}
		err := walk(dir, func(p string, info fs.FileInfo) error {
			rest := p[min(len(p), len(dir)+1):]
			name, _, nested := strings.Cut(rest, "/")
			if seen[name] {
				return nil
			}
			seen[name] = true
			if nested {
				out = append(out, dirInfo(name))
				return nil
			}
			out = append(out, info)
			return nil
		})
		return out, err
	}
}

type dirInfo string

func (d dirInfo) Name() string       { return string(d) }
func (d dirInfo) Size() int64        { return 0 }
func (d dirInfo) Mode() fs.FileMode  { return fs.ModeDir }
func (d dirInfo) ModTime() time.Time { return time.Time{} }
func (d dirInfo) IsDir() bool        { return true }
func (d dirInfo) Sys() any           { return nil }
