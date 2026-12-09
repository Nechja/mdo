package vault

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/mdlink"
)

type TextEdit struct {
	Line       int
	Start, End int
	NewText    string
}

type FileEdit struct {
	Path  string
	Edits []TextEdit
}

func ApplyEdits(content string, edits []TextEdit) string {
	if len(edits) == 0 {
		return content
	}
	starts := []int{0}
	for i := 0; i < len(content); i++ {
		if content[i] == '\n' {
			starts = append(starts, i+1)
		}
	}
	sorted := slices.Clone(edits)
	slices.SortFunc(sorted, func(a, b TextEdit) int { return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Start, b.Start)) })
	var b strings.Builder
	pos := 0
	for _, e := range sorted {
		if e.Line < 0 || e.Line >= len(starts) {
			continue
		}
		s, end := starts[e.Line]+e.Start, starts[e.Line]+e.End
		if s < pos || end < s || end > len(content) {
			continue
		}
		b.WriteString(content[pos:s])
		b.WriteString(e.NewText)
		pos = end
	}
	b.WriteString(content[pos:])
	return b.String()
}

func relLink(fromDir, to string) string {
	fs, ts := splitDir(fromDir), strings.Split(to, "/")
	common := 0
	for common < len(fs) && common < len(ts)-1 && fs[common] == ts[common] {
		common++
	}
	return strings.Repeat("../", len(fs)-common) + strings.Join(ts[common:], "/")
}

func (v *Vault) RenameNote(oldPath, newPath string) []FileEdit {
	oldPath, newPath = cleanPath(oldPath), cleanPath(newPath)
	v.mu.RLock()
	defer v.mu.RUnlock()
	old := v.notes[oldPath]
	if old == nil || !IsNote(newPath) {
		return nil
	}
	newRel := v.relOf(newPath)
	newNoExt := trimMD(newRel)
	newBase := path.Base(newNoExt)
	newDir := dirOf(newRel)
	moved := fold(newDir) != old.relDir

	ambiguous := false
	for _, other := range v.byName[fold(newBase)] {
		if other != old {
			ambiguous = true
		}
	}

	relAfter := func(n *note) string {
		if n == old {
			return newRel
		}
		return n.relPath
	}

	sources := sortedSet(v.back[old])
	if !slices.Contains(sources, old) {
		sources = append(sources, old)
	}
	edits := map[*note][]TextEdit{}
	for _, src := range sources {
		rewritten := map[string]bool{}
		links := src.fullLinks()
		for i := range links {
			l := &links[i]
			t := src.out[i]
			if t == nil || l.Target == "" {
				continue
			}
			if l.Ref != "" {
				if (t == old || (src == old && moved)) && !rewritten[l.Ref] {
					rewritten[l.Ref] = true
					if edit, ok := definitionEdit(src, l, dirOf(relAfter(src)), relAfter(t)); ok {
						edits[src] = append(edits[src], edit)
					}
				}
				continue
			}
			line := src.line(l.Line)
			if l.TargetEnd > len(line) || l.TargetStart > l.TargetEnd {
				continue
			}
			raw := line[l.TargetStart:l.TargetEnd]
			var replacement string
			switch {
			case l.Kind == mdlink.Wiki && t == old:
				rawNoExt := trimMD(raw)
				qualified := strings.Contains(raw, "/")
				if !qualified && fold(rawNoExt) != old.base {

					continue
				}
				switch {
				case qualified || ambiguous:
					replacement = newNoExt
				case fold(rawNoExt) == fold(newBase):

					continue
				default:
					replacement = newBase
				}
				replacement += raw[len(rawNoExt):]
				if !wikiTargetSafe(replacement) {
					edits[src] = append(edits[src], TextEdit{Line: l.Line, Start: l.Start, End: l.End, NewText: wikiAsMarkdown(l, path.Base(newNoExt), relLink(dirOf(relAfter(src)), newRel))})
					continue
				}
			case l.Kind == mdlink.Markdown && (t == old || (src == old && moved)):
				replacement = rewriteDest(l, raw, line, dirOf(relAfter(src)), relAfter(t))
			default:
				continue
			}
			if replacement != raw {
				edits[src] = append(edits[src], TextEdit{Line: l.Line, Start: l.TargetStart, End: l.TargetEnd, NewText: replacement})
			}
		}
	}

	if ambiguous {

		ghost := &note{}
		ghost.setPath(v, newPath)
		key := fold(newBase)
		cands := []*note{ghost}
		for _, other := range v.byName[key] {
			if other != old {
				cands = append(cands, other)
			}
		}
		for _, other := range cands[1:] {
			srcs := sortedSet(v.back[other])
			srcs = append(srcs, other)
			for _, src := range srcs {
				from := src
				if src == old {
					from = ghost
				}
				if pick(from, cands) == other {
					continue
				}
				links := src.fullLinks()
				for i := range links {
					l := &links[i]
					if src.out[i] != other || l.Kind != mdlink.Wiki {
						continue
					}
					line := src.line(l.Line)
					if l.TargetEnd > len(line) || l.TargetStart > l.TargetEnd {
						continue
					}
					raw := line[l.TargetStart:l.TargetEnd]
					rawNoExt := trimMD(raw)
					if strings.Contains(raw, "/") || fold(rawNoExt) != key {
						continue
					}
					edits[src] = append(edits[src], TextEdit{
						Line: l.Line, Start: l.TargetStart, End: l.TargetEnd,
						NewText: trimMD(other.relPath) + raw[len(rawNoExt):],
					})
				}
			}
		}
	}

	out := make([]FileEdit, 0, len(edits))
	for src, es := range edits {
		slices.SortFunc(es, func(a, b TextEdit) int { return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Start, b.Start)) })
		out = append(out, FileEdit{Path: src.path, Edits: es})
	}
	slices.SortFunc(out, func(a, b FileEdit) int { return strings.Compare(a.Path, b.Path) })
	if len(out) == 0 {
		return nil
	}
	return out
}

func wikiTargetSafe(target string) bool {
	return !strings.ContainsAny(target, "[]|#")
}

var linkTextEscaper = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`)

func wikiAsMarkdown(l *mdlink.Link, name, dest string) string {
	text := l.Text
	if text == "" || text == l.Target {
		text = name
		if l.Heading != "" {
			text += " > " + l.Heading
		}
	}
	dest = mdlink.EncodeDest(dest)
	switch {
	case l.BlockID != "":
		dest += "#^" + l.BlockID
	case l.Heading != "":
		dest += "#" + mdlink.Slug(l.Heading)
	}
	out := "[" + linkTextEscaper.Replace(text) + "](" + dest + ")"
	if l.Embed {
		out = "!" + out
	}
	return out
}

func definitionEdit(src *note, l *mdlink.Link, srcDir, toRel string) (TextEdit, bool) {
	def, ok := src.doc.Refs[l.Ref]
	line := src.line(def.Line)
	if !ok || def.End > len(line) || def.Start > def.End {
		return TextEdit{}, false
	}
	end := def.End
	if hash := strings.IndexByte(line[def.Start:def.End], '#'); hash >= 0 {
		end = def.Start + hash
	}
	raw := line[def.Start:end]
	at := *l
	at.TargetStart = def.Start
	replacement := rewriteDest(&at, raw, line, srcDir, toRel)
	return TextEdit{Line: def.Line, Start: def.Start, End: end, NewText: replacement}, replacement != raw
}

func rewriteDest(l *mdlink.Link, raw, line, srcDir, toRel string) string {
	var dest string
	switch {
	case strings.HasPrefix(l.Target, "/"):
		dest = "/" + toRel
	default:
		dest = relLink(srcDir, toRel)
		if strings.HasPrefix(l.Target, "./") && !strings.HasPrefix(dest, "../") {
			dest = "./" + dest
		}
	}
	if !IsNote(l.Target) {
		dest = trimMD(dest)
	}
	angle := l.TargetStart > 0 && line[l.TargetStart-1] == '<'
	if !angle {
		dest = mdlink.EncodeDest(dest)
	}
	return dest
}
