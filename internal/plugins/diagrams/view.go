package diagrams

import (
	"fmt"
	"slices"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type itemKind int

const (
	itemNone itemKind = iota
	itemNode
	itemEdge
)

type item struct {
	kind itemKind
	id   string
	edge int
}

func nodeItem(id string) item { return item{kind: itemNode, id: id} }
func edgeItem(i int) item     { return item{kind: itemEdge, edge: i} }

type diagramView struct {
	p                 *Plugin
	doc               plugin.Document
	block             diagram.Block
	ordinal, siblings int
	docBody           []string
	body              []string
	pic               *picture
	preview           *picture
	writing, closed   bool
	outsideChange     bool

	selection []item
	marking   bool
	focus     item
	connect   *item
	editor    *labelEditor
	drag      dragState
	scrollX   int
	scrollY   int
	zoom      int
	grid      bool
	pointer   graph.Point
	pointerIn bool

	canvas      draw.Rect
	origin      graph.Point
	offset      graph.Point
	centred     bool
	centredFor  draw.Rect
	centredZoom int
	hits        []hit
	menu        []plugin.MenuItem
	segments    []plugin.StatusSegment
}

type hit struct {
	rect draw.Rect
	tip  string
	run  func()
}

func newDiagramView(p *Plugin, d plugin.Document, blocks []diagram.Block, index int, lines []string) *diagramView {
	v := &diagramView{p: p, doc: d, block: blocks[index], ordinal: index, siblings: len(blocks), zoom: 1, grid: true}
	v.adopt(rawBody(lines, blocks[index]))
	if n := v.nodes(); len(n) > 0 {
		v.focus = nodeItem(n[0].ID)
	}
	return v
}

func (v *diagramView) adopt(raw []string) {
	v.docBody = raw
	v.body = make([]string, len(raw))
	for i, line := range raw {
		v.body[i] = v.block.Unindent(line)
	}
	v.pic = v.p.pictures.get(v.body, v.p.ascii())
	v.preview = nil
	v.pruneSelection()
}

func (v *diagramView) shown() *picture {
	if v.preview != nil {
		return v.preview
	}
	return v.pic
}

func (v *diagramView) diagram() *graph.Diagram { return v.pic.diagram }

func (v *diagramView) nodes() []*graph.Node { return v.pic.diagram.Nodes }

func (v *diagramView) editable() bool {
	d := v.diagram()
	return (d.Kind == graph.Flowchart || d.Kind == graph.State) && !d.TooLarge()
}

func (v *diagramView) pruneSelection() {
	valid := func(it item) bool {
		switch it.kind {
		case itemNode:
			return v.diagram().Node(it.id) != nil
		case itemEdge:
			return it.edge >= 0 && it.edge < len(v.diagram().Edges)
		}
		return false
	}
	v.selection = slices.DeleteFunc(v.selection, func(it item) bool { return !valid(it) })
	if !valid(v.focus) {
		v.focus = item{}
		if len(v.selection) > 0 {
			v.focus = v.selection[len(v.selection)-1]
		}
	}
	if v.connect != nil && !valid(*v.connect) {
		v.connect = nil
	}
}

func (v *diagramView) change(action string, op func(body []string) []string) bool {
	if v.diagram().TooLarge() {
		v.say("This diagram is too large to edit here: %s goes back to Write", v.p.h.CommandKeys(editCommand))
		return false
	}
	if !v.editable() {
		v.say("%s diagrams are edited as text: %s goes back to Write", kindTitle(v.diagram().Kind), v.p.h.CommandKeys(editCommand))
		return false
	}
	updated := op(slices.Clone(v.body))
	if slices.Equal(updated, v.body) {
		return false
	}
	v.writeBody(indented(v.block, updated))
	v.say("%s", action)
	return true
}

func (v *diagramView) writeBody(body []string) {
	fence := v.doc.Buffer().Line(v.block.Start)
	updated := body
	if !v.block.Closed {
		updated = append(slices.Clone(body), v.block.Indented(v.block.ClosingFence()))
	}
	change, changed := diffLines(slices.Concat([]string{fence}, v.docBody), slices.Concat([]string{fence}, updated))
	if !changed {
		return
	}
	v.writing = true
	err := v.doc.ReplaceLines(v.block.Start+change.first, v.block.Start+change.last, change.lines)
	v.writing = false
	if err != nil {
		v.p.report(AppName, err)
		return
	}
	if !v.block.Closed {
		v.block.Closed = true
	}
	v.block.End = v.block.Start + len(body) + 1
	v.adopt(body)
}

func (v *diagramView) locate(blocks []diagram.Block, start int) (int, bool) {
	for i, b := range blocks {
		if b.Start == start {
			return i, true
		}
	}
	if len(blocks) == v.siblings && v.ordinal < len(blocks) {
		return v.ordinal, true
	}
	return 0, false
}

func (v *diagramView) DocumentChanged(change buffer.Change) {
	if v.writing || v.closed {
		return
	}
	start := v.block.Start
	if change.OldLastLine < start {
		start += change.NewLastLine - change.OldLastLine
	}
	lines := v.doc.Buffer().Lines()
	blocks := diagram.FindBlocks(lines)
	index, found := v.locate(blocks, start)
	if !found {
		v.lose("The diagram is gone, so back to Write")
		return
	}
	block := blocks[index]
	body := rawBody(lines, block)
	v.ordinal, v.siblings = index, len(blocks)
	if slices.Equal(body, v.docBody) && block.Closed == v.block.Closed {
		v.block = block
		v.outsideChange = true
		return
	}
	v.cancelInteraction()
	v.block = block
	v.adopt(body)
}

func (v *diagramView) lose(reason string) {
	d, line := v.doc, v.block.Start
	v.p.h.Toast(plugin.ToastWarn, reason)
	v.p.h.CloseView(d)
	v.p.h.Post(func() {
		if last := d.Buffer().LineCount() - 1; last >= 0 {
			v.p.h.RevealPosition(d, buffer.Pos{Line: min(line, last)})
		}
	})
}

func (v *diagramView) Close() {
	v.closed = true
	v.p.endHint()
	v.cancelInteraction()
	if v.p.views[v.doc.ID()] == v {
		delete(v.p.views, v.doc.ID())
	}
}

func (v *diagramView) backToWrite() {
	v.commitEditor()
	d, line := v.doc, v.block.Start
	v.p.h.CloseView(d)
	v.p.h.RevealPosition(d, buffer.Pos{Line: line})
}

func (v *diagramView) cancelInteraction() {
	v.drag = dragState{}
	v.preview = nil
	v.connect = nil
	v.editor = nil
}

func (v *diagramView) say(format string, args ...any) {
	v.p.h.SetStatusMessage(fmt.Sprintf(format, args...))
}

func (v *diagramView) undo() {
	v.cancelInteraction()
	v.outsideChange = false
	if !v.doc.Buffer().Undo() {
		v.say("Nothing to undo")
		return
	}
	if v.outsideChange && !v.closed {
		v.say("Undid a change outside the diagram")
	}
}

func (v *diagramView) redo() {
	v.cancelInteraction()
	v.outsideChange = false
	if !v.doc.Buffer().Redo() {
		v.say("Nothing to redo")
		return
	}
	if v.outsideChange && !v.closed {
		v.say("Redid a change outside the diagram")
	}
}

func (v *diagramView) HasPendingEdit() bool {
	return v.editor != nil || v.drag.kind == dragMove || v.drag.kind == dragConnect
}

func (v *diagramView) CommitPendingEdit() bool {
	if v.editor != nil {
		v.commitEditor()
	}
	if v.drag.kind == dragMove {
		v.finishMove()
	}
	v.drag = dragState{}
	v.preview = nil
	return !v.HasPendingEdit()
}

func (v *diagramView) StatusSegments() []plugin.StatusSegment {
	if v.segments == nil {
		v.segments = []plugin.StatusSegment{
			{
				ID: viewID + ".mode", Side: plugin.SideLeft, Priority: 95, Role: theme.StatusAccent, HasRole: true,
				Text: v.modeLabel,
			},
			{ID: viewID + ".selection", Side: plugin.SideLeft, Priority: 94, Text: v.selectionLabel},
			{
				ID: viewID + ".zoom", Side: plugin.SideRight, Priority: 92,
				Text:    func() string { return fmt.Sprintf("Zoom %d%%", 100/v.zoom) },
				OnClick: func() { v.setZoom(3 - v.zoom) },
			},
		}
	}
	return v.segments
}

func (v *diagramView) modeLabel() string {
	switch {
	case v.editor != nil:
		return "Label"
	case v.connect != nil || v.drag.kind == dragConnect:
		return "Connect"
	case v.drag.kind == dragMove:
		return "Move"
	case !v.editable():
		return "View"
	}
	return "Edit"
}

func (v *diagramView) selectionLabel() string {
	switch {
	case len(v.selection) > 1:
		return plural(len(v.selection), "item") + " selected"
	case v.focus.kind == itemNode:
		return v.nodeLabel(v.focus.id)
	case v.focus.kind == itemEdge:
		e := v.diagram().Edges[v.focus.edge]
		text := v.nodeLabel(e.From) + " " + v.arrow() + " " + v.nodeLabel(e.To)
		if e.Label != "" {
			text += " (" + strings.ReplaceAll(e.Label, "\n", " ") + ")"
		}
		return text
	}
	return ""
}

func (v *diagramView) arrow() string {
	if v.p.ascii() {
		return "->"
	}
	return "→"
}
