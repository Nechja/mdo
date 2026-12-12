package vault

import (
	"cmp"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/core/mdlink"
)

type OutLink struct {
	Link   mdlink.Link
	Target Resolution
}

type Backlink struct {
	Source      string
	SourceTitle string

	Line       int
	Start, End int

	Context string
	Link    mdlink.Link
}

type Mention struct {
	Source      string
	SourceTitle string
	Line        int
	Start, End  int
	Context     string
}

type Unresolved struct {
	Target string

	CreatePath string
	Refs       []Backlink
}

type TagCount struct {
	Tag   string
	Count int
}

type Graph struct {
	Nodes []GraphNode
	Edges []GraphEdge
}

type GraphNode struct {
	Path  string
	Title string
	Depth int
}

type GraphEdge struct {
	From, To string
}

type NoteMatch struct {
	NoteInfo
	Score int

	Text      string
	Field     MatchField
	Positions []int
}

type MatchField uint8

const (
	MatchPath MatchField = iota
	MatchTitle
	MatchAlias
)

func (v *Vault) Note(p string) (NoteInfo, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	n := v.notes[cleanPath(p)]
	if n == nil {
		return NoteInfo{}, false
	}
	return n.info(), true
}

func (v *Vault) Notes() []NoteInfo {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return infos(v.sortedNotes())
}

func infos(notes []*note) []NoteInfo {
	out := make([]NoteInfo, len(notes))
	for i, n := range notes {
		out[i] = n.info()
	}
	return out
}

func (v *Vault) Text(p string) (string, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	n := v.notes[cleanPath(p)]
	if n == nil {
		return "", false
	}
	return n.content, true
}

func (v *Vault) Headings(p string) []mdlink.Heading {
	v.mu.RLock()
	defer v.mu.RUnlock()
	n := v.notes[cleanPath(p)]
	if n == nil {
		return nil
	}
	return slices.Clone(n.doc.Headings)
}

func (v *Vault) Blocks(p string) []mdlink.Block {
	v.mu.RLock()
	defer v.mu.RUnlock()
	n := v.notes[cleanPath(p)]
	if n == nil {
		return nil
	}
	return mdlink.Blocks(n.content)
}

func (v *Vault) Outgoing(p string) []OutLink {
	v.mu.RLock()
	defer v.mu.RUnlock()
	n := v.notes[cleanPath(p)]
	if n == nil {
		return nil
	}
	links := n.fullLinks()
	out := make([]OutLink, len(links))
	for i := range links {
		l := &links[i]
		out[i] = OutLink{Link: *l, Target: v.resolution(n, l, n.out[i], !l.External && isAsset(l.Target))}
	}
	return out
}

func backlink(src *note, l *mdlink.Link) Backlink {
	return Backlink{
		Source: src.path, SourceTitle: src.title,
		Line: l.Line, Start: l.Start, End: l.End,
		Context: src.line(l.Line), Link: *l,
	}
}

func (v *Vault) Backlinks(p string) []Backlink {
	v.mu.RLock()
	defer v.mu.RUnlock()
	t := v.notes[cleanPath(p)]
	if t == nil {
		return nil
	}
	var out []Backlink
	for _, src := range sortedSet(v.idx.back[t]) {
		for i := range src.links {
			if src.out[i] == t {
				l := src.linkAt(i)
				out = append(out, backlink(src, &l))
			}
		}
	}
	return out
}

func (v *Vault) UnresolvedLinks() []Unresolved {
	v.mu.RLock()
	defer v.mu.RUnlock()
	groups := map[string]*Unresolved{}
	for _, src := range v.sortedNotes() {
		for i, r := range src.links {
			if src.out[i] != nil || r.external || r.target == "" || isAsset(r.target) {
				continue
			}
			link := src.linkAt(i)
			l := &link
			create := v.createPath(src, l)
			key := fold(create)
			if key == "" {
				key = fold(l.Target)
			}
			g := groups[key]
			if g == nil {
				g = &Unresolved{Target: trimMD(strings.TrimSpace(l.Target)), CreatePath: create}
				groups[key] = g
			}
			g.Refs = append(g.Refs, backlink(src, l))
		}
	}
	out := make([]Unresolved, 0, len(groups))
	for _, g := range groups {
		out = append(out, *g)
	}
	slices.SortFunc(out, func(a, b Unresolved) int {
		return cmp.Or(strings.Compare(fold(a.Target), fold(b.Target)), strings.Compare(a.CreatePath, b.CreatePath))
	})
	return out
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

func (v *Vault) UnlinkedMentions(p string) []Mention {
	v.mu.RLock()
	defer v.mu.RUnlock()
	t := v.notes[cleanPath(p)]
	if t == nil {
		return nil
	}
	var names []string
	for _, name := range append([]string{t.titleFold, t.base}, t.aliases...) {
		if utf8.RuneCountInString(name) >= 2 && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}

	slices.SortStableFunc(names, func(a, b string) int { return len(b) - len(a) })

	var out []Mention
	for _, src := range v.sortedNotes() {
		if src == t {
			continue
		}
		first := len(out)
		var fenced map[int]bool
		for _, name := range names {
			for from := 0; ; {
				i := foldIndex(src.content[from:], name)
				if i < 0 {
					break
				}
				start := from + i
				end := start + len(name)
				from = end
				if r, _ := utf8.DecodeLastRuneInString(src.content[:start]); start > 0 && isWordRune(r) {
					continue
				}
				if r, _ := utf8.DecodeRuneInString(src.content[end:]); end < len(src.content) && isWordRune(r) {
					continue
				}
				line := src.lineAt(start)
				if fm := src.doc.FrontMatter; fm.Present && line <= fm.EndLine {
					continue
				}
				col := start - int(src.lineOff[line])
				m := Mention{Source: src.path, SourceTitle: src.title, Line: line, Start: col, End: col + len(name), Context: src.line(line)}
				if m.End > len(m.Context) || overlapsLink(src, m) || overlapsTag(src, m) || overlapsMention(out[first:], m) {
					continue
				}
				if fenced == nil {
					fenced = mdlink.InertLines(src.content)
				}
				if fenced[line] || mdlink.InertAt(m.Context, m.Start) {
					continue
				}
				out = append(out, m)
			}
		}
		slices.SortFunc(out[first:], func(a, b Mention) int {
			return cmp.Or(cmp.Compare(a.Line, b.Line), cmp.Compare(a.Start, b.Start))
		})
	}
	return out
}

func overlapsLink(src *note, m Mention) bool {
	line := int32(m.Line)
	lo := sort.Search(len(src.links), func(i int) bool { return src.links[i].line >= line })
	for _, l := range src.links[lo:] {
		if l.line != line {
			break
		}
		if int32(m.Start) < l.end && l.start < int32(m.End) {
			return true
		}
	}
	return false
}

func overlapsTag(src *note, m Mention) bool {
	_, ok := src.doc.TagAt(m.Line, m.Start)
	return ok
}

func overlapsMention(have []Mention, m Mention) bool {
	for _, h := range have {
		if h.Line == m.Line && m.Start < h.End && h.Start < m.End {
			return true
		}
	}
	return false
}

func (v *Vault) Tags() []TagCount {
	v.mu.RLock()
	defer v.mu.RUnlock()
	counts := map[string]*TagCount{}
	notes := v.sortedNotes()
	for _, n := range notes {
		for i, key := range n.tagsFold {
			if counts[key] == nil {
				counts[key] = &TagCount{Tag: n.tags[i]}
			}
		}
	}
	for _, n := range notes {
		seen := map[string]bool{}
		for _, key := range n.tagsFold {
			for prefix := key; ; {
				if c := counts[prefix]; c != nil && !seen[prefix] {
					seen[prefix] = true
					c.Count++
				}
				slash := strings.LastIndexByte(prefix, '/')
				if slash < 0 {
					break
				}
				prefix = prefix[:slash]
			}
		}
	}
	out := make([]TagCount, 0, len(counts))
	for _, c := range counts {
		out = append(out, *c)
	}
	slices.SortFunc(out, func(a, b TagCount) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), strings.Compare(fold(a.Tag), fold(b.Tag)), strings.Compare(a.Tag, b.Tag))
	})
	return out
}

func (n *note) hasTag(tagFold string) bool {
	for _, t := range n.tagsFold {
		if t == tagFold || (len(t) > len(tagFold) && t[len(tagFold)] == '/' && strings.HasPrefix(t, tagFold)) {
			return true
		}
	}
	return false
}

func (v *Vault) NotesWithTag(tag string) []NoteInfo {
	key := fold(strings.Trim(strings.TrimPrefix(strings.TrimSpace(tag), "#"), "/"))
	v.mu.RLock()
	defer v.mu.RUnlock()
	var out []NoteInfo
	for _, n := range v.sortedNotes() {
		if n.hasTag(key) {
			out = append(out, n.info())
		}
	}
	return out
}

func (v *Vault) Orphans() []NoteInfo {
	v.mu.RLock()
	defer v.mu.RUnlock()
	var out []NoteInfo
	for _, n := range v.sortedNotes() {
		if len(v.idx.back[n]) == 0 {
			out = append(out, n.info())
		}
	}
	return out
}

func (v *Vault) neighbours(n *note) []*note {
	var out []*note
	for _, t := range n.out {
		if t != nil && t != n && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	for _, src := range v.idx.back[n] {
		if !slices.Contains(out, src) {
			out = append(out, src)
		}
	}
	return out
}

func (v *Vault) LocalGraph(p string, depth int) Graph {
	v.mu.RLock()
	defer v.mu.RUnlock()
	var g Graph
	centre := v.notes[cleanPath(p)]
	if centre == nil {
		return g
	}
	dist := map[*note]int{centre: 0}
	frontier := []*note{centre}
	for d := 1; len(frontier) > 0 && (depth < 0 || d <= depth); d++ {
		var next []*note
		for _, n := range frontier {
			for _, nb := range v.neighbours(n) {
				if _, seen := dist[nb]; !seen {
					dist[nb] = d
					next = append(next, nb)
				}
			}
		}
		frontier = next
	}
	for n, d := range dist {
		g.Nodes = append(g.Nodes, GraphNode{Path: n.path, Title: n.title, Depth: d})
		var seen []*note
		for _, t := range n.out {
			if _, in := dist[t]; t != nil && t != n && in && !slices.Contains(seen, t) {
				seen = append(seen, t)
				g.Edges = append(g.Edges, GraphEdge{From: n.path, To: t.path})
			}
		}
	}
	slices.SortFunc(g.Nodes, func(a, b GraphNode) int {
		return cmp.Or(cmp.Compare(a.Depth, b.Depth), strings.Compare(a.Path, b.Path))
	})
	slices.SortFunc(g.Edges, func(a, b GraphEdge) int {
		return cmp.Or(strings.Compare(a.From, b.From), strings.Compare(a.To, b.To))
	})
	return g
}

func (v *Vault) FindNotes(query string, limit int) []NoteMatch {
	v.mu.RLock()
	defer v.mu.RUnlock()
	notes := v.sortedNotes()
	if strings.TrimSpace(query) == "" {
		slices.SortStableFunc(notes, func(a, b *note) int { return b.modTime.Compare(a.modTime) })
		if limit > 0 && limit < len(notes) {
			notes = notes[:limit]
		}
		out := make([]NoteMatch, len(notes))
		for i, n := range notes {
			out[i] = NoteMatch{NoteInfo: n.info(), Text: n.relPath, Field: MatchPath}
		}
		return out
	}

	type cand struct {
		n     *note
		field MatchField
	}
	texts := make([]string, 0, len(notes)*2)
	cands := make([]cand, 0, len(notes)*2)
	for _, n := range notes {
		texts = append(texts, n.relPath)
		cands = append(cands, cand{n, MatchPath})
		if n.titleFold != n.base {
			texts = append(texts, n.title)
			cands = append(cands, cand{n, MatchTitle})
		}
		for _, a := range n.doc.FrontMatter.Aliases {
			texts = append(texts, a)
			cands = append(cands, cand{n, MatchAlias})
		}
	}

	fetch := 0
	if limit > 0 {
		fetch = limit * 4
	}
	var out []NoteMatch
	seen := map[*note]bool{}
	for _, r := range fuzzy.RankN(query, texts, fetch) {
		c := cands[r.Index]
		if seen[c.n] {
			continue
		}
		seen[c.n] = true
		out = append(out, NoteMatch{NoteInfo: c.n.info(), Score: r.Score, Text: r.Text, Field: c.field, Positions: r.Positions})
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out
}
