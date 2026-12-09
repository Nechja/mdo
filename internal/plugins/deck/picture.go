package deck

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/imagecell"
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
	source = strings.TrimPrefix(source, "file://")
	if filepath.IsAbs(source) {
		return filepath.Clean(source)
	}
	if dir == "" {
		dir = p.h.VaultRoot()
	}
	return filepath.Join(dir, filepath.FromSlash(source))
}

type pictureState struct {
	modified time.Time
	size     int64
	pending  bool
	problem  string
	width    int
	height   int
}

type pictureLoaded struct {
	problem       string
	width, height int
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
		if st.problem != "" {
			return slide.Picture{Width: st.width, Height: st.height, Problem: st.problem}
		}
		if im, ok := imagecell.Peek(target); ok {
			return slide.Picture{Image: im, Width: st.width, Height: st.height}
		}
	}
	if st == nil || !st.pending {
		p.loadPicture(target, info.ModTime(), info.Size())
	}
	return slide.Picture{Problem: "loading"}
}

func (p *Plugin) loadPicture(target string, modified time.Time, size int64) {
	if len(p.pictureStates) >= picturesLimit {
		clear(p.pictureStates)
	}
	st := &pictureState{modified: modified, size: size, pending: true}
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
		return pictureLoaded{width: w, height: h}
	}, func(result any) {
		r := result.(pictureLoaded)
		st.pending, st.problem, st.width, st.height = false, r.problem, r.width, r.height
		p.pictureEpoch++
		p.h.Redraw()
	})
}

var pictureFormats = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}
