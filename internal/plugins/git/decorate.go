package git

import (
	"path/filepath"

	"context"
	"mdoffice/internal/ui/draw"
	"time"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

type conflictTag struct{ line int }

type conflictChoice struct{ line, choice int }

var (
	roleAdded     = theme.GitAdded
	roleModified  = theme.GitModified
	roleDeleted   = theme.GitDeleted
	roleConflict  = theme.GitConflict
	roleUntracked = theme.GitUntracked
)

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	ds, ok := p.docs[d.ID()]
	if !ok {
		var out plugin.LineDecorations
		if t, isDiff := p.diffTabs[d.ID()]; isDiff {
			out = p.decorateDiffTab(t, d, line)
		}
		if p.isPatch(d) {
			p.decoratePatch(d, line, &out)
		}
		return out
	}
	var out plugin.LineDecorations
	if p.isPatch(d) {
		p.decoratePatch(d, line, &out)
	}
	if line < len(ds.marks) && !p.notesOnly() {
		switch ds.marks[line] {
		case gitstate.MarkAdded:
			out.Gutter = append(out.Gutter, plugin.GutterMark{Glyph: p.h.Icons().Glyph(icons.Stripe), Role: roleAdded})
		case gitstate.MarkModified:
			out.Gutter = append(out.Gutter, plugin.GutterMark{Glyph: p.h.Icons().Glyph(icons.Stripe), Role: roleModified})
		case gitstate.MarkDeleted:
			out.Gutter = append(out.Gutter, plugin.GutterMark{Glyph: p.h.Icons().Glyph(icons.Overline), Role: roleDeleted})
		}
	}
	if len(ds.conflicts) > 0 {
		p.decorateConflict(ds, line, &out)
	}
	if p.blameOn && line == d.Buffer().Cursor().Line {
		if note := p.blameNote(ds, line); note != "" {
			out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: note, Role: theme.TextMuted})
		}
	}
	return out
}

func (p *Plugin) decorateConflict(ds *docState, line int, out *plugin.LineDecorations) {
	c, ok := gitstate.ConflictAt(ds.conflicts, line)
	if !ok {
		return
	}
	text := ds.doc.Buffer().Line(line)
	out.Gutter = append(out.Gutter, plugin.GutterMark{Glyph: p.h.Icons().Glyph(icons.Stripe), Role: roleConflict})
	switch line {
	case c.Start:
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: 0, End: len(text), Role: theme.DiagError, Priority: plugin.LayerError, Tag: conflictTag{line}})
		for i, label := range []string{"Accept Current", "Accept Incoming", "Accept Both"} {
			if i > 0 {
				out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: " · ", Role: theme.TextMuted, Joined: true})
			}
			out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: label, Role: theme.MDLinkText, Joined: i > 0, Tag: conflictChoice{line: line, choice: i}})
		}
		out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: "  (click or " + p.keyHint("git.conflict-resolve") + ")", Role: theme.TextMuted, Joined: true})
	case c.Separator, c.End, c.Base:
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: 0, End: len(text), Role: theme.DiagError, Priority: plugin.LayerError, Tag: conflictTag{line}})
	}
}

func (p *Plugin) keyHint(command string) string {
	if k := p.h.CommandKeys(command); k != "" {
		return k
	}
	return "right-click"
}

func (p *Plugin) click(e plugin.ClickEvent) bool {
	for _, tag := range e.Tags {
		if c, ok := tag.(conflictChoice); ok {
			p.later(func() {
				p.accept(e.Doc, c.line, c.choice)
				p.h.FocusEditor()
			})
			return true
		}
		if t, ok := tag.(conflictTag); ok && e.Clicks == 1 && !e.Shift && !e.Ctrl && !e.Alt {
			p.h.RevealPosition(e.Doc, e.Pos)
			p.later(func() { p.resolvePicker(e.Doc, t.line) })
			return true
		}
	}
	return false
}

func (p *Plugin) scanConflicts(ds *docState) {
	b := ds.doc.Buffer()
	if ds.conflictV == b.Version() && ds.conflictV != 0 {
		return
	}
	ds.conflictV = b.Version()
	entry, ok := ds.repo.status.Lookup(ds.rel)
	if !ok || !entry.Conflict() {
		ds.conflicts = nil
		return
	}
	ds.conflicts = gitstate.FindConflicts(snapshot(b))
	ds.hadMarkers = ds.hadMarkers || len(ds.conflicts) > 0
}

func (p *Plugin) cursorMoved(d plugin.Document) {
	if !p.blameOn {
		return
	}
	if ds, ok := p.docState(d); ok {
		p.ensureBlame(ds)
	}
}

func (p *Plugin) blameNote(ds *docState, line int) string {
	p.ensureBlame(ds)
	if ds.blameV != ds.doc.Buffer().Version() || line >= len(ds.blame) {
		return ""
	}
	c := ds.blame[line].Commit
	if c == nil {
		return ""
	}
	if c.Uncommitted() {
		return "You · uncommitted change"
	}
	return c.Author + ", " + gitstate.Ago(p.now(), c.When) + " · " + c.Subject
}

func (p *Plugin) ensureBlame(ds *docState) {
	b := ds.doc.Buffer()
	if ds.blaming || ds.blameV == b.Version() || ds.repo == nil || ds.repo.repo == nil {
		return
	}
	entry, known := ds.repo.status.Lookup(ds.rel)
	if known && entry.Untracked() {
		return
	}
	ds.blaming = true
	version, content, repo, rel := b.Version(), b.Bytes(), ds.repo.repo, ds.rel
	plugin.Async(p.h, func() ([]gitstate.BlameLine, error) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		return repo.Blame(ctx, rel, content)
	}, func(lines []gitstate.BlameLine, err error) {
		ds.blaming = false
		if err != nil {
			ds.blame, ds.blameV = nil, version
			return
		}
		ds.blame, ds.blameV = lines, version
		p.h.Redraw()
	})
}

func (p *Plugin) hover(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
	if !p.blameOn {
		return plugin.Hover{}, false
	}
	ds, ok := p.docState(d)
	if !ok || ds.blameV != d.Buffer().Version() || pos.Line >= len(ds.blame) {
		return plugin.Hover{}, false
	}
	c := ds.blame[pos.Line].Commit
	if c == nil {
		return plugin.Hover{}, false
	}
	line := d.Buffer().Line(pos.Line)
	r := buffer.Range{Start: buffer.Pos{Line: pos.Line}, End: buffer.Pos{Line: pos.Line, Col: len(line)}}
	if c.Uncommitted() {
		return plugin.Hover{Range: r, Title: "Blame", Lines: []string{"Not committed yet"}}, true
	}
	lines := []string{
		c.Short + " · " + c.Author + " <" + c.Email + ">",
		c.When.Local().Format("2006-01-02 15:04") + " (" + gitstate.Ago(p.now(), c.When) + ")",
		"",
		c.Subject,
		"",
		"Right-click › Show This Commit to open its changes",
	}
	return plugin.Hover{Range: r, Title: "Blame", Lines: lines}, true
}

func (p *Plugin) toggleBlame() {
	if _, ok := p.requireWorkTree(); !ok {
		return
	}
	p.blameOn = !p.blameOn
	if p.blameOn {
		if ds, ok := p.docState(p.h.ActiveDocument()); ok {
			p.ensureBlame(ds)
		}
		p.h.SetStatusMessage("Blame on: the cursor line shows who last changed it; hover a line for details")
	} else {
		p.h.SetStatusMessage("Blame off")
	}
	p.h.Redraw()
}

func (conflictTag) PlainClick() bool { return true }

func (p *Plugin) gutterClick(c plugin.GutterClick) bool {
	if c.Button != draw.ButtonLeft || c.Clicks != 1 {
		return false
	}
	ds, ok := p.docState(c.Doc)
	if !ok {
		return false
	}
	if _, inConflict := conflictAt(ds, c.Line); inConflict {
		p.h.RevealPosition(c.Doc, buffer.Pos{Line: c.Line})
		p.later(func() { p.resolvePicker(c.Doc, c.Line) })
		return true
	}
	if c.Line >= len(ds.marks) || ds.marks[c.Line] == gitstate.NoMark || !p.gitTools() {
		return false
	}
	p.later(func() { p.peekAt(c.Doc, c.Line) })
	return true
}

func treeRole(s gitstate.FileState) theme.Role {
	switch s {
	case gitstate.Added:
		return theme.GitAdded
	case gitstate.Deleted:
		return theme.GitDeleted
	case gitstate.Untrack:
		return theme.GitUntracked
	case gitstate.Conflicted:
		return theme.GitConflict
	}
	return theme.GitModified
}

func (p *Plugin) treeBadges() map[string]plugin.TreeBadge {
	var out map[string]plugin.TreeBadge
	if p.notesOnly() {
		return nil
	}
	for _, r := range p.repos {
		if r.repo == nil || r.repo.Bare() || !r.loaded {
			continue
		}
		if r.badgesGen != r.statusSeq || r.badges == nil {
			r.badges = make(map[string]plugin.TreeBadge, len(r.status.Entries))
			for _, e := range r.status.Entries {
				if s := e.State(); s != gitstate.Clean {
					r.badges[filepath.ToSlash(r.repo.Abs(e.Path))] = plugin.TreeBadge{Letter: s.Letter(), Role: treeRole(s)}
				}
			}
			r.badgesGen = r.statusSeq
		}
		if out == nil {
			out = make(map[string]plugin.TreeBadge)
		}
		for k, v := range r.badges {
			out[k] = v
		}
	}
	return out
}
