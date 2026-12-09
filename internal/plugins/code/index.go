package code

import (
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	cc "mdoffice/internal/core/code"
	"mdoffice/internal/core/ignore"
	"mdoffice/internal/plugin"
)

const indexFreshFor = 15 * time.Second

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
	ceilings := ignore.Ceilings(ix.p.h.Getenv("HOME"), ix.p.h.Getenv("GIT_CEILING_DIRECTORIES"))
	src := cc.WalkSource{ReadDir: fsys.ReadDir, ReadFile: fsys.ReadFile, Stop: ix.stop.Load, Real: filepath.EvalSymlinks, Ceilings: ceilings}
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
