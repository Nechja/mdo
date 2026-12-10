package core

import (
	"path"
	"slices"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/vault"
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

const settingCommandPrefix = "settingsui.setting."

func searchedOnly(c plugin.Command) bool { return strings.HasPrefix(c.ID, settingCommandPrefix) }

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
		if c, ok := byID[id]; ok && !searchedOnly(c) {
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

func (p *Plugin) paletteContext() paletteContext {
	c := paletteContext{merging: p.h.CommandEnabled("git.abort-merge"), developer: p.h.CommandEnabled("git.log"), noTemplates: len(p.templateFiles()) == 0}
	for _, name := range settings.CodeMarkers {
		if _, err := p.h.FS().Stat(path.Join(p.h.VaultRoot(), name)); err == nil {
			c.developer = true
		}
	}
	return c
}

func paletteItems(entries []paletteEntry, query string, context paletteContext) []plugin.PickItem {
	terms := strings.Fields(strings.ToLower(query))
	titles := make([]string, len(entries))
	for i, e := range entries {
		titles[i] = e.command.Title
	}
	intents := context.intendedCommands(query, titles)
	items := make([]plugin.PickItem, 0, len(entries))
	for _, e := range entries {
		intended := slices.Contains(intents, e.command.ID)
		named := wordStarts(e.command.Title+" "+strings.Join(e.command.Keywords, " "), terms)
		switch {
		case intents != nil && unsuited(e.command):
			continue
		case intents != nil && !intended && !named:
			continue
		case searchedOnly(e.command) && !intended && (len(query) < intentMinPrefix || !named):
			continue
		}
		items = append(items, paletteItem(e.command, e.hint, e.section, terms, intents))
	}
	return items
}

func unsuited(c plugin.Command) bool { return c.Preferred != nil && !c.Preferred() }

const (
	viewCommandBoost = 16
	noteBonus        = intentBonus + 64
	noteLimit        = 3
)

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

type paletteNote string

type paletteTemplate string

var templateWords = map[string]string{"agenda": "meeting", "minutes": "meeting"}

func templateWord(wanted string) string {
	if word, ok := templateWords[wanted]; ok {
		return word
	}
	return wanted
}

func (p *Plugin) noteItems(query string) []plugin.PickItem {
	query = strings.Join(strings.Fields(strings.ToLower(query)), " ")
	wanted, opening := strings.CutPrefix(query, "open ")
	if len(wanted) < intentMinPrefix {
		return nil
	}
	open := map[string]bool{}
	for _, d := range p.h.Documents() {
		open[d.Path()] = true
	}
	var items []plugin.PickItem
	for _, file := range p.templateFiles() {
		if name := strings.ToLower(templateTitle(file)); strings.Contains(name, templateWord(wanted)) {
			items = append(items, plugin.PickItem{
				Label: "New from Template: " + templateTitle(file), Hint: p.h.RelPath(file), Section: "Templates",
				FilterText: query + " " + name, Boost: noteBonus + intentStep, Data: paletteTemplate(file),
			})
		}
	}
	limit := len(items) + noteLimit
	for _, file := range p.h.Files() {
		if !vault.IsNote(file) || open[file] || len(items) == limit {
			continue
		}
		name := strings.ToLower(templateTitle(file))
		if name == wanted || strings.HasPrefix(name, wanted+" ") || opening && strings.Contains(name, wanted) {
			items = append(items, plugin.PickItem{
				Label: "Open " + templateTitle(file), Hint: p.h.RelPath(file), Section: "Notes",
				FilterText: query + " " + name, Boost: noteBonus, Data: paletteNote(file),
			})
		}
	}
	return items
}

func (p *Plugin) commandPalette() {
	entries := p.paletteEntries()
	context := p.paletteContext()
	p.h.Pick(plugin.PickOptions{
		Title:       "Command Palette",
		Placeholder: "Type a command",
		Items:       paletteItems(entries, "", context),
		OnQuery: func(query string, picker plugin.Picker) {
			picker.SetItems(append(p.noteItems(query), paletteItems(entries, query, context)...))
		},
		EmptyText: "No matching commands",
		OnAccept: func(item plugin.PickItem) {
			switch data := item.Data.(type) {
			case paletteNote:
				_, err := p.h.OpenDocument(string(data))
				p.fail("Open", err)
			case paletteTemplate:
				p.createFromTemplate(string(data))
			case string:
				p.rememberCommand(data)
				p.h.RunChosenCommand(data)
			}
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
