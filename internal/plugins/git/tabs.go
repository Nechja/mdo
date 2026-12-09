package git

import (
	"path"
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	foldMinRun   = 8
	foldKeep     = 2
	diffTabKey   = "git-diff\x00"
	revisionKind = "git-rev\x00"
)

type unified struct {
	lines []string
	words map[int][]gitstate.Span
	folds []plugin.FoldRange
}

func unifiedDiff(oldName, newName string, old, cur []string) unified {
	u := unified{words: map[int][]gitstate.Span{}}
	u.lines = append(u.lines, "--- a/"+oldName, "+++ b/"+newName)
	hunks := gitstate.DiffLines(old, cur)
	if len(hunks) == 0 {
		return u
	}
	u.lines = append(u.lines, "@@ -1,"+strconv.Itoa(len(old))+" +1,"+strconv.Itoa(len(cur))+" @@")
	ai, bi := 0, 0
	same := func(until int) {
		start := len(u.lines)
		for ; bi < until; ai, bi = ai+1, bi+1 {
			u.lines = append(u.lines, " "+cur[bi])
		}
		if run := len(u.lines) - start; run >= foldMinRun {
			u.folds = append(u.folds, plugin.FoldRange{Start: start + foldKeep - 1, End: len(u.lines) - 1 - foldKeep})
		}
	}
	for _, h := range hunks {
		same(h.NewStart)
		first := len(u.lines)
		for i := range h.OldCount {
			u.lines = append(u.lines, "-"+old[h.OldStart+i])
		}
		added := len(u.lines)
		for i := range h.NewCount {
			u.lines = append(u.lines, "+"+cur[h.NewStart+i])
		}
		for i := 0; i < min(h.OldCount, h.NewCount); i++ {
			o, c := old[h.OldStart+i], cur[h.NewStart+i]
			if len(o)+len(c) > 4000 {
				continue
			}
			os, cs := gitstate.WordDiff(o, c)
			u.words[first+i], u.words[added+i] = shift(os), shift(cs)
		}
		ai, bi = h.OldStart+h.OldCount, h.NewStart+h.NewCount
	}
	same(len(cur))
	return u
}

func shift(spans []gitstate.Span) []gitstate.Span {
	out := make([]gitstate.Span, len(spans))
	for i, s := range spans {
		out[i] = gitstate.Span{Start: s.Start + 1, End: s.End + 1}
	}
	return out
}

type diffTab struct {
	u   unified
	tab tabState
}

type revTab struct {
	tab tabState
}

type tabState struct {
	key     string
	req     diffRequest
	stamp   string
	loading string
}

func (p *Plugin) tabStamp(req diffRequest) string {
	if req.repo == nil {
		return ""
	}
	s := itoa(req.repo.statusSeq)
	if ds := p.liveSource(req); ds != nil && !req.staged {
		s += "/" + strconv.FormatUint(ds.doc.Buffer().Version(), 10)
	}
	return s
}

func (p *Plugin) liveSource(req diffRequest) *docState {
	if req.src != nil && req.src.doc != nil && p.docs[req.src.doc.ID()] == req.src {
		return req.src
	}
	return nil
}

func (p *Plugin) rebuild(req diffRequest) diffRequest {
	if req.src == nil || req.repo == nil {
		return req
	}
	entry, _ := req.repo.status.Lookup(req.src.rel)
	next := p.entryRequest(req.repo, entry, req.src.rel, req.staged)
	next.title, next.src, next.staged, next.line = req.title, req.src, req.staged, req.line
	if ds := p.liveSource(req); ds != nil && !req.staged {
		next.current, next.fromDisk = gitstate.TrimCR(snapshot(ds.doc.Buffer())), false
	}
	return next
}

func (p *Plugin) refreshTab(d plugin.Document, force bool) bool {
	if d == nil {
		return false
	}
	var st *tabState
	if t, ok := p.diffTabs[d.ID()]; ok {
		st = &t.tab
	} else if t, ok := p.revTabs[d.ID()]; ok {
		st = &t.tab
		if !force && st.req.newRev != headRev {
			return true
		}
	} else {
		return false
	}
	stamp := p.tabStamp(st.req)
	if !force && (stamp == st.stamp || stamp == st.loading) {
		return true
	}
	if st.req.repo == nil {
		return true
	}
	st.loading = stamp
	next := p.rebuild(st.req)
	next.asTab, next.refresh = !next.plain, true
	p.openDiff(st.req.repo, next)
	return true
}

func (p *Plugin) settle(key string) {
	for _, t := range p.diffTabs {
		if t.tab.key == key {
			t.tab.loading = ""
		}
	}
	for _, t := range p.revTabs {
		if t.tab.key == key {
			t.tab.loading = ""
		}
	}
}

func (p *Plugin) showVirtual(v plugin.VirtualDocument, refresh bool) plugin.Document {
	var at buffer.Pos
	if refresh {
		a := p.h.ActiveDocument()
		if a == nil || p.h.VirtualKey(a) != v.Key {
			p.settle(v.Key)
			return nil
		}
		at = a.Buffer().Cursor()
	}
	d := p.h.OpenVirtualDocument(v)
	if d == nil {
		return nil
	}
	if refresh {
		pos := d.Buffer().Clamp(buffer.Pos{Line: at.Line, Col: at.Col})
		d.Buffer().SetSelection(buffer.Selection{Anchor: pos, Head: pos})
	}
	return d
}

func (p *Plugin) openDiffTab(req diffRequest, res diffResult) {
	name := req.newPath
	if name == "" {
		name = req.oldPath
	}
	label := "Changes"
	switch {
	case req.oldRev != "" && req.newRev != "" && req.newRev != headRev:
		label = shortRev(req.newRev)
	case !req.fromDisk && req.current == nil:
		label = "Staged"
	}
	title := path.Base(name) + " · " + label
	var u unified
	if res.binary {
		u = unified{lines: []string{"--- a/" + req.oldPath, "+++ b/" + name, "Binary files differ"}}
	} else {
		u = unifiedDiff(nonEmpty(req.oldPath, name), name, res.old.Lines, res.cur.Lines)
	}
	key := diffTabKey + repoRoot(req.repo) + "\x00" + req.title
	d := p.showVirtual(plugin.VirtualDocument{
		Key: key, Name: title, Content: strings.Join(u.lines, "\n") + "\n", LanguageHint: name + ".diff",
	}, req.refresh)
	if d == nil {
		return
	}
	req.refresh = false
	p.diffTabs[d.ID()] = &diffTab{u: u, tab: tabState{key: key, req: req, stamp: req.stamp}}
	p.h.Redraw()
}

func repoRoot(r *repoState) string {
	if r == nil {
		return ""
	}
	return r.repo.Root()
}

func nonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func shortRev(rev string) string {
	if len(rev) > 7 && !strings.ContainsAny(rev, "^~:") {
		return rev[:7]
	}
	return rev
}

func (p *Plugin) openRevisionTab(req diffRequest, res diffResult) {
	if res.binary {
		p.h.Toast(plugin.ToastInfo, req.newPath+" is a binary file at that revision.")
		return
	}
	content := strings.Join(res.cur.Lines, "\n")
	if res.cur.FinalNewline {
		content += "\n"
	}
	key := revisionKind + req.key
	d := p.showVirtual(plugin.VirtualDocument{
		Key: key, Name: path.Base(req.newPath) + " @ " + shortRev(revLabel(req.title)), Content: content, LanguageHint: req.newPath,
	}, req.refresh)
	if d != nil && req.repo != nil {
		req.refresh = false
		p.revTabs[d.ID()] = &revTab{tab: tabState{key: key, req: req, stamp: req.stamp}}
	}
}

func revLabel(title string) string {
	if i := strings.LastIndex(title, " @ "); i >= 0 {
		return title[i+3:]
	}
	return title
}

func (p *Plugin) decorateDiffTab(t *diffTab, d plugin.Document, line int) plugin.LineDecorations {
	spans, ok := t.u.words[line]
	if !ok {
		return plugin.LineDecorations{}
	}
	text := d.Buffer().Line(line)
	role := theme.CodeInserted
	if strings.HasPrefix(text, "-") {
		role = theme.CodeDeleted
	}
	st := draw.Style{Attr: draw.Reverse | draw.Bold}
	var out plugin.LineDecorations
	for _, s := range spans {
		if s.End <= len(text) {
			out.Spans = append(out.Spans, plugin.SpanDecoration{Start: s.Start, End: s.End, Role: role, Style: &st, KeepForeground: true, Priority: plugin.LayerMarkup + 1})
		}
	}
	return out
}

func (p *Plugin) foldDiffTab(d plugin.Document) []plugin.FoldRange {
	if t, ok := p.diffTabs[d.ID()]; ok {
		return t.u.folds
	}
	return nil
}
