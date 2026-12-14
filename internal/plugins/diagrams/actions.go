package diagrams

import (
	"unicode"

	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
)

type actionGroup int

const (
	groupEdit actionGroup = iota
	groupNode
	groupConnection
	groupArrange
	groupView
)

type action struct {
	id      string
	title   string
	short   string
	keys    []string
	group   actionGroup
	radio   bool
	run     func(v *diagramView)
	enabled func(v *diagramView) bool
	checked func(v *diagramView) bool
}

func (a action) allowed(v *diagramView) bool { return a.enabled == nil || a.enabled(v) }

func (a action) menuTitle() string {
	if a.short != "" {
		return a.short
	}
	return a.title
}

func (a action) shortcut() string {
	if len(a.keys) == 0 {
		return ""
	}
	key := a.keys[0]
	if runes := []rune(key); len(runes) == 1 && unicode.IsUpper(runes[0]) {
		return "Shift+" + key
	}
	return keys.Display(key)
}

func editable(v *diagramView) bool { return v.editable() }

func nodeFocused(v *diagramView) bool { return v.editable() && v.focus.kind == itemNode }

func edgeFocused(v *diagramView) bool { return v.editable() && v.focus.kind == itemEdge }

func hasTargets(v *diagramView) bool { return v.editable() && len(v.targets()) > 0 }

func directionAction(d graph.Direction, name string) action {
	return action{
		id: "direction-" + d.String(), title: "Direction: " + name, short: name, group: groupArrange, radio: true,
		run:     func(v *diagramView) { v.setDirection(d) },
		enabled: editable,
		checked: func(v *diagramView) bool { return v.diagram().Direction == d },
	}
}

func shapeAction(c shapeChoice) action {
	return action{
		id: "shape-" + c.name, title: "Shape: " + c.name, short: c.name, group: groupNode, radio: true,
		run:     func(v *diagramView) { v.setShape(c.shape) },
		enabled: nodeFocused,
		checked: func(v *diagramView) bool {
			n := v.focusedNode()
			return n != nil && n.Shape == c.shape
		},
	}
}

var viewActions = func() []action {
	out := []action{
		{id: "undo", title: "Undo", keys: []string{"ctrl+z"}, group: groupEdit, run: (*diagramView).undo},
		{id: "redo", title: "Redo", keys: []string{"ctrl+y", "ctrl+shift+z"}, group: groupEdit, run: (*diagramView).redo},
		{id: "select-all", title: "Select All", keys: []string{"ctrl+a"}, group: groupEdit, run: (*diagramView).selectAll},
		{id: "mark", title: "Add to Selection", keys: []string{"space"}, group: groupEdit, run: (*diagramView).toggleMark},
		{id: "delete", title: "Delete", keys: []string{"delete", "backspace"}, group: groupEdit, run: (*diagramView).deleteSelection, enabled: hasTargets},
		{id: "add-node", title: "Add Node", keys: []string{"n", "insert"}, group: groupNode, run: func(v *diagramView) { v.addNode(nil, "") }, enabled: editable},
		{id: "add-next", title: "Add Connected Node", keys: []string{"a"}, group: groupNode, run: (*diagramView).addConnected, enabled: editable},
		{id: "rename", title: "Edit Label", keys: []string{"enter", "f2", "e"}, group: groupNode, run: (*diagramView).startEditingFocus, enabled: hasTargets},
		{id: "next-shape", title: "Next Shape", keys: []string{"s"}, group: groupNode, run: func(v *diagramView) { v.cycleShape(1) }, enabled: hasTargets},
		{id: "pick-shape", title: "Change Shape…", keys: []string{"S"}, group: groupNode, run: (*diagramView).pickShape, enabled: nodeFocused},
		{id: "connect", title: "Connect…", keys: []string{"c"}, group: groupConnection, run: (*diagramView).startConnect, enabled: nodeFocused},
		{id: "line-style", title: "Next Line Style", keys: []string{"l"}, group: groupConnection, run: (*diagramView).cycleStroke, enabled: edgeFocused},
		{id: "reverse", title: "Reverse Connection", keys: []string{"r"}, group: groupConnection, run: (*diagramView).reverseEdge, enabled: edgeFocused},
		{id: "group", title: "Group…", keys: []string{"g"}, group: groupArrange, run: (*diagramView).groupSelection, enabled: hasTargets},
		{id: "ungroup", title: "Ungroup", keys: []string{"G"}, group: groupArrange, run: (*diagramView).ungroup, enabled: nodeFocused},
		{id: "auto-layout", title: "Auto-Layout", keys: []string{"L"}, group: groupArrange, run: (*diagramView).autoLayout, enabled: editable},
		{id: "flip-direction", title: "Switch Direction", keys: []string{"d"}, group: groupArrange, run: (*diagramView).toggleDirection, enabled: editable},
		directionAction(graph.TopDown, "Top to Bottom"),
		directionAction(graph.LeftRight, "Left to Right"),
		directionAction(graph.BottomUp, "Bottom to Top"),
		directionAction(graph.RightLeft, "Right to Left"),
		{id: "zoom-in", title: "Zoom In", keys: []string{"+", "="}, group: groupView, run: func(v *diagramView) { v.setZoom(1) }},
		{id: "zoom-out", title: "Zoom Out", keys: []string{"-"}, group: groupView, run: func(v *diagramView) { v.setZoom(2) }},
		{id: "zoom-reset", title: "Actual Size and Centre", keys: []string{"0"}, group: groupView, run: (*diagramView).resetView},
		{id: "grid", title: "Snap Grid", keys: []string{"#"}, group: groupView, run: func(v *diagramView) { v.grid = !v.grid }, checked: func(v *diagramView) bool { return v.grid }},
	}
	for _, c := range shapeChoices {
		out = append(out, shapeAction(c))
	}
	return out
}()

func init() {
	viewActions = append(viewActions, action{id: "keys", title: "Diagram Keys…", keys: []string{"?"}, group: groupView, run: (*diagramView).showKeys})
}

var basicKeys = []plugin.PickItem{
	{Label: "Select the nearest node that way", Hint: "Arrows"},
	{Label: "Next or previous node and connection", Hint: "Tab  Shift+Tab"},
	{Label: "Pan the canvas", Hint: "Alt+Arrows"},
	{Label: "Cancel, then back to Write", Hint: "Esc"},
}

func (v *diagramView) showKeys() {
	items := append([]plugin.PickItem(nil), basicKeys...)
	for i := range items {
		items[i].Section = "Moving around"
	}
	for _, a := range viewActions {
		if len(a.keys) == 0 || a.id == "keys" || a.enabled != nil && !v.editable() {
			continue
		}
		items = append(items, plugin.PickItem{Label: a.title, Hint: a.shortcut(), Section: "Commands", Data: a})
	}
	v.p.h.Pick(plugin.PickOptions{
		Title: "Diagram Keys", Placeholder: "Letter keys are commands while the diagram is open", Items: items,
		OnAccept: func(item plugin.PickItem) {
			if a, ok := item.Data.(action); ok {
				v.run(a)
			}
		},
	})
}

func (v *diagramView) focusedNode() *graph.Node {
	if v.focus.kind != itemNode {
		return nil
	}
	return v.diagram().Node(v.focus.id)
}

func actionForKey(e plugin.KeyEvent) (action, bool) {
	for _, a := range viewActions {
		for _, key := range a.keys {
			if key == e.Key || (e.Text != "" && key == e.Text) {
				return a, true
			}
		}
	}
	return action{}, false
}

func (v *diagramView) run(a action) {
	if v.editor != nil {
		v.commitEditor()
	}
	if !a.allowed(v) {
		if !v.editable() {
			v.change("", func(b []string) []string { return b })
		}
		return
	}
	a.run(v)
}

func (v *diagramView) menuItem(a action) plugin.MenuItem {
	item := plugin.MenuItem{
		Title: a.menuTitle(), Shortcut: a.shortcut(), Radio: a.radio,
		Run:     func() { v.run(a) },
		Enabled: func() bool { return a.allowed(v) },
	}
	if a.checked != nil {
		item.Checked = func() bool { return a.checked(v) }
	}
	return item
}

func (v *diagramView) groupItems(group actionGroup, filter func(a action) bool) []plugin.MenuItem {
	var items []plugin.MenuItem
	for _, a := range viewActions {
		if a.group == group && (filter == nil || filter(a)) {
			items = append(items, v.menuItem(a))
		}
	}
	return items
}

func isRadio(a action) bool { return a.radio }
func isPlain(a action) bool { return !a.radio }
func (v *diagramView) Menu() (string, []plugin.MenuItem) {
	if v.menu == nil {
		v.menu = v.buildMenu()
	}
	return "Diagram", v.menu
}

func (v *diagramView) menuItemByID(id string) plugin.MenuItem {
	for _, a := range viewActions {
		if a.id == id {
			return v.menuItem(a)
		}
	}
	return plugin.MenuItem{}
}

func (v *diagramView) buildMenu() []plugin.MenuItem {
	nodeItems := append(v.groupItems(groupNode, isPlain), plugin.Separator(), plugin.Submenu("Shape", v.groupItems(groupNode, isRadio)...))
	arrangeItems := append(v.groupItems(groupArrange, isPlain), plugin.Separator(), plugin.Submenu("Direction", v.groupItems(groupArrange, isRadio)...))
	return []plugin.MenuItem{
		v.menuItemByID("add-node"),
		v.menuItemByID("add-next"),
		v.menuItemByID("rename"),
		v.menuItemByID("connect"),
		plugin.Separator(),
		plugin.Submenu("Edit", v.groupItems(groupEdit, nil)...),
		plugin.Submenu("Node", nodeItems...),
		plugin.Submenu("Connection", v.groupItems(groupConnection, nil)...),
		plugin.Submenu("Arrange", arrangeItems...),
		plugin.Submenu("View", v.groupItems(groupView, nil)...),
		plugin.Separator(),
		plugin.CommandItem(insertCommand),
		plugin.CommandItem("view.write"),
	}
}
