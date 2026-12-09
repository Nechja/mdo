package links

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	graphJoint   = 6
	graphMinNode = 6
	graphMaxNode = 30
	graphChrome  = 4
)

type graphView struct {
	p        *Plugin
	handle   plugin.OverlayHandle
	model    *graphModel
	depth    int
	selected *graphNode
	offset   int
	bodyH    int
	reveal   bool
}

func (p *Plugin) registerGraph() {
	p.h.AddCommand(plugin.Command{
		ID: ID + ".graph", Title: "Show Local Graph", Category: "Links", Keys: []string{"alt+r"},
		Run: p.showGraph,
	})
	p.onIndexChange(func() {
		if g := p.graph; g != nil && g.handle != nil && g.handle.Open() {
			g.rebuild(g.model.centre.path)
		}
	})
}

func (p *Plugin) showGraph() {
	d, ok := p.activeNote()
	if !ok {
		p.h.Toast(plugin.ToastInfo, "This file is not in the notes folder")
		return
	}
	model := buildGraph(p.h.Vault(), d.Path(), 1)
	if model == nil {
		p.h.Toast(plugin.ToastInfo, "This note is not indexed yet. Save it first.")
		return
	}
	g := &graphView{p: p, depth: 1, model: model, selected: model.centre, reveal: true}
	p.graph = g
	g.handle = p.h.OpenOverlay(plugin.Overlay{Component: g, Title: "Local Graph", Modal: true, Measure: g.measure})
}

func (g *graphView) measure(maxW, maxH int) (w, h int) {
	return min(maxW, 124), min(maxH, max(1, g.model.rows)+graphChrome)
}

func (g *graphView) rebuild(centre string) {
	model := buildGraph(g.p.h.Vault(), centre, g.depth)
	if model == nil {
		g.handle.Close()
		return
	}
	previous := g.selected
	g.model, g.selected = model, model.centre
	if previous != nil && previous.path != centre {
		if kept := model.find(previous.path, previous.side, previous.depth); kept != nil {
			g.selected = kept
		}
	}
	g.reveal = true
}

func (g *graphView) setDepth(depth int) {
	if depth != g.depth {
		g.depth = depth
		g.rebuild(g.model.centre.path)
	}
}

func (g *graphView) HandleKey(e plugin.KeyEvent) bool {
	m := g.model
	switch {
	case e.Key == "esc":
		return false
	case e.Key == "up":
		g.selectNode(m.vertical(g.selected, -1))
	case e.Key == "down":
		g.selectNode(m.vertical(g.selected, 1))
	case e.Key == "left":
		g.selectNode(m.horizontal(g.selected, -1))
	case e.Key == "right":
		g.selectNode(m.horizontal(g.selected, 1))
	case e.Key == "home":
		g.selectNode(m.centre)
	case e.Key == "enter":
		g.open(g.selected)
	case e.Key == "tab":
		g.setDepth(3 - g.depth)
	case e.Text == "1":
		g.setDepth(1)
	case e.Text == "2":
		g.setDepth(2)
	case e.Key == "space":
		g.recentre()
	}
	return true
}

func (g *graphView) HandleMouse(e plugin.MouseEvent) bool {
	if e.Action != draw.MouseWheel {
		return false
	}
	g.offset = max(0, min(g.offset+3*e.WheelY, g.model.rows-g.bodyH))
	return true
}

func (g *graphView) selectNode(n *graphNode) {
	if n != nil && n.selectable() {
		g.selected, g.reveal = n, true
	}
}

func (g *graphView) recentre() {
	if n := g.selected; n != nil && !n.broken && n != g.model.centre {
		g.selected = nil
		g.rebuild(n.path)
	}
}

func (g *graphView) open(n *graphNode) {
	if n == nil || !n.selectable() {
		return
	}
	g.handle.Close()
	if n.broken {
		g.p.offerCreate(n.path, n.title)
		return
	}
	if _, err := g.p.navigate(n.path, buffer.Pos{}); err != nil {
		g.p.h.Toast(plugin.ToastError, "Could not open "+g.p.h.RelPath(n.path)+": "+plugin.ErrorReason(err))
	}
}

type graphGeometry struct {
	nodeW   int
	centreX int
}

func (g *graphView) geometry(width int) graphGeometry {
	columns := 2*g.depth + 1
	nodeW := (width - 2 - (columns-1)*graphJoint) / columns
	nodeW = max(graphMinNode, min(graphMaxNode, nodeW))
	total := columns*nodeW + (columns-1)*graphJoint
	left := max(1, (width-total)/2)
	return graphGeometry{nodeW: nodeW, centreX: left + g.depth*(nodeW+graphJoint)}
}

func (geo graphGeometry) columnX(column int) int {
	return geo.centreX + column*(geo.nodeW+graphJoint)
}

func (geo graphGeometry) busX(column int) int {
	return geo.columnX(column) + geo.nodeW + 2
}

func boxChar(set icons.Set, up, down, left, right bool) string {
	if set.Kind() == icons.KindASCII {
		switch {
		case !left && !right:
			return set.Glyph(icons.BorderVertical)
		case !up && !down:
			return set.Glyph(icons.BorderHorizontal)
		}
		return set.Glyph(icons.JunctionTop)
	}
	index := 0
	for i, on := range []bool{up, down, left, right} {
		if on {
			index |= 1 << i
		}
	}
	return [16]string{" ", "│", "│", "│", "─", "┘", "┐", "┤", "─", "└", "┌", "├", "─", "┴", "┬", "┼"}[index]
}

func (g *graphView) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w < 24 || h < 5 {
		return
	}
	m := g.model
	text := c.StyleOn(theme.Text, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	geo := g.geometry(w)
	g.drawCaptions(c, geo, muted)
	g.bodyH = h - 3
	if g.reveal && g.selected != nil {
		if g.selected.row < g.offset {
			g.offset = g.selected.row
		}
		if g.selected.row >= g.offset+g.bodyH {
			g.offset = g.selected.row - g.bodyH + 1
		}
	}
	g.reveal = false
	g.offset = max(0, min(g.offset, m.rows-g.bodyH))
	body := c.Sub(draw.Rect{Y: 2, W: w, H: g.bodyH})
	line := c.StyleOn(theme.DialogBorder, theme.Dialog)
	g.drawFan(body, geo, -1, m.incoming, []*graphNode{m.centre}, line)
	g.drawFan(body, geo, 0, []*graphNode{m.centre}, m.outgoing, line)
	for _, n := range m.incoming {
		g.drawFan(body, geo, -2, n.children, []*graphNode{n}, line)
	}
	for _, n := range m.outgoing {
		g.drawFan(body, geo, 1, []*graphNode{n}, n.children, line)
	}
	for _, n := range m.nodes {
		g.drawNode(body, geo, n, text, muted)
	}
	draw.Scrollbar{Total: m.rows, Visible: g.bodyH, Offset: g.offset}.Draw(c, draw.Rect{X: w - 1, Y: 2, W: 1, H: g.bodyH}, func(offset int) { g.offset = offset })
	hint := c.Icons().Label("Arrows move · Enter open · Space recentre · Tab depth " + itoa(3-g.depth))
	c.TextTruncated(1, h-1, w-2, hint, muted)
}

func (g *graphView) drawCaptions(c draw.Canvas, geo graphGeometry, muted draw.Style) {
	m := g.model
	caption := muted.With(draw.Bold)
	c.TextTruncated(geo.columnX(-1), 0, geo.nodeW+graphJoint-1, "LINKED FROM "+strings.ToUpper(plural(m.linkedBy, "note")), caption)
	c.TextTruncated(geo.columnX(0), 0, geo.nodeW+graphJoint-1, "THIS NOTE", caption)
	c.TextTruncated(geo.columnX(1), 0, geo.nodeW, "LINKS TO "+strings.ToUpper(plural(m.linksTo, "note")), caption)
	if g.depth == 2 {
		c.TextTruncated(geo.columnX(-2), 0, geo.nodeW+graphJoint-1, "TWO STEPS BEFORE", caption)
		c.TextTruncated(geo.columnX(2), 0, geo.nodeW, "TWO STEPS AFTER", caption)
	}
}

func rowsOf(nodes []*graphNode) (rows map[int]bool, lo, hi int) {
	rows = map[int]bool{}
	for i, n := range nodes {
		rows[n.row] = true
		if i == 0 || n.row < lo {
			lo = n.row
		}
		if i == 0 || n.row > hi {
			hi = n.row
		}
	}
	return rows, lo, hi
}

func (g *graphView) drawFan(c draw.Canvas, geo graphGeometry, leftColumn int, sources, targets []*graphNode, line draw.Style) {
	if len(sources) == 0 || len(targets) == 0 {
		return
	}
	bus := geo.busX(leftColumn)
	from, fromLo, fromHi := rowsOf(sources)
	to, toLo, toHi := rowsOf(targets)
	lo, hi := min(fromLo, toLo), max(fromHi, toHi)
	arrow := c.Icon(chevron)
	for row := lo; row <= hi; row++ {
		y := row - g.offset
		if y < 0 || y >= c.Height() {
			continue
		}
		c.Set(bus, y, boxChar(c.Icons(), row > lo, row < hi, from[row], to[row]), 1, line)
		if to[row] {
			c.Set(bus+1, y, c.Icon(icons.BorderHorizontal), 1, line)
			c.Text(bus+2, y, arrow, line)
		}
	}
	for _, n := range sources {
		y := n.row - g.offset
		if y < 0 || y >= c.Height() {
			continue
		}
		start := geo.columnX(leftColumn) + g.labelWidth(c, geo, n) + 1
		for x := start; x < bus; x++ {
			c.Set(x, y, c.Icon(icons.BorderHorizontal), 1, line)
		}
	}
}

func (g *graphView) label(n *graphNode) string {
	switch {
	case n.more > 0:
		return "+" + itoa(n.more) + " more"
	case n == g.model.centre:
		return " " + n.title + " "
	case g.model.sharedTitle(n):
		return g.p.relNoExt(n.path)
	}
	return n.title
}

func (g *graphView) labelWidth(c draw.Canvas, geo graphGeometry, n *graphNode) int {
	return min(geo.nodeW, draw.TextWidth(g.label(n)))
}

func (g *graphView) drawNode(c draw.Canvas, geo graphGeometry, n *graphNode, text, muted draw.Style) {
	y := n.row - g.offset
	if y < 0 || y >= c.Height() {
		return
	}
	st := text
	switch {
	case n.more > 0:
		st = muted
	case n == g.selected:
		st = c.Style(theme.PickerItemSelected)
	case n == g.model.centre:
		st = c.Style(theme.Button).With(draw.Bold)
	case n.broken:
		st = c.Style(theme.MDWikilinkBroken).Over(text)
	}
	if n == g.model.centre {
		st = st.With(draw.Bold)
	}
	x := geo.columnX(n.column())
	width := c.TextTruncated(x, y, geo.nodeW, g.label(n), st)
	if !n.selectable() {
		return
	}
	c.OnMouse(draw.Rect{X: x, Y: y, W: max(width, 1), H: 1}, func(e draw.MouseEvent) {
		if e.Action != draw.MousePress || e.Button != draw.ButtonLeft {
			return
		}
		g.selectNode(n)
		if e.Clicks >= 2 {
			g.open(n)
		}
	})
}
