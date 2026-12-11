package git

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/plugin"
)

type docState struct {
	doc        plugin.Document
	repo       *repoState
	rel        string
	path       string
	tracked    bool
	base       gitstate.Text
	baseLines  []string
	baseGen    int
	fetching   bool
	hunks      []gitstate.Hunk
	marks      []gitstate.LineMark
	version    uint64
	diffGen    int
	rediff     func()
	conflicts  []gitstate.Conflict
	conflictV  uint64
	hadMarkers bool
	blame      []gitstate.BlameLine
	blameV     uint64
	blaming    bool
	pulledFrom string
	pulledV    uint64
}

func (p *Plugin) documentEvent(e plugin.DocumentEvent) {
	switch e.Kind {
	case plugin.DocumentOpened, plugin.DocumentActivated:
		if e.Kind == plugin.DocumentActivated && p.refreshTab(e.Doc, false) {
			return
		}
		p.attach(e.Doc)
		p.panel.refresh()
	case plugin.DocumentRenamed:
		delete(p.docs, e.Doc.ID())
		p.attach(e.Doc)
		p.prune()
	case plugin.DocumentChanged:
		if ds, ok := p.docState(e.Doc); ok {
			if ds.tracked && ds.rediff != nil {
				ds.rediff()
			}
			if ds.conflicted() {
				had := len(ds.conflicts) > 0
				p.scanConflicts(ds)
				if had != (len(ds.conflicts) > 0) {
					p.noteUnmarked(ds.repo)
				}
			}
		}
	case plugin.DocumentSaved:
		if ds, ok := p.docs[e.Doc.ID()]; ok && ds.repo != nil {
			p.resolveOnSave(ds)
			ds.repo.scheduleRefresh()
		}
		p.auto.noteSave(p)
	case plugin.DocumentClosed:
		delete(p.docs, e.Doc.ID())
		delete(p.diffTabs, e.Doc.ID())
		delete(p.revTabs, e.Doc.ID())
		delete(p.patches, e.Doc.ID())
		p.prune()
	}
}

func (p *Plugin) attachOpenDocuments() {
	for _, d := range p.h.Documents() {
		p.attach(d)
	}
}

func (p *Plugin) attach(d plugin.Document) {
	if d == nil || d.Untitled() || d.Path() == "" {
		return
	}
	ds, ok := p.docs[d.ID()]
	if ok && ds.path == d.Path() && ds.repo != nil && ds.repo.repo != nil && ds.rel != "" {
		return
	}
	r := p.discover(filepath.Dir(d.Path()))
	if r == nil {
		delete(p.docs, d.ID())
		return
	}
	if !ok || ds.path != d.Path() {
		ds = &docState{doc: d, path: d.Path(), baseGen: -1}
		p.docs[d.ID()] = ds
	}
	ds.repo = r
	if r.repo == nil || r.repo.Bare() {
		return
	}
	rel, inside := r.repo.Rel(d.Path())
	if !inside {
		delete(p.docs, d.ID())
		return
	}
	ds.rel = rel
	ds.rediff = p.h.Debounce(diffDelay, func() { p.diff(ds) })
	p.fetchBase(ds)
}

func (p *Plugin) statusChanged(r *repoState) {
	p.noteUnmarked(r)
	var unmerged []string
	for _, e := range r.status.Conflicts() {
		unmerged = append(unmerged, r.repo.Abs(e.Path))
	}
	gitstate.UnmergedFrom(p.h).Set(r.repo.Root(), unmerged)
	for _, ds := range p.docs {
		if ds.repo != r || ds.rel == "" {
			continue
		}
		ds.conflictV = 0
		p.scanConflicts(ds)
		if ds.baseGen != r.baseGen {
			p.fetchBase(ds)
		}
	}
	p.panel.refresh()
	p.jumpToConflict(r)
	p.keepExportsOut(r)
	p.h.Redraw()
}

const noFinalNewline = "\x00"

func comparable(lines []string, finalNewline bool) []string {
	if finalNewline || len(lines) == 0 {
		return lines
	}
	out := append([]string(nil), lines...)
	out[len(out)-1] += noFinalNewline
	return out
}

func plainLines(lines []string) (out []string, finalNewline bool) {
	n := len(lines)
	if n == 0 || !strings.HasSuffix(lines[n-1], noFinalNewline) {
		return lines, n > 0
	}
	out = append([]string(nil), lines...)
	out[n-1] = strings.TrimSuffix(out[n-1], noFinalNewline)
	return out, false
}

func contentLines(b *buffer.Buffer) []string {
	lines := gitstate.TrimCR(snapshot(b))
	if n := len(lines); n > 0 && lines[n-1] == "" {
		return lines[:n-1]
	}
	return comparable(lines, false)
}

func textOf(lines []string, crlf bool) gitstate.Text {
	t := gitstate.Text{Lines: lines, CRLF: crlf}
	if n := len(lines); n > 0 && lines[n-1] == "" {
		t.Lines, t.FinalNewline = lines[:n-1], true
	}
	return t
}

func (p *Plugin) fetchBase(ds *docState) {
	r := ds.repo
	if r == nil || r.repo == nil || ds.fetching {
		return
	}
	entry, known := r.status.Lookup(ds.rel)
	if known && (entry.Untracked() || entry.Conflict()) {
		ds.tracked, ds.hunks, ds.marks, ds.baseGen = false, nil, nil, r.baseGen
		p.scanConflicts(ds)
		return
	}
	ds.fetching = true
	gen, repo, rel := r.baseGen, r.repo, ds.rel
	plugin.Async(p.h, func() ([]byte, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return repo.Show(ctx, "", rel)
	}, func(data []byte, err error) {
		ds.fetching = false
		ds.baseGen = gen
		if err != nil {
			ds.tracked, ds.hunks, ds.marks = false, nil, nil
			p.h.Redraw()
			return
		}
		p.setBase(ds, data)
		if gen != r.baseGen {
			p.fetchBase(ds)
		}
	})
}

func (p *Plugin) setBase(ds *docState, data []byte) {
	ds.base = gitstate.SplitText(data)
	ds.tracked = !ds.base.Binary
	ds.baseLines = comparable(ds.base.Lines, ds.base.FinalNewline)
	ds.version = 0
	p.diff(ds)
}

func snapshot(b *buffer.Buffer) []string {
	lines := make([]string, b.LineCount())
	for i := range lines {
		lines[i] = b.Line(i)
	}
	return lines
}

func (p *Plugin) diff(ds *docState) {
	if !ds.tracked {
		return
	}
	b := ds.doc.Buffer()
	if ds.version == b.Version() && ds.version != 0 {
		return
	}
	ds.diffGen++
	lines := contentLines(b)
	gen, version, base, count := ds.diffGen, b.Version(), ds.baseLines, b.LineCount()
	plugin.Async(p.h, func() ([]gitstate.Hunk, error) {
		return gitstate.DiffLines(base, lines), nil
	}, func(hunks []gitstate.Hunk, _ error) {
		if gen != ds.diffGen {
			return
		}
		ds.hunks, ds.marks, ds.version = hunks, gitstate.Marks(hunks, count), version
		if b.Version() != version {
			ds.rediff()
		}
		p.h.Redraw()
	})
}

func (p *Plugin) docState(d plugin.Document) (*docState, bool) {
	if d == nil {
		return nil, false
	}
	ds, ok := p.docs[d.ID()]
	return ds, ok && ds.repo != nil && ds.repo.repo != nil && ds.rel != ""
}

func (p *Plugin) freshHunks(ds *docState) []gitstate.Hunk {
	if !ds.tracked {
		return nil
	}
	b := ds.doc.Buffer()
	if ds.version != b.Version() {
		ds.diffGen++
		lines := contentLines(b)
		ds.hunks = gitstate.DiffLines(ds.baseLines, lines)
		ds.marks, ds.version = gitstate.Marks(ds.hunks, b.LineCount()), b.Version()
	}
	return ds.hunks
}
