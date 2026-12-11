package pixels

import (
	"fmt"
	"hash/fnv"
	"mdoffice/internal/icons"
	"slices"
	"time"

	"mdoffice/internal/core/buffer"
	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	rememberedStates = 256
	antsInterval     = 140 * time.Millisecond
)

type dragKind int

const (
	dragNone dragKind = iota
	dragStroke
	dragShape
	dragMarquee
	dragMove
	dragPan
)

type dragState struct {
	kind         dragKind
	button       draw.MouseButton
	start, last  px.Point
	colour       uint8
	moved        bool
	cellX, cellY int
	origin       px.Point
}

type memento struct {
	base        *px.Canvas
	selection   px.Rect
	floating    *px.Canvas
	transparent bool
}

type stateMemory struct {
	states map[uint64]memento
	order  []uint64
}

func bodyHash(lines []string) uint64 {
	h := fnv.New64a()
	for _, line := range lines {
		h.Write([]byte(line))
		h.Write([]byte{'\n'})
	}
	return h.Sum64()
}

func (m *stateMemory) remember(lines []string, ed *px.Editor) {
	key := bodyHash(lines)
	state := memento{base: ed.Canvas().Clone(), selection: ed.Selection(), transparent: ed.TransparentPaste()}
	if ed.IsFloating() {
		state.floating = ed.Copy()
	}
	if _, known := m.states[key]; !known {
		m.order = append(m.order, key)
		if len(m.order) > rememberedStates {
			delete(m.states, m.order[0])
			m.order = m.order[1:]
		}
	}
	m.states[key] = state
}

func (m *stateMemory) recall(lines []string) (*px.Editor, bool) {
	state, known := m.states[bodyHash(lines)]
	if !known {
		return nil, false
	}
	ed := px.NewEditor(state.base.Clone())
	ed.SetTransparentPaste(state.transparent)
	switch {
	case state.floating != nil:
		ed.Paste(state.floating, px.Point{X: state.selection.X, Y: state.selection.Y})
	case !state.selection.Empty():
		ed.Select(state.selection)
	}
	return ed, true
}

type canvasView struct {
	p                 *Plugin
	doc               plugin.Document
	block             px.Block
	ordinal, siblings int
	docBody           []string
	ed                *px.Editor
	memory            *stateMemory
	writing, closed   bool
	outsideChange     bool

	tool, previousTool tool
	primary, secondary uint8
	brush              px.Brush
	filled, globalFill bool
	constrained        bool
	symmetry           px.Symmetry
	grid               bool
	zoom               int
	zone               focusZone
	zoneItem           int
	origin             px.Point
	lowerHalf          bool
	shownTip           string

	cursor         px.Point
	cursorShown    bool
	steered        bool
	keyboardCursor bool
	penDown        bool
	anchor         *px.Point
	drag           dragState
	pointer        pointerState

	paletteScroll  int
	paletteVisible int
	preview        *px.Canvas
	antsPhase      int
	antsCancel     func()

	layout viewLayout
	screen draw.Rect
	hits   []hit

	cells    [][]px.Cell
	thumb    [][]px.Cell
	thumbKey thumbKey
	menu     []plugin.MenuItem
	segments []plugin.StatusSegment
}

type pointerState struct {
	x, y       int
	alt, known bool
}

type thumbKey struct {
	print         uint64
	columns, rows int
}

func newCanvasView(p *Plugin, d plugin.Document, blocks []px.Block, index int, lines []string, canvas *px.Canvas) *canvasView {
	v := &canvasView{
		p: p, doc: d, block: blocks[index], ordinal: index, siblings: len(blocks),
		docBody: rawBody(lines, blocks[index]),
		memory:  &stateMemory{states: map[uint64]memento{}},
		brush:   px.Brush{Size: 1, Shape: px.SquareBrush},
		grid:    true, cursorShown: true, keyboardCursor: true,
	}
	v.adoptEditor(px.NewEditor(canvas))
	v.primary, v.secondary = firstOpaque(canvas), canvas.TransparentIndex()
	v.memory.remember(v.docBody, v.ed)
	return v
}

func firstOpaque(c *px.Canvas) uint8 {
	for i, entry := range c.Palette() {
		if !entry.Transparent {
			return uint8(i)
		}
	}
	return c.TransparentIndex()
}

func (v *canvasView) adoptEditor(ed *px.Editor) {
	ed.SetHistoryLimits(1, 1)
	v.ed = ed
}

func (v *canvasView) composite() *px.Canvas { return v.ed.Composite() }

func (v *canvasView) shown() *px.Canvas {
	if v.preview != nil {
		return v.preview
	}
	return v.composite()
}

func (v *canvasView) commit() {
	v.writeBody(keptBody(v.block, v.docBody, v.composite()))
	v.memory.remember(v.docBody, v.ed)
	v.settle()
}

func (v *canvasView) writeBody(body []string) {
	updated := body
	if !v.block.Closed {
		updated = append(updated, v.block.Indented(closingFence(v.block)))
	}
	fence := v.doc.Buffer().Line(v.block.Start)
	change, changed := diffLines(
		slices.Concat([]string{fence}, v.docBody),
		slices.Concat([]string{fence}, updated),
	)
	if !changed || v.alreadyWritten() {
		return
	}
	v.writing = true
	err := v.doc.ReplaceLines(v.block.Start+change.first, v.block.Start+change.last, change.lines)
	v.writing = false
	if err != nil {
		v.p.report("Pixels", err)
		return
	}
	if !v.block.Closed {
		v.block.Closed = true
		updated = updated[:len(updated)-1]
	}
	v.docBody = updated
	v.block.End = v.block.Start + len(updated) + 1
}

func (v *canvasView) alreadyWritten() bool {
	written, err := px.ParseLines(unindented(v.block, v.docBody))
	return err == nil && written.Equal(v.composite())
}

func (v *canvasView) settle() {
	c := v.composite()
	size := c.PaletteSize()
	if int(v.primary) >= size {
		v.primary = firstOpaque(c)
	}
	if int(v.secondary) >= size {
		v.secondary = c.TransparentIndex()
	}
	v.cursor = clampPoint(v.cursor, c.Bounds())
}

func clampPoint(p px.Point, bounds px.Rect) px.Point {
	return px.Point{
		X: max(bounds.X, min(p.X, bounds.Right()-1)),
		Y: max(bounds.Y, min(p.Y, bounds.Bottom()-1)),
	}
}

func (v *canvasView) keepColours(change func()) {
	c := v.composite()
	primary, _ := c.Entry(v.primary)
	secondary, _ := c.Entry(v.secondary)
	change()
	c = v.composite()
	v.primary, v.secondary = firstOpaque(c), c.TransparentIndex()
	for i, entry := range c.Palette() {
		if entry.Key == primary.Key && entry.Transparent == primary.Transparent {
			v.primary = uint8(i)
		}
		if entry.Key == secondary.Key && entry.Transparent == secondary.Transparent {
			v.secondary = uint8(i)
		}
	}
}

func (v *canvasView) locate(blocks []px.Block, start int) (int, bool) {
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

func (v *canvasView) DocumentChanged(change buffer.Change) {
	if v.writing || v.closed {
		return
	}
	start := v.block.Start
	if change.OldLastLine < start {
		start += change.NewLastLine - change.OldLastLine
	}
	lines := v.doc.Buffer().Lines()
	blocks := px.FindBlocks(lines)
	index, found := v.locate(blocks, start)
	if !found {
		v.lose("The drawing is gone, so back to Write")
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
	canvas, err := px.ParseLines(block.Body(lines))
	if err != nil {
		v.lose("The drawing broke, so back to Write")
		return
	}
	v.cancelInteraction()
	v.block, v.docBody = block, body
	v.keepColours(func() {
		if ed, known := v.memory.recall(body); known {
			v.adoptEditor(ed)
		} else {
			v.adoptEditor(px.NewEditor(canvas))
		}
	})
	v.preview, v.anchor = nil, nil
	v.settle()
}

func (v *canvasView) lose(reason string) {
	d, line := v.doc, v.block.Start
	v.p.h.Toast(plugin.ToastWarn, reason)
	v.p.h.CloseView(d)
	v.p.h.Post(func() {
		if last := d.Buffer().LineCount() - 1; last >= 0 {
			v.p.h.RevealPosition(d, buffer.Pos{Line: min(line, last)})
		}
	})
}

func (v *canvasView) Close() {
	v.closed = true
	v.cancelInteraction()
	if v.antsCancel != nil {
		v.antsCancel()
		v.antsCancel = nil
	}
	if v.p.views[v.doc.ID()] == v {
		delete(v.p.views, v.doc.ID())
	}
}

func (v *canvasView) backToWrite() {
	v.finishPen()
	d, line := v.doc, v.block.Start
	v.p.h.CloseView(d)
	v.p.h.RevealPosition(d, buffer.Pos{Line: line})
}

func (v *canvasView) cancelInteraction() {
	if v.drag.kind == dragStroke || v.drag.kind == dragMove || v.penDown {
		v.ed.CancelStroke()
	}
	v.drag = dragState{}
	v.penDown = false
	v.anchor = nil
}

func (v *canvasView) finishPen() {
	if !v.penDown {
		return
	}
	v.penDown = false
	v.ed.EndStroke()
	v.commit()
}

func (v *canvasView) reducedMotion() bool { return v.p.h.Settings().UI.ReducedMotion }

func (v *canvasView) animateAnts() {
	if v.antsCancel != nil || v.closed || v.reducedMotion() {
		return
	}
	v.antsCancel = v.p.h.After(antsInterval, func() {
		v.antsCancel = nil
		v.antsPhase++
		v.p.h.Redraw()
	})
}

func (v *canvasView) times() string { return v.p.h.Icons().Glyph(icons.Times) }

func (v *canvasView) sizeLabel(width, height int) string {
	return fmt.Sprintf("%d%s%d", width, v.times(), height)
}

func (v *canvasView) StatusSegments() []plugin.StatusSegment {
	if v.segments == nil {
		v.segments = v.buildSegments()
	}
	return v.segments
}

func (v *canvasView) buildSegments() []plugin.StatusSegment {
	return []plugin.StatusSegment{
		{
			ID: viewID + ".tool", Side: plugin.SideLeft, Priority: 95, Role: theme.StatusAccent, HasRole: true,
			Text: func() string { return toolSpecs[v.tool].name },
		},
		{
			ID: viewID + ".cursor", Side: plugin.SideLeft, Priority: 94,
			Text: func() string {
				if !v.cursorShown {
					return ""
				}
				return fmt.Sprintf("X %d, Y %d", v.cursor.X, v.cursor.Y)
			},
		},
		{
			ID: viewID + ".selection", Side: plugin.SideLeft, Priority: 93,
			Text: func() string {
				selection := v.selectionShown()
				if selection.Empty() {
					return ""
				}
				return "Sel " + v.sizeLabel(selection.W, selection.H)
			},
		},
		{
			ID: viewID + ".zoom", Side: plugin.SideRight, Priority: 92,
			Text:    func() string { return fmt.Sprintf("Zoom %s%d", v.times(), v.zoom) },
			OnClick: func() { v.zoomFit() },
		},
		{
			ID: viewID + ".size", Side: plugin.SideRight, Priority: 91,
			Text: func() string {
				c := v.composite()
				return v.sizeLabel(c.Width(), c.Height()) + " px"
			},
		},
	}
}

func (v *canvasView) selectionShown() px.Rect {
	if v.drag.kind == dragMarquee && v.drag.moved {
		return px.RectFromCorners(v.drag.start, v.drag.last)
	}
	if v.tool == toolSelect && v.anchor != nil {
		return px.RectFromCorners(*v.anchor, v.cursor)
	}
	return v.ed.Selection()
}

func (v *canvasView) CommitPendingEdit() bool {
	if v.HasPendingEdit() {
		v.finishDrag(false)
	}
	return !v.HasPendingEdit()
}

func (v *canvasView) HasPendingEdit() bool {
	switch v.drag.kind {
	case dragStroke, dragShape, dragMove:
		return true
	}
	return false
}
