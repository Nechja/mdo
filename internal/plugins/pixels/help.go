package pixels

import (
	"strings"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
)

var groupNames = map[actionGroup]string{
	groupEdit: "Edit", groupTool: "Tool", groupSelection: "Selection", groupCanvas: "Canvas",
	groupPalette: "Palette", groupView: "Options", groupFile: "File", groupHelp: "Help",
}

var basicKeys = []plugin.PickItem{
	{Label: "Move the cursor", Hint: "Arrows"},
	{Label: "Move 4 pixels at a time", Hint: "Shift+Arrows"},
	{Label: "Paint, fill or place a shape corner", Hint: "Space  Enter"},
	{Label: "Pick colour 1 to 9", Hint: "1 … 9"},
	{Label: "Move to the tools, options, colours and view bar", Hint: "Tab  Shift+Tab"},
	{Label: "Cancel, deselect, then back to editing text", Hint: "Esc"},
}

func init() {
	canvasActions = append(canvasActions, action{id: "canvas-keys", title: "Canvas Keys…", keys: []string{"?"}, group: groupHelp, run: (*canvasView).showKeys})
}

func (p *Plugin) reopenHint() string {
	if shown := p.h.CommandKeys(editCommand); shown != "" {
		return shown
	}
	return "Tools › Edit Drawing"
}

func (a action) keyHint() string {
	shown := []string{a.shortcut()}
	for _, key := range a.keys[1:] {
		shown = append(shown, keys.Display(key))
	}
	return strings.Join(shown, "  ")
}

func (v *canvasView) showKeys() {
	items := make([]plugin.PickItem, 0, len(basicKeys)+len(canvasActions))
	for _, item := range basicKeys {
		item.Section = "Basics"
		item.FilterText = item.Label + " " + item.Hint
		items = append(items, item)
	}
	for _, a := range canvasActions {
		if a.group == groupHelp {
			continue
		}
		hint := ""
		if len(a.keys) > 0 {
			hint = a.keyHint()
		}
		items = append(items, plugin.PickItem{
			Label: a.title, Hint: hint, Section: groupNames[a.group],
			FilterText: a.title + " " + groupNames[a.group] + " " + hint, Data: a.id,
		})
	}
	v.p.h.Pick(plugin.PickOptions{
		Title: "Pixels Keys", Placeholder: "Search canvas keys", Items: items,
		OnAccept: func(item plugin.PickItem) {
			id, ok := item.Data.(string)
			if !ok {
				return
			}
			for _, a := range canvasActions {
				if a.id == id && !v.closed {
					v.run(a)
				}
			}
		},
	})
}
