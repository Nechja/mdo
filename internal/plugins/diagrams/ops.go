package diagrams

import (
	"fmt"
	"slices"
	"strings"

	"mdoffice/internal/core/diagram/edit"
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/plugin"
)

const (
	snapX = 2
	snapY = 1
)

type shapeChoice struct {
	shape graph.Shape
	name  string
}

var shapeChoices = []shapeChoice{
	{graph.ShapeRect, "Rectangle"},
	{graph.ShapeRound, "Rounded"},
	{graph.ShapeStadium, "Stadium"},
	{graph.ShapeDiamond, "Decision"},
	{graph.ShapeCircle, "Circle"},
	{graph.ShapeDatabase, "Database"},
	{graph.ShapeHexagon, "Hexagon"},
	{graph.ShapeSubroutine, "Subroutine"},
	{graph.ShapeParallelogram, "Input/Output"},
}

func shapeName(s graph.Shape) string {
	for _, c := range shapeChoices {
		if c.shape == s {
			return c.name
		}
	}
	return "Shape"
}

func snap(p graph.Point) graph.Point {
	x := max(0, p.X)
	x -= x % snapX
	return graph.Point{X: x, Y: max(0, p.Y-p.Y%snapY)}
}

func (v *diagramView) selectedNodes() []string {
	var ids []string
	for _, it := range v.targets() {
		if it.kind == itemNode {
			ids = append(ids, it.id)
		}
	}
	return ids
}

func (v *diagramView) targets() []item {
	if len(v.selection) > 0 {
		return v.selection
	}
	if v.focus.kind != itemNone {
		return []item{v.focus}
	}
	return nil
}

func (v *diagramView) selectOnly(it item) {
	v.marking = false
	v.focus = it
	v.selection = nil
	if it.kind != itemNone {
		v.selection = []item{it}
	}
	v.reveal(it)
}

func (v *diagramView) toggleSelected(it item) {
	if i := slices.Index(v.selection, it); i >= 0 {
		v.selection = slices.Delete(v.selection, i, i+1)
		return
	}
	v.selection = append(v.selection, it)
	v.focus = it
}

func (v *diagramView) isSelected(it item) bool { return slices.Contains(v.selection, it) }

func (v *diagramView) nodeBox(id string) (graph.Rect, bool) {
	s := v.shown().scene
	if i := s.BoxByID(id); i >= 0 {
		return s.Boxes[i].Rect, true
	}
	return graph.Rect{}, false
}

func (v *diagramView) addNode(at *graph.Point, from string) {
	var id string
	add := func(label string) func(body []string) []string {
		return func(body []string) []string {
			body, id = edit.AddNode(body, label, graph.ShapeRect)
			if from != "" {
				body = edit.AddEdge(body, from, id, "")
			}
			if at != nil {
				body = edit.SetPins(body, map[string]graph.Point{id: snap(*at)})
			}
			return body
		}
	}
	if !v.change("Added a node", add("New node")) || id == "" {
		return
	}
	v.selectOnly(nodeItem(id))
	v.startEditor(nodeItem(id), true)
	if v.editor != nil {
		v.editor.recreate = add
	}
}

func (v *diagramView) addConnected() {
	if v.focus.kind != itemNode {
		v.addNode(nil, "")
		return
	}
	v.addNode(nil, v.focus.id)
}

func (v *diagramView) connectTo(from, to string) {
	if from == "" || to == "" {
		return
	}
	edges := len(v.diagram().Edges)
	if v.change(fmt.Sprintf("Connected %s to %s", v.nodeLabel(from), v.nodeLabel(to)), func(body []string) []string {
		return edit.AddEdge(body, from, to, "")
	}) && len(v.diagram().Edges) > edges {
		v.selectOnly(edgeItem(len(v.diagram().Edges) - 1))
	}
}

func (v *diagramView) nodeLabel(id string) string {
	if n := v.diagram().Node(id); n != nil {
		switch {
		case n.Label != "":
			return strings.ReplaceAll(n.Label, "\n", " ")
		case n.Shape == graph.ShapeStart:
			return "start"
		case n.Shape == graph.ShapeEnd:
			return "end"
		}
	}
	return id
}

func (v *diagramView) startConnect() {
	if v.focus.kind != itemNode {
		v.say("Select the node to connect from first")
		return
	}
	from := v.focus
	v.connect = &from
	v.say("Connect from %s: pick the target with the arrows or Tab, Enter connects, Esc cancels", v.nodeLabel(from.id))
}

func (v *diagramView) finishConnect() {
	if v.connect == nil {
		return
	}
	from := v.connect.id
	v.connect = nil
	if v.focus.kind != itemNode {
		return
	}
	v.connectTo(from, v.focus.id)
}

func (v *diagramView) deleteSelection() {
	targets := v.targets()
	if len(targets) == 0 {
		v.say("Nothing selected to delete")
		return
	}
	var nodes []string
	var edges []int
	for _, it := range targets {
		switch it.kind {
		case itemNode:
			nodes = append(nodes, it.id)
		case itemEdge:
			edges = append(edges, it.edge)
		}
	}
	slices.Sort(edges)
	slices.Reverse(edges)
	what := describeItems(len(nodes), len(edges))
	if v.change("Deleted "+what, func(body []string) []string {
		for _, e := range edges {
			body = edit.DeleteEdge(body, e)
		}
		if len(nodes) > 0 {
			body = edit.DeleteNodes(body, nodes)
		}
		return body
	}) {
		v.selection = nil
		v.focus = item{}
		if n := v.nodes(); len(n) > 0 {
			v.focus = nodeItem(n[0].ID)
		}
	}
}

func describeItems(nodes, edges int) string {
	switch {
	case nodes > 0 && edges > 0:
		return plural(nodes, "node") + " and " + plural(edges, "connection")
	case edges > 0:
		return plural(edges, "connection")
	}
	return plural(nodes, "node")
}

func (v *diagramView) cycleShape(step int) {
	ids := v.selectedNodes()
	if len(ids) == 0 {
		if v.focus.kind == itemEdge {
			v.cycleStroke()
			return
		}
		v.say("Select a node to change its shape")
		return
	}
	current := v.diagram().Node(ids[0]).Shape
	index := 0
	for i, c := range shapeChoices {
		if c.shape == current {
			index = i
		}
	}
	next := shapeChoices[(index+step+len(shapeChoices))%len(shapeChoices)]
	v.setShape(next.shape)
}

func (v *diagramView) setShape(shape graph.Shape) {
	ids := v.selectedNodes()
	v.change("Shape: "+shapeName(shape), func(body []string) []string {
		for _, id := range ids {
			body = edit.SetShape(body, id, shape)
		}
		return body
	})
}

func (v *diagramView) pickShape() {
	if len(v.selectedNodes()) == 0 {
		v.say("Select a node to change its shape")
		return
	}
	items := make([]plugin.PickItem, len(shapeChoices))
	for i, c := range shapeChoices {
		items[i] = plugin.PickItem{Label: c.name, Data: c.shape}
	}
	v.p.h.Pick(plugin.PickOptions{
		Title: "Change Shape", Placeholder: "Which shape?", Items: items,
		OnAccept: func(it plugin.PickItem) { v.setShape(it.Data.(graph.Shape)) },
	})
}

var strokeOrder = []graph.Stroke{graph.StrokeSolid, graph.StrokeDotted, graph.StrokeThick}

func (v *diagramView) cycleStroke() {
	if v.focus.kind != itemEdge {
		v.say("Select a connection to change its line")
		return
	}
	e := v.diagram().Edges[v.focus.edge]
	next := strokeOrder[0]
	for i, s := range strokeOrder {
		if s == e.Stroke {
			next = strokeOrder[(i+1)%len(strokeOrder)]
		}
	}
	names := map[graph.Stroke]string{graph.StrokeSolid: "solid", graph.StrokeDotted: "dotted", graph.StrokeThick: "thick"}
	index := v.focus.edge
	v.change("Line: "+names[next], func(body []string) []string { return edit.SetEdgeStroke(body, index, next) })
}

func (v *diagramView) reverseEdge() {
	if v.focus.kind != itemEdge {
		v.say("Select a connection to reverse it")
		return
	}
	index := v.focus.edge
	v.change("Reversed the connection", func(body []string) []string { return edit.ReverseEdge(body, index) })
}

func (v *diagramView) groupSelection() {
	ids := v.selectedNodes()
	if len(ids) == 0 {
		v.say("Select the nodes to group first")
		return
	}
	v.p.h.Prompt(plugin.PromptOptions{
		Title: "Group", Label: "Name of the group", Initial: "Group",
		OnAccept: func(label string) {
			v.change("Grouped "+plural(len(ids), "node"), func(body []string) []string {
				body, _ = edit.Group(body, ids, label)
				return body
			})
		},
	})
}

func (v *diagramView) ungroup() {
	group := ""
	if v.focus.kind == itemNode {
		if n := v.diagram().Node(v.focus.id); n != nil {
			group = n.Parent
		}
	}
	if group == "" {
		v.say("The selected node is not in a group")
		return
	}
	v.change("Ungrouped", func(body []string) []string { return edit.Ungroup(body, group) })
}

func (v *diagramView) autoLayout() {
	if !v.change("Auto-layout: every node is placed automatically again", func(body []string) []string { return edit.ClearPins(body, nil) }) {
		v.say("Already laid out automatically")
	}
}

func (v *diagramView) setDirection(d graph.Direction) {
	v.change("Direction "+d.String(), func(body []string) []string { return edit.SetDirection(body, d) })
}

func (v *diagramView) toggleDirection() {
	if v.diagram().Direction.Horizontal() {
		v.setDirection(graph.TopDown)
		return
	}
	v.setDirection(graph.LeftRight)
}

func (v *diagramView) moveSelection(dx, dy int) {
	ids := v.selectedNodes()
	if len(ids) == 0 {
		v.say("Select a node to move it")
		return
	}
	pins := map[string]graph.Point{}
	for _, id := range ids {
		if r, ok := v.nodeBox(id); ok {
			pins[id] = snap(graph.Point{X: r.X + dx*snapX, Y: r.Y + dy*snapY})
		}
	}
	v.change("Moved "+plural(len(pins), "node"), func(body []string) []string { return edit.SetPins(body, pins) })
	if v.focus.kind != itemNone {
		v.reveal(v.focus)
	}
}

func (v *diagramView) selectAll() {
	v.selection = nil
	for _, n := range v.nodes() {
		v.selection = append(v.selection, nodeItem(n.ID))
	}
	if len(v.selection) > 0 && v.focus.kind == itemNone {
		v.focus = v.selection[0]
	}
	v.say("Selected %s", plural(len(v.selection), "node"))
}

func (v *diagramView) allItems() []item {
	var all []item
	for _, n := range v.nodes() {
		all = append(all, nodeItem(n.ID))
	}
	for i := range v.diagram().Edges {
		all = append(all, edgeItem(i))
	}
	return all
}

func (v *diagramView) cycleFocus(step int) {
	all := v.allItems()
	if v.connect != nil {
		all = slices.DeleteFunc(all, func(it item) bool { return it.kind != itemNode })
	}
	if len(all) == 0 {
		return
	}
	index := slices.Index(all, v.focus)
	if index < 0 {
		index = -step
		if step < 0 {
			index = 0
		}
	}
	next := all[(index+step+len(all))%len(all)]
	v.moveFocus(next)
}

func (v *diagramView) moveFocus(it item) {
	if v.connect != nil || v.marking || len(v.selection) > 1 {
		v.focus = it
		v.reveal(it)
		return
	}
	v.selectOnly(it)
}

func (v *diagramView) itemCenter(it item) (graph.Point, bool) {
	s := v.shown().scene
	switch it.kind {
	case itemNode:
		if r, ok := v.nodeBox(it.id); ok {
			return r.Center(), true
		}
	case itemEdge:
		for _, path := range s.Paths {
			if path.Edge == it.edge && len(path.Points) > 0 {
				return path.Points[len(path.Points)/2], true
			}
		}
	}
	return graph.Point{}, false
}

func (v *diagramView) focusToward(dx, dy int) {
	from, ok := v.itemCenter(v.focus)
	if !ok {
		if n := v.nodes(); len(n) > 0 {
			v.moveFocus(nodeItem(n[0].ID))
		}
		return
	}
	best, bestScore := item{}, 0
	for _, n := range v.nodes() {
		it := nodeItem(n.ID)
		if it == v.focus {
			continue
		}
		at, ok := v.itemCenter(it)
		if !ok {
			continue
		}
		ax, ay := at.X-from.X, (at.Y-from.Y)*2
		along := ax*dx + ay*dy
		if along <= 0 {
			continue
		}
		across := ax*dy - ay*dx
		if across < 0 {
			across = -across
		}
		score := along + 2*across
		if best.kind == itemNone || score < bestScore {
			best, bestScore = it, score
		}
	}
	if best.kind != itemNone {
		v.moveFocus(best)
	}
}

func (v *diagramView) toggleMark() {
	if v.focus.kind == itemNone {
		return
	}
	v.toggleSelected(v.focus)
	v.marking = len(v.selection) > 0
	v.say("%s selected", plural(len(v.selection), "item"))
}

func (v *diagramView) escape() {
	switch {
	case v.editor != nil:
		v.editor = nil
		v.say("Kept the old label")
	case v.drag.kind != dragNone:
		v.drag = dragState{}
		v.preview = nil
		v.say("Cancelled")
	case v.connect != nil:
		v.focus = *v.connect
		v.connect = nil
		v.say("Cancelled connecting")
	case v.escClears():
		v.selection = nil
		v.marking = false
		v.say("Cleared the selection")
	default:
		v.backToWrite()
	}
}
