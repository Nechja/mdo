package images

import (
	"errors"
	"io/fs"
	"time"

	"mdoffice/internal/core/imagecell"
)

const recheckAfter = 2 * time.Second

type load struct {
	image   *imagecell.Image
	paths   []string
	seen    uint64
	path    string
	err     error
	done    bool
	pending bool
	checked time.Time
}

type loadResult struct {
	image *imagecell.Image
	path  string
	err   error
}

func loadKey(noteDir string, r ref) string {
	key := noteDir + "\x00" + r.target
	if r.wiki {
		key += "\x00wiki"
	}
	return key
}

func (p *Plugin) imageFor(noteDir string, r ref) *load {
	key := loadKey(noteDir, r)
	l := p.loads[key]
	if l == nil {
		l = &load{}
		p.loads[key] = l
	}
	l.paths = candidates(noteDir, p.h.VaultRoot(), r)
	l.seen = p.generation
	if !l.pending && (!l.done || time.Since(l.checked) > recheckAfter) {
		p.start(l)
	}
	return l
}

func (p *Plugin) watch() {
	p.h.After(recheckAfter, func() {
		for _, l := range p.loads {
			if l.seen+1 >= p.generation && !l.pending && len(l.paths) > 0 {
				p.start(l)
			}
		}
		p.generation++
		p.watch()
	})
}

func (p *Plugin) start(l *load) {
	paths := l.paths
	l.pending = true
	src := p.h.FS()
	p.h.Go(func() any {
		for _, path := range paths {
			im, err := imagecell.Load(src, path)
			if err == nil {
				return loadResult{image: im, path: path}
			}
			if !missing(err) {
				return loadResult{path: path, err: err}
			}
		}
		return loadResult{path: paths[0], err: fs.ErrNotExist}
	}, func(result any) {
		r := result.(loadResult)
		changed := !l.done || r.image != l.image || r.path != l.path || !sameError(r.err, l.err)
		l.image, l.path, l.err = r.image, r.path, r.err
		l.done, l.pending, l.checked = true, false, time.Now()
		if changed {
			p.epoch++
			p.h.Redraw()
		}
	})
}

func sameError(a, b error) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Error() == b.Error()
}

func (p *Plugin) recheckAll() {
	for _, l := range p.loads {
		l.checked = time.Time{}
	}
	p.epoch++
}

func missing(err error) bool { return errors.Is(err, fs.ErrNotExist) }
