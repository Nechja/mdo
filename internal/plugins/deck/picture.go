package deck

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/imagecell"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

const (
	maxPictureBytes = 16 << 20
	picturesLimit   = 256
)

func documentDir(d plugin.Document) string {
	if d.Untitled() || d.Path() == "" {
		return ""
	}
	return filepath.Dir(d.Path())
}

func (p *Plugin) pictureResolver(dir string) func(string) slide.Picture {
	return func(source string) slide.Picture { return p.picture(dir, source) }
}

func remote(source string) bool {
	u, err := url.Parse(source)
	return err == nil && u.Scheme != "" && u.Scheme != "file" && len(u.Scheme) > 1
}

func (p *Plugin) picturePath(dir, source string) string {
	if cut := strings.IndexAny(source, "?#"); cut >= 0 {
		source = source[:cut]
	}
	if u, err := url.PathUnescape(source); err == nil {
		source = u
	}
	source = filepath.FromSlash(strings.TrimPrefix(source, "file://"))
	root := p.h.VaultRoot()
	if dir == "" {
		dir = root
	}
	return p.firstExisting(mdlink.PictureCandidates(dir, root, source, false))
}

func (p *Plugin) firstExisting(paths []string) string {
	for _, path := range paths {
		if _, err := p.h.FS().Stat(path); err == nil {
			return path
		}
	}
	return paths[0]
}

type pictureState struct {
	modified time.Time
	size     int64
	pending  bool
	problem  string
	width    int
	height   int
	image    *imagecell.Image
	bytes    int
	used     time.Time
	crowded  bool
}

const (
	pinnedLimit = 64 << 20
	pictureIdle = 2 * time.Second
	pinnedFor   = 30 * time.Second
)

type pictureLoaded struct {
	problem       string
	width, height int
	image         *imagecell.Image
}

func (p *Plugin) picture(dir, source string) slide.Picture {
	if remote(source) {
		return slide.Picture{Problem: "web image, shown in HTML export"}
	}
	target := p.picturePath(dir, source)
	info, err := p.h.FS().Stat(target)
	if err != nil || info.IsDir() {
		return slide.Picture{Problem: "not found"}
	}
	if !pictureFormats[strings.ToLower(filepath.Ext(target))] {
		return slide.Picture{Problem: "only PNG, JPEG and GIF pictures show here"}
	}
	if info.Size() > maxPictureBytes {
		return slide.Picture{Problem: "too large to show here"}
	}
	st := p.pictureStates[target]
	if st != nil && !st.pending && st.modified.Equal(info.ModTime()) && st.size == info.Size() {
		st.used = time.Now()
		if st.problem != "" {
			return slide.Picture{Width: st.width, Height: st.height, Problem: st.problem}
		}
		if st.image != nil {
			return slide.Picture{Image: st.image, Width: st.width, Height: st.height}
		}
		if im, ok := imagecell.Peek(target); ok {
			p.pin(st, im)
			return slide.Picture{Image: im, Width: st.width, Height: st.height}
		}
		if st.crowded && !p.roomFor(st.bytes) {
			return slide.Picture{Width: st.width, Height: st.height, Problem: "too many pictures to show at once"}
		}
	}
	if st == nil || !st.pending {
		p.loadPicture(target, info.ModTime(), info.Size())
	}
	return slide.Picture{Problem: "loading"}
}

const pictureRecheck = time.Second

func (p *Plugin) recheckPictures(force bool) {
	now := time.Now()
	if !force && now.Sub(p.picturesChecked) < pictureRecheck {
		return
	}
	p.picturesChecked = now
	changed := false
	stale := now.Add(-pinnedFor)
	for target, st := range p.pictureStates {
		if st.pending {
			continue
		}
		if st.used.Before(stale) {
			p.unpin(st)
		}
		info, err := p.h.FS().Stat(target)
		if err != nil || !info.ModTime().Equal(st.modified) || info.Size() != st.size {
			p.unpin(st)
			delete(p.pictureStates, target)
			changed = true
		}
	}
	if changed {
		p.pictureEpoch++
	}
}

func (p *Plugin) loadPicture(target string, modified time.Time, size int64) {
	if len(p.pictureStates) >= picturesLimit {
		clear(p.pictureStates)
		p.pinnedBytes = 0
	}
	if old := p.pictureStates[target]; old != nil {
		p.unpin(old)
	}
	st := &pictureState{modified: modified, size: size, pending: true, used: time.Now()}
	p.pictureStates[target] = st
	src := p.h.FS()
	p.h.Go(func() any {
		im, err := imagecell.Load(src, target)
		switch {
		case errors.Is(err, imagecell.ErrTooLarge):
			return pictureLoaded{problem: "too large to show here"}
		case err != nil:
			return pictureLoaded{problem: "not a readable picture"}
		}
		w, h := im.SourceSize()
		return pictureLoaded{width: w, height: h, image: im}
	}, func(result any) {
		r := result.(pictureLoaded)
		st.pending, st.problem, st.width, st.height = false, r.problem, r.width, r.height
		if r.image != nil && p.pictureStates[target] == st {
			p.pin(st, r.image)
		}
		p.pictureEpoch++
		p.h.Redraw()
	})
}

var pictureFormats = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}

func pictureBytes(im *imagecell.Image) int {
	w, h := im.Size()
	return w * h * 4
}

func (p *Plugin) pin(st *pictureState, im *imagecell.Image) bool {
	st.bytes = pictureBytes(im)
	if !p.roomFor(st.bytes) {
		st.crowded = true
		return false
	}
	st.image, st.crowded = im, false
	p.pinnedBytes += st.bytes
	return true
}

func (p *Plugin) unpin(st *pictureState) {
	if st.image != nil {
		p.pinnedBytes -= st.bytes
		st.image = nil
	}
}

func (p *Plugin) roomFor(n int) bool {
	if p.pinnedBytes+n <= pinnedLimit {
		return true
	}
	idle := time.Now().Add(-pictureIdle)
	for _, st := range p.pictureStates {
		if st.image != nil && st.used.Before(idle) {
			p.unpin(st)
		}
	}
	return p.pinnedBytes+n <= pinnedLimit
}

func (p *Plugin) releasePictures() {
	for _, st := range p.pictureStates {
		p.unpin(st)
	}
}
