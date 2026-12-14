package pixels

import (
	"slices"
	"strings"
	"unicode"

	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
)

type actionGroup int

const (
	groupEdit actionGroup = iota
	groupTool
	groupSelection
	groupCanvas
	groupPalette
	groupView
	groupFile
	groupHelp
)

type action struct {
	id       string
	title    string
	short    string
	keys     []string
	group    actionGroup
	radio    bool
	keepsPen bool
	run      func(v *canvasView)
	enabled  func(v *canvasView) bool
	checked  func(v *canvasView) bool
}

func (a action) allowed(v *canvasView) bool { return a.enabled == nil || a.enabled(v) }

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

func hasSelection(v *canvasView) bool { return v.ed.HasSelection() }

func toolActions() []action {
	out := make([]action, 0, toolCount)
	for t := tool(0); t < toolCount; t++ {
		target := t
		spec := toolSpecs[t]
		out = append(out, action{
			id: "tool-" + spec.id, title: "Tool: " + spec.name, short: spec.name, keys: []string{spec.key},
			group: groupTool, radio: true,
			run:     func(v *canvasView) { v.setTool(target) },
			checked: func(v *canvasView) bool { return v.tool == target },
		})
	}
	return out
}

func shiftAction(id, title, key string, dx, dy int) action {
	return action{
		id: id, title: title, keys: []string{key}, group: groupCanvas,
		run: func(v *canvasView) { v.apply(func(c *px.Canvas) px.Rect { return c.Shift(dx, dy, true) }) },
	}
}

var canvasActions = slices.Concat([]action{
	{id: "undo", title: "Undo", keys: []string{"ctrl+z"}, group: groupEdit, run: (*canvasView).undo},
	{id: "redo", title: "Redo", keys: []string{"ctrl+y", "ctrl+shift+z"}, group: groupEdit, run: (*canvasView).redo},
}, toolActions(), []action{
	{id: "select-all", title: "Select All", keys: []string{"ctrl+a"}, group: groupSelection, run: (*canvasView).selectAll},
	{id: "deselect", title: "Deselect", group: groupSelection, run: (*canvasView).deselect, enabled: hasSelection},
	{id: "copy", title: "Copy", keys: []string{"ctrl+c"}, group: groupSelection, run: (*canvasView).copy},
	{id: "cut", title: "Cut", keys: []string{"ctrl+x"}, group: groupSelection, run: (*canvasView).cut, enabled: hasSelection},
	{id: "paste", title: "Paste", keys: []string{"ctrl+v"}, group: groupSelection, run: (*canvasView).pasteClipboard},
	{id: "delete", title: "Delete Selection", keys: []string{"delete", "backspace"}, group: groupSelection, run: (*canvasView).deleteSelection, enabled: hasSelection},
	{id: "flip-horizontal", title: "Flip Horizontal", keys: []string{"H"}, group: groupSelection, run: func(v *canvasView) { v.flip(true) }},
	{id: "flip-vertical", title: "Flip Vertical", keys: []string{"V"}, group: groupSelection, run: func(v *canvasView) { v.flip(false) }},
	{id: "rotate-right", title: "Rotate 90° Right", keys: []string{"R"}, group: groupSelection, run: func(v *canvasView) { v.rotate(true) }},
	{id: "rotate-left", title: "Rotate 90° Left", keys: []string{"L"}, group: groupSelection, run: func(v *canvasView) { v.rotate(false) }},
	{id: "crop-selection", title: "Crop to Selection", keys: []string{"C"}, group: groupSelection, run: (*canvasView).cropToSelection, enabled: hasSelection},
	{
		id: "transparent-paste", title: "Transparent Paste", keys: []string{"T"}, group: groupSelection,
		run: (*canvasView).toggleTransparentPaste, checked: func(v *canvasView) bool { return v.ed.TransparentPaste() },
	},
	{id: "resize", title: "Resize Canvas…", keys: []string{"S"}, group: groupCanvas, run: (*canvasView).promptResize},
	{id: "crop-content", title: "Crop to Content", keys: []string{"K"}, group: groupCanvas, run: (*canvasView).cropToContent},
	{id: "scale-double", title: "Scale 2×", keys: []string{"D"}, group: groupCanvas, run: (*canvasView).scaleDouble},
	{id: "scale-half", title: "Scale ½", keys: []string{"A"}, group: groupCanvas, run: (*canvasView).scaleHalf},
	shiftAction("shift-left", "Shift Left with Wrap", "alt+left", -1, 0),
	shiftAction("shift-right", "Shift Right with Wrap", "alt+right", 1, 0),
	shiftAction("shift-up", "Shift Up with Wrap", "alt+up", 0, -1),
	shiftAction("shift-down", "Shift Down with Wrap", "alt+down", 0, 1),
	{id: "clear", title: "Clear Canvas", keys: []string{"W"}, group: groupCanvas, run: (*canvasView).clear},
	{id: "add-colour", title: "Add Colour…", keys: []string{"N"}, group: groupPalette, run: (*canvasView).promptAddColour},
	{id: "edit-colour", title: "Edit Colour…", keys: []string{"E"}, group: groupPalette, run: (*canvasView).promptEditColour},
	{id: "replace-colour", title: "Replace Colour…", keys: []string{"Y"}, group: groupPalette, run: (*canvasView).pickReplaceColour},
	{id: "remove-unused", title: "Remove Unused Colours", keys: []string{"U"}, group: groupPalette, run: (*canvasView).removeUnusedColours},
	{id: "swap-colours", title: "Swap Primary and Secondary", keys: []string{"x"}, group: groupPalette, keepsPen: true, run: (*canvasView).swapColours},
	{id: "next-colour", title: "Next Colour", keys: []string{"."}, group: groupPalette, keepsPen: true, run: func(v *canvasView) { v.stepColour(1) }},
	{id: "previous-colour", title: "Previous Colour", keys: []string{","}, group: groupPalette, keepsPen: true, run: func(v *canvasView) { v.stepColour(-1) }},
	{id: "flag-palette", title: "Palette from Flag…", keys: []string{"P"}, group: groupPalette, run: (*canvasView).pickFlagPalette},
	{id: "zoom-in", title: "Zoom In", keys: []string{"+", "="}, group: groupView, run: (*canvasView).zoomIn},
	{id: "zoom-out", title: "Zoom Out", keys: []string{"-"}, group: groupView, run: (*canvasView).zoomOut},
	{id: "zoom-fit", title: "Zoom to Fit", keys: []string{"0"}, group: groupView, run: (*canvasView).zoomFit},
	{id: "grid", title: "Pixel Grid", keys: []string{"g"}, group: groupView, run: (*canvasView).toggleGrid, checked: func(v *canvasView) bool { return v.grid }},
	{id: "mirror", title: "Cycle Mirror Mode", keys: []string{"m"}, group: groupView, run: (*canvasView).cycleMirror},
	{id: "brush-smaller", title: "Smaller Brush", keys: []string{"["}, group: groupView, run: func(v *canvasView) { v.resizeBrush(-1) }},
	{id: "brush-larger", title: "Larger Brush", keys: []string{"]"}, group: groupView, run: func(v *canvasView) { v.resizeBrush(1) }},
	{
		id: "brush-round", title: "Round Brush", keys: []string{"b"}, group: groupView,
		run: (*canvasView).toggleBrushShape, checked: func(v *canvasView) bool { return v.brush.Shape == px.RoundBrush },
	},
	{id: "filled", title: "Filled Shapes", keys: []string{"t"}, group: groupView, run: (*canvasView).toggleFilled, checked: func(v *canvasView) bool { return v.filled }},
	{
		id: "constrain", title: "Constrain Shapes", keys: []string{"q"}, group: groupView,
		run: (*canvasView).toggleConstrained, checked: func(v *canvasView) bool { return v.constrained },
	},
	{id: "global-fill", title: "Global Fill", keys: []string{"c"}, group: groupView, run: (*canvasView).toggleFillMode, checked: func(v *canvasView) bool { return v.globalFill }},
	{id: "pen", title: "Pen Down", keys: []string{"d"}, group: groupView, keepsPen: true, run: (*canvasView).togglePen, checked: func(v *canvasView) bool { return v.penDown }},
	{
		id: "half", title: "Paint the Lower Half Pixel", keys: []string{"tab"}, group: groupView,
		run: (*canvasView).toggleHalf, checked: func(v *canvasView) bool { return v.lowerHalf },
		enabled: func(v *canvasView) bool { return v.zoom == 1 },
	},
	{id: "import-png", title: "Import PNG…", keys: []string{"I"}, group: groupFile, run: (*canvasView).promptImport},
	{id: "export-png", title: "Export PNG…", keys: []string{"O"}, group: groupFile, run: (*canvasView).promptExport},
})

func actionForKey(e plugin.KeyEvent) (action, bool) {
	for _, a := range canvasActions {
		for _, key := range a.keys {
			if key == e.Key || (e.Text != "" && key == e.Text) {
				return a, true
			}
		}
	}
	return action{}, false
}

func (v *canvasView) run(a action) {
	if !a.keepsPen {
		v.finishPen()
	}
	if !a.allowed(v) {
		return
	}
	a.run(v)
}

func (p *Plugin) registerCanvasCommands() {
	for _, a := range canvasActions {
		a := a
		p.h.AddCommand(plugin.Command{
			ID: ID + "." + a.id, Title: a.title, Category: category,
			Enabled: func() bool {
				v := p.activeView()
				return v != nil && a.allowed(v)
			},
			Checked: p.commandChecked(a),
			Run: func() {
				if v := p.activeView(); v != nil {
					v.run(a)
				}
			},
		})
	}
}

func (p *Plugin) commandChecked(a action) func() bool {
	if a.checked == nil {
		return nil
	}
	return func() bool {
		v := p.activeView()
		return v != nil && a.checked(v)
	}
}

func (v *canvasView) menuItem(a action) plugin.MenuItem {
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

func (v *canvasView) groupItems(group actionGroup) []plugin.MenuItem {
	var items []plugin.MenuItem
	for _, a := range canvasActions {
		if a.group == group {
			items = append(items, v.menuItem(a))
		}
	}
	return items
}

func (v *canvasView) Menu() (string, []plugin.MenuItem) {
	if v.menu == nil {
		v.menu = v.buildMenu()
	}
	return "Pixels", v.menu
}

func (v *canvasView) switchDrawing() {
	lines := v.doc.Buffer().Lines()
	v.p.pickDrawing(v.doc, lines, px.FindBlocks(lines))
}

func (v *canvasView) buildMenu() []plugin.MenuItem {
	items := v.groupItems(groupEdit)
	items = append(items,
		plugin.Separator(),
		plugin.Submenu("Tool", v.groupItems(groupTool)...),
		plugin.Submenu("Selection", v.groupItems(groupSelection)...),
		plugin.Submenu("Canvas", v.groupItems(groupCanvas)...),
		plugin.Submenu("Palette", v.groupItems(groupPalette)...),
		plugin.Submenu("Options", v.groupItems(groupView)...),
		plugin.Separator(),
	)
	items = append(items, v.groupItems(groupFile)...)
	items = append(items, plugin.MenuItem{
		Title:   "Switch Drawing…",
		Enabled: func() bool { return v.siblings > 1 },
		Run:     v.switchDrawing,
	})
	items = append(items, plugin.Separator())
	items = append(items, v.groupItems(groupHelp)...)
	return append(items, plugin.CommandItem("view.write"))
}

func parseSide(text string) (int, bool) {
	value := 0
	text = strings.TrimSpace(text)
	if text == "" || len(text) > 4 {
		return 0, false
	}
	for _, r := range text {
		if r < '0' || r > '9' {
			return 0, false
		}
		value = value*10 + int(r-'0')
	}
	return value, true
}

func parseSize(text string) (width, height int, ok bool) {
	normalised := strings.NewReplacer("×", "x", "X", "x", "*", "x", ",", "x").Replace(strings.TrimSpace(text))
	left, right, found := strings.Cut(normalised, "x")
	if !found {
		fields := strings.Fields(normalised)
		switch len(fields) {
		case 1:
			left, right = fields[0], fields[0]
		case 2:
			left, right = fields[0], fields[1]
		default:
			return 0, 0, false
		}
	}
	width, okWidth := parseSide(left)
	height, okHeight := parseSide(right)
	return width, height, okWidth && okHeight
}
