package diagrams

import (
	"mdoffice/internal/core/diagram/edit"
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/settings"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
)

type dragKind int

const (
	dragNone dragKind = iota
	dragPending
	dragMove
	dragConnect
	dragMarquee
	dragPan
)

type dragState struct {
	kind         dragKind
	button       draw.MouseButton
	start, last  graph.Point
	screenX      int
	screenY      int
	from         item
	onBorder     bool
	startScrollX int
	startScrollY int
	moved        map[string]graph.Point
}

func arrowDelta(key string) (dx, dy int, ok bool) {
	switch key {
	case "left":
		return -1, 0, true
	case "right":
		return 1, 0, true
	case "up":
		return 0, -1, true
	case "down":
		return 0, 1, true
	}
	return 0, 0, false
}

func (v *diagramView) presetNavKey(key string) string {
	switch settings.NormalizeKeymap(v.p.h.Settings().Keymap) {
	case settings.KeymapThePro:
		switch key {
		case "alt+h":
			return "left"
		case "alt+j":
			return "down"
		case "alt+k":
			return "up"
		case "alt+l":
			return "right"
		}
	case settings.KeymapTheWizard:
		switch key {
		case "ctrl+b":
			return "left"
		case "ctrl+n":
			return "down"
		case "ctrl+p":
			return "up"
		case "ctrl+f":
			return "right"
		}
	}
	return key
}

func (v *diagramView) HandleKey(e plugin.KeyEvent) bool {
	v.p.endHint()
	if v.editor != nil && v.editorKey(e) {
		return true
	}
	key := keys.Normalize(e.Key)
	if key == "esc" {
		v.escape()
		return true
	}
	if v.drag.kind != dragNone {
		return true
	}
	if dx, dy, ok := arrowDelta(v.presetNavKey(key)); ok {
		v.focusToward(dx, dy)
		return true
	}
	switch key {
	case "shift+left", "shift+right", "shift+up", "shift+down":
		dx, dy, _ := arrowDelta(key[len("shift+"):])
		v.run(action{run: func(v *diagramView) { v.moveSelection(dx, dy) }, enabled: hasTargets})
		return true
	case "alt+left", "alt+right", "alt+up", "alt+down", "ctrl+left", "ctrl+right", "ctrl+up", "ctrl+down":
		dx, dy, _ := arrowDelta(key[len("alt+"):])
		if key[0] == 'c' {
			dx, dy, _ = arrowDelta(key[len("ctrl+"):])
		}
		v.pan(dx*8, dy*4)
		return true
	case "pgup":
		v.pan(0, -max(1, v.canvas.H-2))
		return true
	case "pgdown":
		v.pan(0, max(1, v.canvas.H-2))
		return true
	case "tab":
		v.cycleFocus(1)
		return true
	case "shift+tab":
		v.cycleFocus(-1)
		return true
	case "enter":
		if v.connect != nil {
			v.finishConnect()
			return true
		}
	}
	if a, ok := actionForKey(e); ok {
		v.run(a)
		return true
	}
	return false
}

func (v *diagramView) scenePoint(x, y int) graph.Point {
	return graph.Point{X: (x-v.canvas.X)*v.zoom + v.origin.X, Y: (y-v.canvas.Y)*v.zoom + v.origin.Y}
}

func (v *diagramView) itemAt(at graph.Point) (item, bool) {
	pic := v.shown()
	s := pic.scene
	if i := s.BoxAt(at); i >= 0 && s.Boxes[i].Role == graph.RoleNode {
		r := s.Boxes[i].Rect
		border := at.X == r.X || at.X == r.Right()-1 || at.Y == r.Y || at.Y == r.Bottom()-1
		return nodeItem(s.Boxes[i].ID), border
	}
	if at.Y >= 0 && at.Y < len(pic.cells) && at.X >= 0 && at.X < len(pic.cells[at.Y]) {
		if path := pic.cells[at.Y][at.X].Path; path >= 0 && path < len(s.Paths) {
			return edgeItem(s.Paths[path].Edge), false
		}
	}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			y, x := at.Y+dy, at.X+dx
			if y >= 0 && y < len(pic.cells) && x >= 0 && x < len(pic.cells[y]) {
				if path := pic.cells[y][x].Path; path >= 0 && path < len(s.Paths) {
					return edgeItem(s.Paths[path].Edge), false
				}
			}
		}
	}
	return item{}, false
}

func (v *diagramView) HandleMouse(e plugin.MouseEvent) bool {
	at := v.scenePoint(e.X, e.Y)
	v.pointer, v.pointerIn = at, v.canvas.Contains(e.X, e.Y)
	switch e.Action {
	case draw.MousePress:
		v.press(e, at)
	case draw.MouseDrag:
		v.dragTo(e, at)
	case draw.MouseRelease:
		v.release(e, at)
	case draw.MouseWheel:
		if e.Shift {
			v.pan(e.WheelY*4, 0)
		} else {
			v.pan(e.WheelX*4, e.WheelY*2)
		}
	case draw.MouseHover:
		v.hover(e)
	}
	return true
}

func (v *diagramView) hover(e plugin.MouseEvent) {
	for i := len(v.hits) - 1; i >= 0; i-- {
		if v.hits[i].rect.Contains(e.X, e.Y) {
			v.p.h.SetStatusMessage(v.hits[i].tip)
			return
		}
	}
}

func (v *diagramView) press(e plugin.MouseEvent, at graph.Point) {
	if v.drag.kind != dragNone {
		v.drag = dragState{}
		v.preview = nil
	}
	if !v.canvas.Contains(e.X, e.Y) {
		v.commitEditor()
		for i := len(v.hits) - 1; i >= 0; i-- {
			if v.hits[i].rect.Contains(e.X, e.Y) {
				v.hits[i].run()
				return
			}
		}
		return
	}
	if v.editor != nil {
		if hitIt, _ := v.itemAt(at); hitIt == v.editor.target && e.Clicks < 2 {
			return
		}
		v.commitEditor()
	}
	it, border := v.itemAt(at)
	if e.Button == draw.ButtonRight {
		if it.kind != itemNone && !v.isSelected(it) {
			v.selectOnly(it)
		}
		v.contextMenu(e, at)
		return
	}
	if e.Button == draw.ButtonMiddle {
		v.drag = dragState{kind: dragPan, button: e.Button, screenX: e.X, screenY: e.Y, startScrollX: v.scrollX, startScrollY: v.scrollY}
		return
	}
	if e.Clicks >= 2 {
		v.doubleClick(it, at)
		return
	}
	if v.connect != nil && it.kind == itemNode {
		v.focus = it
		v.finishConnect()
		return
	}
	switch {
	case it.kind == itemNone:
		if !e.Ctrl && !e.Shift {
			v.selection = nil
		}
		v.drag = dragState{kind: dragPending, button: e.Button, start: at, last: at, screenX: e.X, screenY: e.Y}
	case e.Ctrl || e.Shift:
		v.toggleSelected(it)
	default:
		if !v.isSelected(it) {
			v.selectOnly(it)
		}
		v.focus = it
		v.drag = dragState{kind: dragPending, button: e.Button, start: at, last: at, from: it, onBorder: border || e.Alt, screenX: e.X, screenY: e.Y}
	}
}

func (v *diagramView) doubleClick(it item, at graph.Point) {
	v.drag = dragState{}
	switch it.kind {
	case itemNone:
		if !v.editable() {
			v.change("", func(b []string) []string { return b })
			return
		}
		v.addNode(&at, "")
	default:
		v.selectOnly(it)
		v.startEditor(it, true)
	}
}

func (v *diagramView) dragTo(e plugin.MouseEvent, at graph.Point) {
	d := &v.drag
	switch d.kind {
	case dragNone:
		return
	case dragPan:
		v.scrollX = d.startScrollX - (e.X-d.screenX)*v.zoom
		v.scrollY = d.startScrollY - (e.Y-d.screenY)*v.zoom
		return
	case dragPending:
		if at == d.start {
			return
		}
		switch {
		case d.from.kind == itemNode && d.onBorder && v.editable():
			d.kind = dragConnect
		case d.from.kind == itemNode && v.editable():
			d.kind = dragMove
		case d.from.kind == itemNone:
			d.kind = dragMarquee
		default:
			d.kind = dragNone
			return
		}
	}
	d.last = at
	switch d.kind {
	case dragMove:
		v.previewMove()
	case dragMarquee:
		v.marqueeSelect()
	}
}

func (v *diagramView) movedPins() map[string]graph.Point {
	dx, dy := v.drag.last.X-v.drag.start.X, v.drag.last.Y-v.drag.start.Y
	pins := map[string]graph.Point{}
	for _, id := range v.selectedNodes() {
		if s := v.pic.scene; s.BoxByID(id) >= 0 {
			r := s.Boxes[s.BoxByID(id)].Rect
			pins[id] = snap(graph.Point{X: r.X + dx, Y: r.Y + dy})
		}
	}
	return pins
}

func (v *diagramView) previewMove() {
	pins := v.movedPins()
	v.drag.moved = pins
	v.preview = build(edit.SetPins(v.body, pins), v.p.ascii())
}

func (v *diagramView) finishMove() {
	pins := v.drag.moved
	v.drag = dragState{}
	v.preview = nil
	if len(pins) == 0 {
		return
	}
	v.change("Moved "+plural(len(pins), "node"), func(body []string) []string { return edit.SetPins(body, pins) })
}

func (v *diagramView) marqueeRect() graph.Rect {
	a, b := v.drag.start, v.drag.last
	x0, x1 := min(a.X, b.X), max(a.X, b.X)
	y0, y1 := min(a.Y, b.Y), max(a.Y, b.Y)
	return graph.Rect{X: x0, Y: y0, W: x1 - x0 + 1, H: y1 - y0 + 1}
}

func (v *diagramView) marqueeSelect() {
	r := v.marqueeRect()
	v.selection = nil
	for _, b := range v.pic.scene.Boxes {
		if b.Role == graph.RoleNode && r.Overlaps(b.Rect) {
			v.selection = append(v.selection, nodeItem(b.ID))
		}
	}
	if len(v.selection) > 0 {
		v.focus = v.selection[len(v.selection)-1]
	}
}

func (v *diagramView) release(e plugin.MouseEvent, at graph.Point) {
	d := v.drag
	switch d.kind {
	case dragMove:
		v.drag.last = at
		v.previewMove()
		v.finishMove()
	case dragConnect:
		v.drag = dragState{}
		target, _ := v.itemAt(at)
		switch {
		case target.kind == itemNode && target.id != d.from.id:
			v.connectTo(d.from.id, target.id)
		case target.kind == itemNode:
			v.connectTo(d.from.id, d.from.id)
		case v.canvas.Contains(e.X, e.Y):
			drop := graph.Point{X: at.X - 4, Y: at.Y - 1}
			v.addNode(&drop, d.from.id)
		}
	case dragMarquee:
		v.drag = dragState{}
		if len(v.selection) > 0 {
			v.say("Selected %s", plural(len(v.selection), "node"))
		}
	default:
		v.drag = dragState{}
	}
}

func (v *diagramView) contextMenu(e plugin.MouseEvent, at graph.Point) {
	v.p.h.PopupMenu(e.ScreenX, e.ScreenY, v.contextItems(at))
}

func (v *diagramView) contextItems(at graph.Point) []plugin.MenuItem {
	var items []plugin.MenuItem
	add := func(id string) {
		for _, a := range viewActions {
			if a.id == id {
				items = append(items, v.menuItem(a))
			}
		}
	}
	switch v.focus.kind {
	case itemNode:
		add("rename")
		add("add-next")
		add("connect")
		items = append(items, plugin.Submenu("Shape", v.groupItems(groupNode, isRadio)...))
		add("group")
		add("ungroup")
		items = append(items, plugin.Separator())
		add("delete")
	case itemEdge:
		add("rename")
		add("line-style")
		add("reverse")
		items = append(items, plugin.Separator())
		add("delete")
	default:
		pin := at
		items = append(items, plugin.ActionItem("Add Node Here", func() { v.addNode(&pin, "") }))
		add("auto-layout")
		add("flip-direction")
		add("select-all")
	}
	return items
}
