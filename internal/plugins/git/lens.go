package git

import (
	"strings"

	"mdoffice/internal/core/gitstate"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

type conflictSide int

const (
	sideYours conflictSide = iota
	sideTheirs
	sideBoth
)

const lensKeyOrder = 70

var sideKeys = map[string]conflictSide{"k": sideYours, "u": sideTheirs, "b": sideTheirs, "a": sideBoth}

var sideLabels = []string{"Keep Yours", "Use Theirs", "Keep Both"}

func (ds *docState) conflicted() bool {
	if ds.repo == nil || ds.rel == "" {
		return false
	}
	e, ok := ds.repo.status.Lookup(ds.rel)
	return ok && e.Conflict()
}

func (p *Plugin) resolution(r *repoState, s conflictSide) gitstate.Resolution {
	yours, theirs := r.operation.Sides()
	switch s {
	case sideYours:
		return yours
	case sideTheirs:
		return theirs
	}
	return gitstate.AcceptBoth
}

func (p *Plugin) sideLabels(r *repoState, c gitstate.Conflict) (yours, theirs string) {
	if !r.operation.Active() {
		return markerLabel("yours", c.Current, p.branchName(r)), markerLabel("theirs", c.Incoming, "")
	}
	return r.operation.YoursLabel(p.branchName(r)), r.operation.TheirsLabel()
}

func markerLabel(side, label, fallback string) string {
	if label == "" || label == "HEAD" {
		label = fallback
	}
	switch {
	case label == "":
		return side
	case strings.Contains(strings.ToLower(label), "your"):
		return label
	}
	return side + " (" + label + ")"
}

func (p *Plugin) blockLabels(r *repoState, c gitstate.Conflict) (top, bottom string) {
	yours, theirs := p.sideLabels(r, c)
	if p.resolution(r, sideYours) == gitstate.AcceptCurrent {
		return yours, theirs
	}
	return theirs, yours
}

const compactLensWidth = 100

var compactLabels = []string{"k yours", "u theirs", "a both"}

func (p *Plugin) conflictCommand(id, title string, s conflictSide, keywords ...string) {
	p.h.AddCommand(plugin.Command{ID: id, Title: title, Category: category, Keywords: append(keywords, "conflict", "resolve"), Scope: plugin.ScopeEditor, Enabled: p.activeConflicted, Run: func() {
		if d := p.h.ActiveDocument(); d != nil {
			p.acceptSide(d, p.conflictLineFrom(d), s)
		}
	}})
}

func (p *Plugin) acceptSide(d plugin.Document, line int, s conflictSide) {
	ds, ok := p.docState(d)
	if !ok {
		return
	}
	p.accept(d, line, int(p.resolution(ds.repo, s)))
}

func markerLine(c gitstate.Conflict, line int) bool {
	return line == c.Start || line == c.Separator || line == c.End || c.Base >= 0 && line == c.Base
}

func (p *Plugin) decorateConflict(ds *docState, line int, out *plugin.LineDecorations) {
	c, ok := gitstate.ConflictAt(ds.conflicts, line)
	if !ok {
		return
	}
	text := ds.doc.Buffer().Line(line)
	out.Gutter = append(out.Gutter, plugin.GutterMark{Glyph: p.h.Icons().Glyph(icons.Stripe), Role: roleConflict})
	if !markerLine(c, line) {
		return
	}
	out.Spans = append(out.Spans, plugin.SpanDecoration{Start: 0, End: len(text), Role: theme.DiagError, Priority: plugin.LayerError, Tag: conflictTag{line}})
	top, bottom := p.blockLabels(ds.repo, c)
	switch line {
	case c.Start:
		labels, hint := sideLabels, "  ("+p.keyHintFor()+") · "
		if w, _ := p.h.ScreenSize(); w > 0 && w < compactLensWidth {
			labels, hint = compactLabels, " · "
		}
		for i, label := range labels {
			if i > 0 {
				out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: " · ", Role: theme.TextMuted, Joined: true})
			}
			choice := int(p.resolution(ds.repo, conflictSide(i)))
			out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: label, Role: theme.MDLinkText, Joined: i > 0, Tag: conflictChoice{line: line, choice: choice}})
		}
		out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: hint + top, Role: theme.TextMuted, Joined: true})
		if tool, ok := gitstate.LockfileTool(ds.rel); ok && len(ds.conflicts) > 0 && ds.conflicts[0].Start == line {
			out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: " · lockfile: pick a whole side, then run " + tool, Role: theme.DiagWarning, Joined: true})
		}
	case c.End:
		out.EndOfLine = append(out.EndOfLine, plugin.Annotation{Text: bottom, Role: theme.TextMuted})
	}
}

func (p *Plugin) keyHintFor() string {
	if k := p.h.CommandKeys("git.conflict-resolve"); k != "" {
		return "k u a here, " + k + " for more"
	}
	return "k u a here"
}

func (p *Plugin) editorKey(d plugin.Document, e plugin.KeyEvent) bool {
	ds, ok := p.docState(d)
	if !ok || d != p.h.ActiveDocument() {
		return false
	}
	if p.undoesPull(ds, e) {
		return true
	}
	s, isSide := sideKeys[e.Key]
	if !isSide || len(ds.conflicts) == 0 || !d.Buffer().Selection().Empty() {
		return false
	}
	p.scanConflicts(ds)
	line := d.Buffer().Cursor().Line
	c, inConflict := gitstate.ConflictAt(ds.conflicts, line)
	if !inConflict || !markerLine(c, line) {
		return false
	}
	p.acceptSide(d, line, s)
	return true
}

func (p *Plugin) undoesPull(ds *docState, e plugin.KeyEvent) bool {
	if ds.pulledFrom == "" {
		return false
	}
	if ds.pulledV != ds.doc.Buffer().Version() {
		ds.pulledFrom = ""
		return false
	}
	undo := false
	for _, k := range p.h.AllCommandKeys("editor.undo") {
		undo = undo || k == e.Key
	}
	if !undo {
		return false
	}
	who := ds.pulledFrom
	p.h.Confirm(plugin.ConfirmOptions{
		Title:   "Undo Pulled Change",
		Message: "This undoes " + who + "’s pulled change in your copy of " + ds.doc.Name() + ". Their version stays in git and in this note’s earlier versions.",
		Buttons: []plugin.Button{{Label: "Undo Their Change", Danger: true}, {Label: "Keep It", Default: true}},
		OnChoice: func(i int) {
			if i != 0 {
				return
			}
			ds.pulledFrom = ""
			p.h.RunCommand("editor.undo")
		},
	})
	return true
}

func (p *Plugin) resolvePicker(d plugin.Document, line int) {
	ds, ok := p.docState(d)
	if !ok {
		p.h.SetStatusMessage("No merge conflict here")
		return
	}
	if _, ok := conflictAt(ds, line); !ok {
		p.h.SetStatusMessage("No merge conflict at the cursor")
		return
	}
	c, _ := conflictAt(ds, line)
	yours, theirs := p.sideLabels(ds.repo, c)
	items := []plugin.PickItem{
		{Label: "Keep Yours", Detail: yours, Data: sideYours},
		{Label: "Use Theirs", Detail: theirs, Data: sideTheirs},
		{Label: "Keep Both", Detail: firstWord(yours) + " first, then " + firstWord(theirs), Data: sideBoth},
		{Label: "Compare Yours and Theirs", Detail: "side by side", Data: conflictSide(-1)},
	}
	switch ds.repo.operation.Kind {
	case gitstate.OpRebase:
		items[2].Detail = "theirs first, then yours"
	case gitstate.OpNone:
		items[2].Detail = "yours first, then theirs"
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Resolve Conflict", Placeholder: "Choose which side to keep", Items: items,
		OnAccept: func(item plugin.PickItem) {
			s := item.Data.(conflictSide)
			if s < 0 {
				p.compareConflict(d, line)
				return
			}
			p.acceptSide(d, line, s)
			p.h.FocusEditor()
		},
	})
}

func firstWord(s string) string {
	w, _, _ := strings.Cut(s, " ")
	return w
}

func (p *Plugin) compareConflictAtCursor() {
	if d := p.h.ActiveDocument(); d != nil {
		p.compareConflict(d, p.conflictLineFrom(d))
	}
}

func (p *Plugin) compareConflict(d plugin.Document, line int) {
	ds, ok := p.docState(d)
	if !ok {
		return
	}
	p.scanConflicts(ds)
	c, ok := conflictAt(ds, line)
	if !ok {
		p.h.SetStatusMessage("No merge conflict at the cursor")
		return
	}
	lines := snapshot(d.Buffer())
	r := ds.repo
	yours := c.Resolve(lines, p.resolution(r, sideYours))
	theirs := c.Resolve(lines, p.resolution(r, sideTheirs))
	yoursLabel, theirsLabel := p.sideLabels(r, c)
	var handle plugin.OverlayHandle
	pick := func(s conflictSide) func(plugin.CompareChange) {
		return func(plugin.CompareChange) {
			if handle != nil {
				handle.Close()
			}
			p.acceptSide(d, c.Start, s)
			p.h.FocusEditor()
		}
	}
	handle = p.h.OpenCompare(plugin.CompareRequest{
		Title: "Conflict in " + d.Name(), BeforeLabel: theirsLabel, AfterLabel: yoursLabel,
		Before: strings.Join(theirs, "\n") + "\n", After: strings.Join(yours, "\n") + "\n",
		Actions: []plugin.CompareAction{{Key: "u", Label: "use theirs", Run: pick(sideTheirs)}, {Key: "k", Label: "keep yours", Run: pick(sideYours)}, {Key: "a", Label: "keep both", Run: pick(sideBoth)}},
	})
}
