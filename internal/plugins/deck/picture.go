package deck

import (
	"bytes"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/pixels"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

const (
	pictureColumns  = 160
	maxPictureBytes = 16 << 20
	picturesLimit   = 64
)

type pictureEntry struct {
	modified time.Time
	size     int64
	picture  slide.Picture
}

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
	if cached, ok := p.pictures[target]; ok && cached.modified.Equal(info.ModTime()) && cached.size == info.Size() {
		return cached.picture
	}
	pic := p.loadPicture(target, info.Size())
	if len(p.pictures) >= picturesLimit {
		p.pictures = map[string]pictureEntry{}
	}
	p.pictures[target] = pictureEntry{modified: info.ModTime(), size: info.Size(), picture: pic}
	return pic
}

var pictureFormats = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".gif": true}

func (p *Plugin) loadPicture(target string, size int64) slide.Picture {
	if !pictureFormats[strings.ToLower(filepath.Ext(target))] {
		return slide.Picture{Problem: "only PNG, JPEG and GIF pictures show here"}
	}
	if size > maxPictureBytes {
		return slide.Picture{Problem: "too large to show here"}
	}
	data, err := p.h.FS().ReadFile(target)
	if err != nil {
		return slide.Picture{Problem: "cannot be read"}
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return slide.Picture{Problem: "not a readable picture"}
	}
	width, height := config.Width, config.Height
	if width < 1 || height < 1 || width > pixels.MaxImportSide || height > pixels.MaxImportSide {
		return slide.Picture{Width: width, Height: height, Problem: "too large to show here"}
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return slide.Picture{Width: width, Height: height, Problem: "not a readable picture"}
	}
	art, err := pixels.ImportImage(img, pixels.ImportOptions{Width: min(width, pictureColumns)})
	if err != nil {
		return slide.Picture{Width: width, Height: height, Problem: "too large to show here"}
	}
	return slide.Picture{Art: art, Width: width, Height: height}
}
