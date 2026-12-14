package diagrams

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/render"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

var quadrants = []string{" ", "▘", "▝", "▀", "▖", "▌", "▞", "▛", "▗", "▚", "▐", "▜", "▄", "▙", "▟", "█"}

func (v *diagramView) setZoom(z int) {
	if z == v.zoom {
		return
	}
	v.zoom = z
	if z == 1 {
		v.say("Actual size")
		v.reveal(v.focus)
		return
	}
	v.say("Zoomed out: the whole diagram at half size, labels hidden")
}

func (v *diagramView) resetView() {
	v.zoom, v.scrollX, v.scrollY = 1, 0, 0
	v.centred = false
	v.say("Actual size, back at the top left")
}

func (v *diagramView) pan(dx, dy int) {
	v.scrollX += dx
	v.scrollY += dy
	v.clampScroll()
}

func (v *diagramView) clampScroll() {
	s := v.shown().scene
	w, h := v.canvas.W*v.zoom, v.canvas.H*v.zoom
	v.scrollX = max(0, min(v.scrollX, s.W-w+2-v.offset.X))
	v.scrollY = max(0, min(v.scrollY, s.H-h+1-v.offset.Y))
}

func (v *diagramView) reveal(it item) {
	r := graph.Rect{}
	switch it.kind {
	case itemNode:
		box, ok := v.nodeBox(it.id)
		if !ok {
			return
		}
		r = box
	case itemEdge:
		at, ok := v.itemCenter(it)
		if !ok {
			return
		}
		r = graph.Rect{X: at.X - 2, Y: at.Y, W: 5, H: 1}
	default:
		return
	}
	w, h := v.canvas.W*v.zoom, v.canvas.H*v.zoom
	if w <= 0 || h <= 0 {
		return
	}
	ox, oy := v.scrollX+v.offset.X, v.scrollY+v.offset.Y
	if r.X < ox {
		v.scrollX = r.X - 2 - v.offset.X
	}
	if r.Right() > ox+w {
		v.scrollX = r.Right() - w + 2 - v.offset.X
	}
	if r.Y < oy {
		v.scrollY = r.Y - 1 - v.offset.Y
	}
	if r.Bottom() > oy+h {
		v.scrollY = r.Bottom() - h + 1 - v.offset.Y
	}
	v.clampScroll()
}

func (v *diagramView) computeOrigin() {
	w, h := v.canvas.W*v.zoom, v.canvas.H*v.zoom
	if !v.centred || v.centredFor != v.canvas || v.centredZoom != v.zoom {
		s := v.shown().scene
		v.offset = graph.Point{X: -max(0, (w-s.W)/2), Y: -max(0, min(2, (h-s.H)/2))}
		v.centred, v.centredFor, v.centredZoom = true, v.canvas, v.zoom
	}
	v.origin = graph.Point{X: v.scrollX + v.offset.X, Y: v.scrollY + v.offset.Y}
}

func (v *diagramView) Draw(c draw.Canvas, focused bool) {
	v.hits = v.hits[:0]
	w, h := c.Size()
	bg := c.Style(theme.EditorBG)
	c.Clear(bg)
	if h < 3 || w < 10 {
		return
	}
	v.canvas = draw.Rect{X: 0, Y: 1, W: w, H: h - 2}
	v.clampScroll()
	v.computeOrigin()
	pal := newPalette(c.Theme(), theme.EditorBG, c.Monochrome())
	v.drawCanvas(c, pal)
	v.drawOverlays(c)
	v.drawHeader(c)
	v.drawFooter(c)
}

func (v *diagramView) cellAt(pic *picture, x, y int) (render.Cell, bool) {
	if y < 0 || y >= len(pic.cells) || x < 0 || x >= len(pic.cells[y]) {
		return render.Cell{}, false
	}
	return pic.cells[y][x], true
}

func (v *diagramView) highlighted(pic *picture, cell render.Cell) bool {
	s := pic.scene
	if cell.Box >= 0 && cell.Box < len(s.Boxes) && s.Boxes[cell.Box].Role == graph.RoleNode {
		it := nodeItem(s.Boxes[cell.Box].ID)
		return v.isSelected(it) || (it == v.focus && len(v.selection) == 0)
	}
	if cell.Path >= 0 && cell.Path < len(s.Paths) {
		it := edgeItem(s.Paths[cell.Path].Edge)
		return v.isSelected(it) || (it == v.focus && len(v.selection) == 0)
	}
	return false
}

func (v *diagramView) isFocusCell(pic *picture, cell render.Cell) bool {
	s := pic.scene
	if cell.Box >= 0 && cell.Box < len(s.Boxes) && s.Boxes[cell.Box].Role == graph.RoleNode {
		return nodeItem(s.Boxes[cell.Box].ID) == v.focus
	}
	return false
}

func (v *diagramView) selectedStyle(c draw.Canvas, st draw.Style, cell render.Cell, focus bool) draw.Style {
	if c.Monochrome() {
		return st.With(draw.Reverse)
	}
	cursor := c.Style(theme.Cursor)
	accent := cursor.BG
	if !accent.Set {
		accent = cursor.FG
	}
	switch cell.Ink {
	case render.InkBorder, render.InkEdge, render.InkArrow:
		st = st.WithFG(accent).With(draw.Bold)
	default:
		sel := c.Style(theme.Selection)
		if sel.BG.Set {
			st = st.WithBG(sel.BG)
		}
	}
	if focus && cell.Ink == render.InkText {
		st = st.With(draw.Bold)
	}
	return st
}

func (v *diagramView) gridDot(c draw.Canvas, x, y int, at graph.Point) {
	if !v.grid || !v.editable() || ((at.X%4)+4)%4 != 0 || ((at.Y%2)+2)%2 != 0 {
		return
	}
	dot := "·"
	if v.p.ascii() {
		dot = "."
	}
	base := c.Style(theme.EditorBG)
	st := base.WithFG(c.Style(theme.IndentGuide).FG)
	if base.BG.Set && st.FG.Set && !c.Monochrome() {
		st.FG = st.FG.Mix(base.BG, 0.45)
	}
	c.Set(x, y, dot, 1, st)
}

func (v *diagramView) drawCanvas(c draw.Canvas, pal *palette) {
	pic := v.shown()
	if v.zoom > 1 {
		v.drawOverview(c, pal, pic)
		return
	}
	for y := 0; y < v.canvas.H; y++ {
		for x := 0; x < v.canvas.W; x++ {
			at := graph.Point{X: x + v.origin.X, Y: y + v.origin.Y}
			cell, ok := v.cellAt(pic, at.X, at.Y)
			sx, sy := v.canvas.X+x, v.canvas.Y+y
			if !ok || (cell.Ink == render.InkNone && !cell.Filled) {
				switch {
				case ok && cell.Box >= 0 && v.highlighted(pic, cell):
					c.Set(sx, sy, " ", 1, v.selectedStyle(c, pal.base, cell, false))
				case !ok || cell.Box < 0 && cell.Frame < 0:
					v.gridDot(c, sx, sy, at)
				}
				continue
			}
			if cell.Width == 0 && cell.Text == "" {
				continue
			}
			st := pal.style(cell)
			if v.highlighted(pic, cell) {
				st = v.selectedStyle(c, st, cell, v.isFocusCell(pic, cell))
			}
			text := cell.Text
			if text == "" {
				text = " "
			}
			width := max(1, cell.Width)
			if x+width > v.canvas.W {
				text, width = " ", 1
			}
			c.Set(sx, sy, text, width, st)
		}
	}
	if sceneEmpty(pic.scene) {
		v.drawEmpty(c)
	}
}

func (v *diagramView) drawOverview(c draw.Canvas, pal *palette, pic *picture) {
	for y := 0; y < v.canvas.H; y++ {
		for x := 0; x < v.canvas.W; x++ {
			bits, first := 0, render.Cell{}
			found, selected := false, false
			for q := range 4 {
				cell, ok := v.cellAt(pic, (x*2+q%2)+v.origin.X, (y*2+q/2)+v.origin.Y)
				if !ok || cell.Ink == render.InkNone && !cell.Filled {
					continue
				}
				bits |= 1 << q
				if !found || cell.Ink == render.InkBorder {
					first, found = cell, true
				}
				selected = selected || v.highlighted(pic, cell)
			}
			if bits == 0 {
				continue
			}
			st := pal.style(first)
			if selected {
				st = v.selectedStyle(c, st, first, false)
			}
			glyph := quadrants[bits]
			if v.p.ascii() {
				glyph = "#"
			}
			c.Set(v.canvas.X+x, v.canvas.Y+y, glyph, 1, st)
		}
	}
}

func formatProblem(p graph.Problem) string {
	if p.Line >= 0 {
		return fmt.Sprintf("Line %d: %s", p.Line+1, p.Message)
	}
	return p.Message
}

func (v *diagramView) drawEmpty(c draw.Canvas) {
	if found := problems(v.pic.diagram); len(found) > 0 {
		mid := v.canvas.Y + v.canvas.H/2
		errSt := c.Style(theme.DiagError)
		errSt.Underline = draw.UnderlineNone
		c.TextCentered(draw.Rect{X: v.canvas.X, Y: mid, W: v.canvas.W, H: 1}, formatProblem(found[0]), errSt)
		if mid+1 < v.canvas.Y+v.canvas.H {
			c.TextCentered(draw.Rect{X: v.canvas.X, Y: mid + 1, W: v.canvas.W, H: 1}, "Esc back to Write to fix", c.Style(theme.TextMuted))
		}
		return
	}
	text := "Nothing to draw yet"
	if v.editable() {
		text += ": press N or double-click to add a node"
	} else if notes := v.pic.scene.Notes; len(notes) > 0 {
		text = notes[0]
	}
	c.TextCentered(draw.Rect{X: v.canvas.X, Y: v.canvas.Y + v.canvas.H/2, W: v.canvas.W, H: 1}, text, c.Style(theme.TextMuted))
}

func (v *diagramView) toScreen(p graph.Point) (int, int) {
	return v.canvas.X + (p.X-v.origin.X)/v.zoom, v.canvas.Y + (p.Y-v.origin.Y)/v.zoom
}

func (v *diagramView) drawOverlays(c draw.Canvas) {
	accent := c.Style(theme.Cursor)
	if v.drag.kind == dragMarquee {
		r := v.marqueeRect()
		x0, y0 := v.toScreen(graph.Point{X: r.X, Y: r.Y})
		x1, y1 := v.toScreen(graph.Point{X: r.Right() - 1, Y: r.Bottom() - 1})
		c.Box(draw.Rect{X: x0, Y: y0, W: x1 - x0 + 1, H: y1 - y0 + 1}.Intersect(v.canvas), c.Style(theme.BorderFocused))
	}
	if v.drag.kind == dragConnect {
		v.drawRubberBand(c, accent)
	}
	if v.connect != nil {
		if r, ok := v.nodeBox(v.connect.id); ok {
			x, y := v.toScreen(graph.Point{X: r.X, Y: r.Y - 1})
			if y >= v.canvas.Y {
				c.Text(x, y, "connect from", c.Style(theme.StatusAccent))
			}
		}
	}
	if v.editor != nil {
		v.drawEditor(c)
	}
}

func (v *diagramView) drawRubberBand(c draw.Canvas, accent draw.Style) {
	from, ok := v.nodeBox(v.drag.from.id)
	if !ok {
		return
	}
	st := draw.Style{FG: accent.BG}
	if !st.FG.Set {
		st.FG = accent.FG
	}
	st = st.With(draw.Bold)
	start := from.Center()
	end := v.drag.last
	horizontal, vertical, corner := "─", "│", "+"
	if v.p.ascii() {
		horizontal, vertical = "-", "|"
	} else {
		corner = "┼"
	}
	set := func(p graph.Point, glyph string) {
		x, y := v.toScreen(p)
		if v.canvas.Contains(x, y) {
			cell := c.Get(x, y)
			c.Set(x, y, glyph, 1, st.WithBG(cell.Style.BG))
		}
	}
	step := func(a, b int) int {
		if b > a {
			return 1
		}
		return -1
	}
	for x := start.X; x != end.X; x += step(start.X, end.X) {
		if !from.Contains(graph.Point{X: x, Y: start.Y}) {
			set(graph.Point{X: x, Y: start.Y}, horizontal)
		}
	}
	for y := start.Y; y != end.Y; y += step(start.Y, end.Y) {
		if !from.Contains(graph.Point{X: end.X, Y: y}) {
			set(graph.Point{X: end.X, Y: y}, vertical)
		}
	}
	set(end, corner)
	if target, _ := v.itemAt(end); target.kind == itemNode {
		if r, ok := v.nodeBox(target.id); ok {
			x0, y0 := v.toScreen(graph.Point{X: r.X, Y: r.Y})
			c.Restyle(draw.Rect{X: x0, Y: y0, W: r.W, H: r.H}.Intersect(v.canvas), func(s draw.Style) draw.Style { return s.WithFG(st.FG).With(draw.Bold) })
		}
	}
}

func (v *diagramView) editorRect() (draw.Rect, bool) {
	e := v.editor
	width := max(12, draw.TextWidth(e.value())+2)
	switch e.target.kind {
	case itemNode:
		r, ok := v.nodeBox(e.target.id)
		if !ok {
			return draw.Rect{}, false
		}
		width = max(width, r.W-2)
		x, y := v.toScreen(graph.Point{X: r.X + 1 + max(0, (r.W-2-width)/2), Y: r.Y + r.H/2})
		return draw.Rect{X: x, Y: y, W: width, H: 1}, true
	case itemEdge:
		at, ok := v.itemCenter(e.target)
		if !ok {
			return draw.Rect{}, false
		}
		x, y := v.toScreen(graph.Point{X: at.X - width/2, Y: at.Y})
		return draw.Rect{X: x, Y: y, W: width, H: 1}, true
	}
	return draw.Rect{}, false
}

func (v *diagramView) drawEditor(c draw.Canvas) {
	r, ok := v.editorRect()
	if !ok {
		return
	}
	r.X = max(v.canvas.X, min(r.X, v.canvas.Right()-r.W))
	r = r.Intersect(v.canvas)
	if r.Empty() {
		return
	}
	st := c.Style(theme.Input)
	if v.editor.replace {
		st = c.Style(theme.Selection)
	}
	c.Fill(r, c.Style(theme.Input))
	before := strings.Join(v.editor.text[:v.editor.cursor], "")
	text := v.editor.value()
	shift := max(0, draw.TextWidth(before)-r.W+2)
	visible := text
	if shift > 0 {
		visible = string([]rune(text)[min(len([]rune(text)), shift):])
	}
	c.TextMax(r.X+1, r.Y, r.W-1, visible, st)
	c.ShowCursor(r.X+1+draw.TextWidth(before)-shift, r.Y, draw.CursorBar)
}

type chip struct {
	id    string
	label string
	icon  string
	plain string
	tip   string
	on    bool
	off   bool
}

func (v *diagramView) chips() []chip {
	minus := "−"
	if v.p.ascii() {
		minus = "-"
	}
	zoom := []chip{
		{id: "zoom-out", label: minus, icon: minus, plain: "-", tip: "Zoom out (-)", on: v.zoom > 1},
		{id: "zoom-in", label: "+", icon: "+", plain: "+", tip: "Zoom in (+)", on: v.zoom == 1},
	}
	if !v.editable() {
		return zoom
	}
	d := v.diagram().Direction.String()
	out := []chip{
		{id: "add-node", label: "+ Node", icon: "+", plain: "+", tip: "Add a node (N), or double-click empty space"},
		{id: "connect", label: "Connect", icon: "→", plain: "->", tip: "Connect the selected node to another (C), or drag from a node's edge", on: v.connect != nil, off: !nodeFocused(v)},
		{id: "pick-shape", label: "Shape", icon: "◇", plain: "<>", tip: "Change the shape of the selected node (S, Shift+S for a list)", off: !nodeFocused(v)},
		{id: "rename", label: "Label", icon: "Aa", plain: "Aa", tip: "Edit the label (Enter, F2 or double-click)", off: !hasTargets(v)},
		{id: "delete", label: "Delete", icon: "×", plain: "x", tip: "Delete the selection (Delete)", off: !hasTargets(v)},
		{id: "group", label: "Group", icon: "▢", plain: "[]", tip: "Group the selected nodes in a subgraph (G)", off: !hasTargets(v)},
		{id: "auto-layout", label: "Auto-layout", icon: "↻", plain: "@", tip: "Reset manual positions and auto-layout (Shift+L)"},
		{id: "flip-direction", label: d, icon: d, plain: d, tip: "Switch between top-down and left-right (D)"},
	}
	return append(out, zoom...)
}

func (v *diagramView) runAction(id string) {
	for _, a := range viewActions {
		if a.id == id {
			v.run(a)
		}
	}
}

func (v *diagramView) chipText(ch chip, compact bool) string {
	switch {
	case !compact:
		return ch.label
	case v.p.ascii():
		return ch.plain
	}
	return ch.icon
}

func (v *diagramView) chipsWidth(chips []chip, compact bool) int {
	total := 0
	for _, ch := range chips {
		total += draw.TextWidth(v.chipText(ch, compact)) + 3
	}
	return total
}

func (v *diagramView) chipMenu() []plugin.MenuItem {
	var items []plugin.MenuItem
	for _, ch := range v.chips() {
		for _, a := range viewActions {
			if a.id == ch.id {
				items = append(items, v.menuItem(a))
			}
		}
	}
	return items
}

func (v *diagramView) title() string {
	text := AppName + " " + v.p.dot() + " " + strings.ReplaceAll(describe(v.pic), "·", v.p.dot())
	if v.siblings > 1 {
		text += fmt.Sprintf(" %s %d of %d", v.p.dot(), v.ordinal+1, v.siblings)
	}
	return text
}

const titleRoom = 28

func (v *diagramView) backLabel(c draw.Canvas, width int) string {
	if width < 36 {
		return " " + c.Icon(icons.Write) + " "
	}
	if width < 56 {
		return " Write "
	}
	return " " + c.Icon(icons.Write) + " Write "
}

func (v *diagramView) drawHeader(c draw.Canvas) {
	w, _ := c.Size()
	c.Fill(draw.Rect{X: 0, Y: 0, W: w, H: 1}, c.Style(theme.TabBar))
	back := v.backLabel(c, w)
	backW := draw.TextWidth(back)
	backX := max(0, w-backW)
	avail := max(0, backX-1)
	title := v.title()
	room := min(draw.TextWidth(title), titleRoom) + 3
	chips := v.chips()
	compact := false
	if v.chipsWidth(chips, false) > avail-room {
		compact = true
	}
	if compact && v.chipsWidth(chips, true) > avail-room {
		more := v.p.ellipsis()
		chips = []chip{{id: "more", label: more, icon: more, plain: more, tip: "Diagram tools"}}
	}
	x := max(0, avail-v.chipsWidth(chips, compact))
	titleW := max(0, x-2)
	drawn := c.TextTruncated(1, 0, titleW, title, c.Style(theme.TabActive).With(draw.Bold))
	if v.siblings > 1 && drawn > 0 {
		v.hits = append(v.hits, hit{
			rect: draw.Rect{X: 1, Y: 0, W: drawn, H: 1},
			tip:  "Switch diagram",
			run: func() {
				lines := v.doc.Buffer().Lines()
				v.p.pickDiagram(v.doc, lines, diagram.FindBlocks(lines))
			},
		})
	}
	screen := c.ScreenRect()
	for _, ch := range chips {
		label := " " + v.chipText(ch, compact) + " "
		width := draw.TextWidth(label)
		st := c.Style(theme.Button)
		switch {
		case ch.off:
			st = c.Style(theme.MenuItemDisabled)
		case ch.on:
			st = c.Style(theme.ButtonFocused)
		}
		c.Text(x, 0, label, st)
		if !ch.off {
			id, at := ch.id, x
			run := func() { v.runAction(id) }
			if id == "more" {
				run = func() { v.p.h.PopupMenu(screen.X+at, screen.Y+1, v.chipMenu()) }
			}
			v.hits = append(v.hits, hit{rect: draw.Rect{X: x, Y: 0, W: width, H: 1}, tip: ch.tip, run: run})
		}
		x += width + 1
	}
	c.Text(backX, 0, back, c.Style(theme.Button))
	v.hits = append(v.hits, hit{rect: draw.Rect{X: backX, Y: 0, W: backW, H: 1}, tip: "Back to Write (Esc)", run: v.backToWrite})
}

type hint struct {
	parts      []string
	head, tail int
}

func (h hint) fit(width int) string {
	parts := h.parts
	for len(parts) > h.head+h.tail && draw.TextWidth(strings.Join(parts, " · ")) > width {
		parts = append(parts[:len(parts)-h.tail-1:len(parts)-h.tail-1], parts[len(parts)-h.tail:]...)
	}
	return strings.Join(parts, " · ")
}

func (v *diagramView) escClears() bool { return v.marking || len(v.selection) > 1 }

func (v *diagramView) hint() hint {
	switch {
	case v.editor != nil:
		return hint{parts: []string{"Type the label", "Enter keeps it", "Esc cancels"}, head: 3}
	case v.connect != nil:
		return hint{parts: []string{"Connect: arrows or Tab pick the target", "Enter connects", "Esc cancels"}, head: 3}
	case v.drag.kind == dragConnect:
		return hint{parts: []string{"Drop on a node to connect, or on empty space for a new node"}, head: 1}
	case v.drag.kind == dragMove:
		return hint{parts: []string{"Drop to place", "snaps to the grid", "Esc cancels"}, head: 3}
	case !v.editable():
		return hint{parts: []string{"This kind is edited as text", "Esc back to Write", "Alt+Arrows pan", "- / + zoom"}, head: 2}
	}
	esc := []string{"? help", "Esc back to Write"}
	if v.escClears() {
		esc = []string{"? help", "Esc clears selection", "Esc again back to Write"}
	}
	parts := []string{"Arrows select", "Shift+Arrows move", "N add", "A add next", "C connect", "Enter label", "S shape", "Del delete"}
	if v.focus.kind == itemEdge {
		parts = []string{"Enter label", "L line style", "R reverse", "Del delete", "Tab next"}
	}
	return hint{parts: append(parts, esc...), head: 1, tail: len(esc)}
}

func (v *diagramView) drawFooter(c draw.Canvas) {
	w, h := c.Size()
	st := c.Style(theme.TextMuted)
	c.Fill(draw.Rect{X: 0, Y: h - 1, W: w, H: 1}, c.Style(theme.EditorBG))
	text := v.hint().fit(w - 2)
	if v.p.ascii() {
		text = strings.ReplaceAll(text, "·", "-")
	}
	if found := problems(v.pic.diagram); len(found) > 0 && v.editor == nil {
		text = formatProblem(found[0]) + " " + v.p.dot() + " Esc back to Write to fix"
		st = c.Style(theme.DiagError)
		st.Underline = draw.UnderlineNone
	} else if notes := v.pic.scene.Notes; len(notes) > 0 && v.editor == nil {
		text = "Not drawn: " + strings.Join(notes, "; ")
		st = c.Style(theme.DiagWarning)
	}
	c.TextTruncated(1, h-1, w-2, text, st)
}

func sceneEmpty(s *graph.Scene) bool {
	return len(s.Boxes)+len(s.Paths)+len(s.Wedges)+len(s.Segments)+len(s.Frames) == 0
}
