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

type paletteEntry struct {
	command plugin.Command
	hint    string
	section string
}

func (p *Plugin) paletteEntries() []paletteEntry {
	byID := map[string]plugin.Command{}
	var ordered []plugin.Command
	for _, c := range p.h.Commands() {
		if c.Hidden || c.ID == "view.command-palette" || !p.h.CommandEnabled(c.ID) {
			continue
		}
		byID[c.ID] = c
		ordered = append(ordered, c)
	}
	var entries []paletteEntry
	used := map[string]bool{}
	for _, id := range p.recent {
		if c, ok := byID[id]; ok {
			used[id] = true
			entries = append(entries, paletteEntry{c, p.h.CommandKeys(id), "Recently used"})
		}
	}
	slices.SortStableFunc(ordered, func(a, b plugin.Command) int { return strings.Compare(commandLabel(a), commandLabel(b)) })
	for _, c := range ordered {
		if !used[c.ID] {
			entries = append(entries, paletteEntry{c, p.h.CommandKeys(c.ID), "Commands"})
		}
	}
	return entries
}

func paletteItems(entries []paletteEntry, query string) []plugin.PickItem {
	terms := strings.Fields(strings.ToLower(query))
	titles := make([]string, len(entries))
	for i, e := range entries {
		titles[i] = e.command.Title
	}
	intents := intendedCommands(query, titles)
	items := make([]plugin.PickItem, 0, len(entries))
	for _, e := range entries {
		if intents != nil && unsuited(e.command) {
			continue
		}
		items = append(items, paletteItem(e.command, e.hint, e.section, terms, intents))
	}
	return items
}

func unsuited(c plugin.Command) bool { return c.Preferred != nil && !c.Preferred() }

const viewCommandBoost = 16

func paletteItem(c plugin.Command, hint, section string, terms []string, intents []string) plugin.PickItem {
	item := plugin.PickItem{Label: commandLabel(c), Hint: hint, Section: section, Data: c.ID}
	var matched []string
	for _, keyword := range c.Keywords {
		if startsAWord(keyword, terms) {
			matched = append(matched, keyword)
		}
	}
	if rank := slices.Index(intents, c.ID); rank >= 0 {
		matched = append(matched, terms...)
		item.Boost += intentBonus - rank*intentStep
	}
	if len(matched) > 0 {
		item.FilterText = item.Label + " " + strings.Join(matched, " ")
	}
	if c.Scope == plugin.ScopeView || c.Preferred != nil && c.Preferred() {
		item.Boost += viewCommandBoost
	}
	return item
}

func startsAWord(phrase string, terms []string) bool {
	for _, word := range strings.Fields(strings.ToLower(phrase)) {
		for _, term := range terms {
			if len(term) > 1 && strings.HasPrefix(word, term) {
				return true
			}
		}
	}
	return false
}

func (p *Plugin) commandPalette() {
	entries := p.paletteEntries()
	p.h.Pick(plugin.PickOptions{
		Title:       "Command Palette",
		Placeholder: "Type a command",
		Items:       paletteItems(entries, ""),
		OnQuery:     func(query string, picker plugin.Picker) { picker.SetItems(paletteItems(entries, query)) },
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
