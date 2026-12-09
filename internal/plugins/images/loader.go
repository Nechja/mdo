package images

import (
	"errors"
	"image/color"
	"io/fs"
	"time"

	"mdoffice/internal/core/imagecell"
)

const (
	recheckAfter   = 2 * time.Second
	forgetAfter    = 3
	maxCachedBytes = 16 << 20
)

type picture struct {
	w, h       int
	srcW, srcH int
	format     string
	content    uint32
}

type load struct {
	key     string
	picture picture
	paths   []string
	seen    uint64
	path    string
	err     error
	done    bool
	pending bool
	checked time.Time
}

type loadResult struct {
	picture picture
	path    string
	err     error
}

func describeImage(im *imagecell.Image) picture {
	w, h := im.Size()
	sw, sh := im.SourceSize()
	return picture{w: w, h: h, srcW: sw, srcH: sh, format: im.Format(), content: im.ID(1, 1, color.RGBA{})}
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
		l = &load{key: key}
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
		p.tick()
		p.watch()
	})
}

func (p *Plugin) tick() {
	for key, l := range p.loads {
		switch {
		case l.pending:
		case l.seen+forgetAfter < p.generation:
			delete(p.loads, key)
		case l.seen+1 >= p.generation && len(l.paths) > 0:
			p.start(l)
		}
	}
	p.generation++
}

func (p *Plugin) touch(l *load) {
	l.seen = p.generation
	if p.loads[l.key] == nil {
		p.loads[l.key] = l
	}
}

func (p *Plugin) imageOf(l *load) *imagecell.Image {
	p.touch(l)
	if !l.done || l.err != nil {
		return nil
	}
	if im, ok := imagecell.Peek(l.path); ok {
		return im
	}
	if !l.pending && len(l.paths) > 0 {
		p.start(l)
	}
	return nil
}

func (p *Plugin) start(l *load) {
	paths := l.paths
	l.pending = true
	src := p.h.FS()
	p.h.Go(func() any {
		for _, path := range paths {
			im, err := imagecell.Load(src, path)
			if err == nil {
				return loadResult{picture: describeImage(im), path: path}
			}
			if !missing(err) {
				return loadResult{path: path, err: err}
			}
		}
		return loadResult{path: paths[0], err: fs.ErrNotExist}
	}, func(result any) {
		r := result.(loadResult)
		changed := !l.done || r.picture != l.picture || r.path != l.path || !sameError(r.err, l.err)
		l.picture, l.path, l.err = r.picture, r.path, r.err
		l.done, l.pending, l.checked = true, false, time.Now()
		if changed {
			p.epoch++
		}
		p.h.Redraw()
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
