package testplugin

import (
	"fmt"
	"strings"
	"time"

	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

const slowSearchTime = 250 * time.Millisecond

func (p *Plugin) registerDialogs() {
	p.command("pick-static", "Pick From Sections", p.pickFromSections)
	p.command("pick-async", "Pick With a Slow Search", p.pickWithSlowSearch)
	p.command("prompt-name", "Prompt for a Name", p.promptForName)
	p.command("confirm", "Ask a Question", p.askQuestion)
	p.command("popup", "Open a Popup Menu", p.openPopupMenu)
	p.documentCommand("context-at-cursor", "Open the Context Menu at the Cursor", p.openContextMenuAtCursor)
	p.command("toasts", "Show Every Toast Level", p.showEveryToast)
	p.command("calm-toasts", "Show the Calm Toast Levels", p.showCalmToasts)
}

type produce struct {
	name, kind, colour string
}

var produceCatalog = []produce{
	{"Apple", "Fruit", "red"}, {"Banana", "Fruit", "yellow"}, {"Cherry", "Fruit", "dark red"},
	{"Carrot", "Vegetable", "orange"}, {"Leek", "Vegetable", "green"},
}

func (p *Plugin) pickFromSections() {
	var items []plugin.PickItem
	for _, item := range produceCatalog {
		items = append(items, plugin.PickItem{
			Label: item.name, Detail: item.colour, Section: item.kind, Hint: strings.ToLower(item.kind),
			Icon: icons.Tag, HasIcon: true, Data: item,
		})
	}
	p.h.Pick(plugin.PickOptions{
		Title: "Produce", Placeholder: "Pick something to eat", Items: items, EmptyText: "Nothing edible matches",
		Preview: func(item plugin.PickItem) []string {
			chosen := item.Data.(produce)
			return []string{"# " + chosen.name, "", "Kind: " + chosen.kind, "Colour: " + chosen.colour}
		},
		OnHighlight: func(item plugin.PickItem) { p.h.SetStatusMessage("Highlighted " + item.Label) },
		OnAccept:    func(item plugin.PickItem) { p.h.Toast(plugin.ToastSuccess, "Picked "+item.Label) },
		OnCancel:    func() { p.events.add("pick cancelled") },
	})
}

func slowSearch(query string) []plugin.PickItem {
	time.Sleep(slowSearchTime)
	if query == "" {
		return nil
	}
	var items []plugin.PickItem
	for i := 1; i <= 3; i++ {
		items = append(items, plugin.PickItem{Label: fmt.Sprintf("%s result %d", query, i), Detail: "found slowly"})
	}
	return items
}

func (p *Plugin) pickWithSlowSearch() {
	p.h.Pick(plugin.PickOptions{
		Title: "Slow Search", Placeholder: "Type to search", Unfiltered: true, EmptyText: "Type to search",
		OnQuery: func(query string, picker plugin.Picker) {
			picker.SetBusy(true)
			p.h.Go(func() any { return slowSearch(query) }, func(result any) {
				if picker.Query() != query {
					return
				}
				picker.SetItems(result.([]plugin.PickItem))
				picker.SetBusy(false)
			})
		},
		OnAccept: func(item plugin.PickItem) { p.events.add("slow search accepted %q", item.Label) },
	})
}

var knownNames = []string{"alice", "bob", "carol"}

func (p *Plugin) promptForName() {
	p.h.Prompt(plugin.PromptOptions{
		Title: "Name", Label: "A name without spaces", Initial: "al", Placeholder: "alice",
		Validate: func(value string) string {
			switch {
			case value == "":
				return "A name is required"
			case strings.Contains(value, " "):
				return "Names cannot contain spaces"
			}
			return ""
		},
		Complete: func(value string) []string {
			var matches []string
			for _, name := range knownNames {
				if strings.HasPrefix(name, value) {
					matches = append(matches, name)
				}
			}
			return matches
		},
		OnAccept: func(value string) { p.events.add("prompt accepted %q", value) },
		OnCancel: func() { p.events.add("prompt cancelled") },
	})
}

func (p *Plugin) askQuestion() {
	p.h.Confirm(plugin.ConfirmOptions{
		Title: "Question", Message: "Is the plugin API complete?",
		Buttons:  []plugin.Button{{Label: "Yes", Default: true}, {Label: "No", Danger: true}, {Label: "Maybe"}},
		OnChoice: func(index int) { p.events.add("confirm choice %d", index) },
	})
}

func (p *Plugin) popupItems() []plugin.MenuItem {
	return []plugin.MenuItem{
		plugin.ActionItem("Popup Action", func() { p.events.add("popup action ran") }),
		plugin.Separator(),
		plugin.CommandItem(ID + ".toggle-flag"),
		plugin.Submenu("More", plugin.ActionItem("Nested Popup Action", func() { p.events.add("nested popup action ran") })),
	}
}

func (p *Plugin) openPopupMenu() {
	x, y, ok := p.h.CursorScreenPosition()
	if !ok {
		width, height := p.h.ScreenSize()
		x, y = width/2, height/2
	}
	p.h.PopupMenu(x, y+1, p.popupItems())
}

func (p *Plugin) openContextMenuAtCursor(d plugin.Document) {
	x, y, ok := p.h.CursorScreenPosition()
	if !ok {
		return
	}
	pos := d.Buffer().Cursor()
	info := plugin.ContextInfo{Target: plugin.ContextEditor, Doc: d, Pos: pos, Path: d.Path()}
	if m, found := misspellingAt(d, pos); found {
		info.Tags = []any{m}
	}
	p.h.ShowContextMenu(info, x, y+1)
}

func (p *Plugin) showEveryToast() {
	p.h.Toast(plugin.ToastInfo, "Info toast")
	p.h.Toast(plugin.ToastSuccess, "Success toast")
	p.h.Toast(plugin.ToastWarn, "Warning toast")
	p.h.Toast(plugin.ToastError, "Error toast")
}

func (p *Plugin) showCalmToasts() {
	p.h.Toast(plugin.ToastInfo, "Info toast")
	p.h.Toast(plugin.ToastSuccess, "Success toast")
}
