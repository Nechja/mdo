package core

import (
	"slices"
	"strings"

	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/keys"
)

const (
	recentCommandsOption = "recent_commands"
	recentCommandsLimit  = 8
)

func (p *Plugin) loadRecentCommands() {
	for _, id := range p.h.Options().Strings(recentCommandsOption, nil) {
		p.recent = append(p.recent, id)
	}
}

func (p *Plugin) rememberCommand(id string) {
	p.recent = slices.DeleteFunc(p.recent, func(other string) bool { return other == id })
	p.recent = append([]string{id}, p.recent...)
	if len(p.recent) > recentCommandsLimit {
		p.recent = p.recent[:recentCommandsLimit]
	}
	stored := make([]any, len(p.recent))
	for i, id := range p.recent {
		stored[i] = id
	}
	_ = p.h.SetOption(recentCommandsOption, stored)
}

func commandLabel(c plugin.Command) string {
	if c.Category == "" {
		return c.Title
	}
	return c.Category + ": " + c.Title
}

func (p *Plugin) paletteItems() []plugin.PickItem {
	byID := map[string]plugin.Command{}
	var ordered []plugin.Command
	for _, c := range p.h.Commands() {
		if c.Hidden || c.ID == "view.command-palette" || !p.h.CommandEnabled(c.ID) {
			continue
		}
		byID[c.ID] = c
		ordered = append(ordered, c)
	}
	var items []plugin.PickItem
	used := map[string]bool{}
	for _, id := range p.recent {
		if c, ok := byID[id]; ok {
			used[id] = true
			items = append(items, paletteItem(c, p.h.CommandKeys(id), "Recently used"))
		}
	}
	slices.SortStableFunc(ordered, func(a, b plugin.Command) int { return strings.Compare(commandLabel(a), commandLabel(b)) })
	for _, c := range ordered {
		if !used[c.ID] {
			items = append(items, paletteItem(c, p.h.CommandKeys(c.ID), "Commands"))
		}
	}
	return items
}

const viewCommandBoost = 16

func paletteItem(c plugin.Command, hint, section string) plugin.PickItem {
	item := plugin.PickItem{Label: commandLabel(c), Hint: hint, Section: section, Data: c.ID}
	if len(c.Keywords) > 0 {
		item.FilterText = item.Label + " " + strings.Join(c.Keywords, " ")
	}
	if c.Scope == plugin.ScopeView || c.Preferred != nil && c.Preferred() {
		item.Boost = viewCommandBoost
	}
	return item
}

func (p *Plugin) commandPalette() {
	p.h.Pick(plugin.PickOptions{
		Title:       "Command Palette",
		Placeholder: "Type a command",
		Items:       p.paletteItems(),
		EmptyText:   "No matching commands",
		OnAccept: func(item plugin.PickItem) {
			id := item.Data.(string)
			p.rememberCommand(id)
			p.h.RunChosenCommand(id)
		},
	})
}

var shortcutCategoryOrder = []string{
	plugin.MenuFile, plugin.MenuEdit, plugin.MenuSelection, plugin.MenuView, plugin.MenuInsert,
	plugin.MenuFormat, plugin.MenuTools, plugin.MenuGo, plugin.MenuHelp,
}

func categoryRank(category string) int {
	if i := slices.Index(shortcutCategoryOrder, category); i >= 0 {
		return i
	}
	return len(shortcutCategoryOrder)
}

func (p *Plugin) keyboardShortcuts() {
	var items []plugin.PickItem
	commands := p.h.Commands()
	slices.SortStableFunc(commands, func(a, b plugin.Command) int {
		if c := categoryRank(a.Category) - categoryRank(b.Category); c != 0 {
			return c
		}
		if c := strings.Compare(a.Category, b.Category); c != 0 {
			return c
		}
		return strings.Compare(a.Title, b.Title)
	})
	for _, c := range commands {
		bindings := p.h.SendableCommandKeys(c.ID)
		if len(bindings) == 0 {
			continue
		}
		shown := make([]string, len(bindings))
		for i, b := range bindings {
			shown[i] = keys.Display(b)
		}
		items = append(items, plugin.PickItem{
			Label: c.Title, Hint: strings.Join(shown, "  "), Section: c.Category,
			FilterText: c.Title + " " + c.Category + " " + strings.Join(bindings, " "), Data: c.ID,
		})
	}
	p.h.Pick(plugin.PickOptions{
		Title:       "Keyboard Shortcuts",
		Placeholder: "Search commands and keys",
		Items:       items,
		OnAccept:    func(item plugin.PickItem) { p.h.RunChosenCommand(item.Data.(string)) },
	})
}
