package vault

import (
	"path"
	"strings"

	"mdoffice/internal/core/mdlink"
)

type Resolution struct {
	Resolved bool

	Path string

	Line int

	AnchorMissing bool

	Asset bool

	CreatePath string
}

var assetExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".svg": true, ".webp": true, ".bmp": true, ".avif": true,
	".pdf": true, ".mp3": true, ".wav": true, ".ogg": true, ".flac": true, ".m4a": true,
	".mp4": true, ".webm": true, ".mov": true, ".mkv": true,
	".canvas": true, ".csv": true, ".txt": true, ".json": true, ".html": true, ".zip": true,
}

func isAsset(target string) bool {
	return assetExts[strings.ToLower(path.Ext(target))]
}

func (v *Vault) resolve(from *note, l *mdlink.Link) (target *note, asset bool) {
	return v.resolveRef(from, l.Kind, l.Target, l.External)
}

func (v *Vault) resolveRef(from *note, kind mdlink.Kind, linkTarget string, external bool) (target *note, asset bool) {
	if external {
		return nil, false
	}
	if linkTarget == "" {
		if _, indexed := v.notes[from.path]; indexed {
			return from, false
		}
		return nil, false
	}
	if isAsset(linkTarget) {
		return nil, true
	}
	key := fold(trimMD(strings.TrimSpace(linkTarget)))
	if kind == mdlink.Markdown {
		var p string
		if strings.HasPrefix(key, "/") {
			p = path.Clean(key[1:])
		} else {
			p = path.Join(from.relDir, key)
		}
		if n := v.idx.byPath[p]; n != nil {
			return n, false
		}

	}
	return v.resolveName(from, strings.TrimPrefix(key, "/")), false
}

func (v *Vault) resolveName(from *note, key string) *note {
	if key == "" {
		return nil
	}
	if strings.Contains(key, "/") {
		clean := path.Clean(key)
		if n := v.idx.byPath[clean]; n != nil {
			return n
		}
		if n := v.idx.byPath[path.Join(from.relDir, key)]; n != nil {
			return n
		}
		if strings.HasPrefix(clean, "../") {
			return nil
		}

		var cands []*note
		for _, n := range v.idx.byName[path.Base(clean)] {
			if strings.HasSuffix(n.rel, "/"+clean) {
				cands = append(cands, n)
			}
		}
		return pick(from, cands)
	}
	if cands := v.idx.byName[key]; len(cands) > 0 {
		return pick(from, cands)
	}
	return pick(from, v.idx.byAlias[key])
}

func pick(from *note, cands []*note) *note {
	var best *note
	bestProx := 0
	for _, c := range cands {
		prox := proximity(from.relDir, c.relDir)
		if best == nil || better(c, prox, best, bestProx) {
			best, bestProx = c, prox
		}
	}
	return best
}

func better(a *note, aProx int, b *note, bProx int) bool {
	if a.depth != b.depth {
		return a.depth < b.depth
	}
	if aProx != bProx {
		return aProx < bProx
	}
	if a.rel != b.rel {
		return a.rel < b.rel
	}
	return a.path < b.path
}

func proximity(a, b string) int {
	if a == b {
		return 0
	}
	as, bs := splitDir(a), splitDir(b)
	common := 0
	for common < len(as) && common < len(bs) && as[common] == bs[common] {
		common++
	}
	return len(as) - common + len(bs) - common
}

func splitDir(d string) []string {
	if d == "" {
		return nil
	}
	return strings.Split(d, "/")
}

func anchorLine(t *note, l *mdlink.Link) (line int, ok bool) {
	if l.BlockID != "" {
		marker := "^" + l.BlockID
		for i := range t.lineCount() {
			s := strings.TrimRight(t.line(i), " \t")
			if strings.HasSuffix(s, marker) && (len(s) == len(marker) || s[len(s)-len(marker)-1] == ' ') {
				return i, true
			}
		}
		return 0, false
	}
	if l.Heading == "" {
		return 0, true
	}

	want := l.Heading
	if i := strings.LastIndexByte(want, '#'); i >= 0 {
		want = strings.TrimSpace(want[i+1:])
	}
	slug := mdlink.Slug(want)

	for _, h := range t.doc.Headings {
		if strings.EqualFold(h.Text, want) {
			return h.Line, true
		}
	}
	for _, h := range t.doc.Headings {
		if h.Slug == want {
			return h.Line, true
		}
	}
	for _, h := range t.doc.Headings {
		if h.Slug == slug {
			return h.Line, true
		}
	}
	return 0, false
}

func (v *Vault) resolution(from *note, l *mdlink.Link, target *note, asset bool) Resolution {
	r := Resolution{Asset: asset}
	if target != nil {
		r.Resolved = true
		r.Path = target.path
		line, ok := anchorLine(target, l)
		r.Line, r.AnchorMissing = line, !ok
		return r
	}
	if !asset && !l.External && l.Target != "" {
		r.CreatePath = v.createPath(from, l)
	}
	return r
}

func (v *Vault) createPath(from *note, l *mdlink.Link) string {
	t := strings.TrimSpace(l.Target)
	var rel string
	switch {
	case strings.HasPrefix(t, "/"):
		rel = path.Clean(t[1:])
	case l.Kind == mdlink.Markdown:
		rel = path.Join(dirOf(from.relPath), t)
	default:
		rel = path.Clean(t)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") {
		return ""
	}
	if !IsNote(rel) {
		rel += ".md"
	}
	return v.fullPath(rel)
}

func (v *Vault) fromNote(p string) *note {
	p = cleanPath(p)
	if n := v.notes[p]; n != nil {
		return n
	}
	n := &note{}
	n.setPath(v, p)
	return n
}

func (v *Vault) ResolveLink(fromPath string, l mdlink.Link) Resolution {
	v.mu.RLock()
	defer v.mu.RUnlock()
	from := v.fromNote(fromPath)
	t, asset := v.resolve(from, &l)
	return v.resolution(from, &l, t, asset)
}

func (v *Vault) Resolve(fromPath, target string) (string, bool) {
	l := mdlink.Link{Kind: mdlink.Wiki, Target: target}
	if i := strings.IndexByte(target, '#'); i >= 0 {
		l.Target, l.Heading = strings.TrimSpace(target[:i]), target[i+1:]
	}
	r := v.ResolveLink(fromPath, l)
	return r.Path, r.Resolved
}
