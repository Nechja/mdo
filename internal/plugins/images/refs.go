package images

import (
	"path/filepath"
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/plugin"
)

var imageExtensions = []string{".png", ".jpg", ".jpeg", ".gif"}

func isImagePath(p string) bool {
	ext := strings.ToLower(filepath.Ext(p))
	for _, e := range imageExtensions {
		if ext == e {
			return true
		}
	}
	return false
}

type ref struct {
	alt    string
	target string
	wiki   bool
}

func lineRef(md *markdown.Cache, line int, text string) *ref {
	if !strings.Contains(text, "![") {
		return nil
	}
	if structural(md, line) {
		return nil
	}
	for _, l := range mdlink.Parse(text).LinksOnLine(0) {
		if !l.Embed || l.External || l.Ref != "" || mdlink.InCodeSpan(text, l.Start) {
			continue
		}
		target := strings.TrimSpace(l.Target)
		if strings.Contains(target, "://") || !isImagePath(target) {
			continue
		}
		r := &ref{alt: l.Text, target: target, wiki: l.Kind == mdlink.Wiki}
		if r.wiki {
			r.alt = ""
			if l.Text != "" && l.Text != l.Target {
				r.alt = l.Text
			}
		}
		return r
	}
	return nil
}

func structural(md *markdown.Cache, line int) bool {
	switch md.Info(line).Block {
	case markdown.BlockCode, markdown.BlockFence, markdown.BlockFrontMatter, markdown.BlockMath, markdown.BlockHTML:
		return true
	}
	return false
}

func (p *Plugin) noteDir(d plugin.Document) string {
	if d.Untitled() || d.Path() == "" {
		return p.h.VaultRoot()
	}
	return filepath.Dir(p.absolute(d.Path()))
}

func (p *Plugin) absolute(path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(p.h.VaultRoot(), path)
}

func candidates(noteDir, vaultRoot string, r ref) []string {
	target := filepath.FromSlash(mdlink.DecodeDest(r.target))
	if filepath.IsAbs(target) {
		return []string{target, filepath.Join(vaultRoot, target)}
	}
	out := []string{filepath.Join(noteDir, target), filepath.Join(vaultRoot, target)}
	if r.wiki {
		for _, dir := range []string{"assets", "attachments", "images"} {
			out = append(out, filepath.Join(noteDir, dir, target), filepath.Join(vaultRoot, dir, target))
		}
	}
	return out
}
