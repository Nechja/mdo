package deck

import (
	"errors"
	"net/url"
	"path/filepath"
	"strings"

	"mdoffice/internal/core/imagecell"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

const maxPictureBytes = 16 << 20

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
	img, err := imagecell.Load(p.h.FS(), target)
	switch {
	case errors.Is(err, imagecell.ErrTooLarge):
		return slide.Picture{Problem: "too large to show here"}
	case err != nil:
		return slide.Picture{Problem: "not a readable picture"}
	}
	width, height := img.SourceSize()
	return slide.Picture{Image: img, Width: width, Height: height}
}

var pictureFormats = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}
