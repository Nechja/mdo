package core

import (
	"regexp"
	"slices"
	"strings"
	"time"

	"mdoffice/internal/core/fuzzy"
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
	reason  string
}

type unavailableCommand string

const unavailablePenalty = 4 * intentBonus

const settingCommandPrefix = "settingsui.setting."

func searchedOnly(c plugin.Command) bool { return strings.HasPrefix(c.ID, settingCommandPrefix) }

func (p *Plugin) paletteEntries() []paletteEntry {
	byID := map[string]plugin.Command{}
	var ordered []plugin.Command
	var unavailable []paletteEntry
	for _, c := range p.h.Commands() {
		if c.Hidden || c.ID == "view.command-palette" {
			continue
		}
		if words := extraKeywords(c.ID); len(words) > 0 {
			c.Keywords = append(slices.Clone(c.Keywords), words...)
		}
		if !p.h.CommandEnabled(c.ID) {
			if reason := p.h.CommandUnavailable(c.ID); reason != "" {
				unavailable = append(unavailable, paletteEntry{c, p.h.CommandKeys(c.ID), "Not available", reason})
			}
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
			entries = append(entries, paletteEntry{c, p.h.CommandKeys(id), "Recently used", ""})
		}
	}
	slices.SortStableFunc(ordered, func(a, b plugin.Command) int { return strings.Compare(commandLabel(a), commandLabel(b)) })
	for _, c := range ordered {
		if !used[c.ID] {
			entries = append(entries, paletteEntry{c, p.h.CommandKeys(c.ID), "Commands", ""})
		}
	}
	return append(entries, unavailable...)
}

func (p *Plugin) paletteContext() paletteContext {
	return paletteContext{merging: p.h.CommandEnabled("git.abort-merge"), developer: plugin.CodeFolder(p.h), now: time.Now()}
}

func paletteQuery(typed string) string {
	query := strings.Join(strings.Fields(fuzzy.Fold(strings.ToLower(typed))), " ")
	if rest, ok := strings.CutPrefix(query, "git "); ok {
		return rest
	}
	return query
}

func askedForGit(typed string) bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(typed)), "git ")
}

func paletteItems(entries []paletteEntry, query string, context paletteContext) []plugin.PickItem {
	query = paletteQuery(query)
	terms := strings.Fields(query)
	titles := make([]string, len(entries))
	for i, e := range entries {
		titles[i] = e.command.Title
	}
	intents := context.intendedCommands(query, titles)
	items := make([]plugin.PickItem, 0, len(entries))
	for _, e := range entries {
		if e.reason != "" && query == "" {
			continue
		}
		item, meant := paletteItem(e, terms, intents, context)
		if searchedOnly(e.command) && !meant && (len(query) < intentMinPrefix || !wordStarts(commandLabel(e.command)+" "+strings.Join(e.command.Keywords, " "), words(query)) || !startsAWord(e.command.Title+" "+strings.Join(e.command.Keywords, " "), words(query))) {
			continue
		}
		if !meant && !plausible(filterTextOf(item), query) {
			continue
		}
		if context.git && (e.command.Category == "Git" || e.command.Category == "Backup") {
			item.Boost += tierStep
		}
		if e.reason != "" {
			item.Hint, item.Dimmed, item.Data = e.reason, true, unavailableCommand(e.reason)
			item.Boost -= unavailablePenalty
		}
		items = append(items, item)
	}
	return items
}

func unsuited(c plugin.Command) bool { return c.Preferred != nil && !c.Preferred() }

const (
	viewCommandBoost = 16
	noteBonus        = intentBonus + 64
	noteLimit        = 3
)

const tierStep = 64

func synonymBoost(c plugin.Command, terms []string) (int, bool) {
	if !meansAll(c.Title+" "+strings.Join(c.Keywords, " "), terms) {
		return 0, false
	}
	boost := synonymBonus - tierStep
	query := strings.Join(terms, " ")
	if hasWords(c.Title, query) {
		boost += tierStep
	}
	if slices.ContainsFunc(c.Keywords, func(k string) bool { return slices.Equal(words(k), words(query)) }) {
		boost += tierStep
	}
	if slices.Equal(words(c.Title), words(query)) {
		boost += 2 * tierStep
	}
	return boost, true
}

func paletteItem(e paletteEntry, terms []string, intents []string, context paletteContext) (plugin.PickItem, bool) {
	c := e.command
	item := plugin.PickItem{Label: commandLabel(c), Hint: e.hint, Section: e.section, Data: c.ID}
	var matched []string
	for _, keyword := range c.Keywords {
		if startsAWord(keyword, terms) {
			matched = append(matched, fuzzy.Fold(keyword))
		}
	}
	rank := slices.Index(intents, c.ID)
	boost, named := synonymBoost(c, terms)
	meant := rank >= 0 || named
	if meant {
		matched = append(matched, terms...)
	}
	switch {
	case unsuited(c) || searchedOnly(c):
	case rank >= 0:
		item.Boost += intentBonus - rank*intentStep
	case named:
		item.Boost += boost
	}
	if len(matched) > 0 {
		item.FilterText = item.Label + " " + strings.Join(matched, " ")
	}
	if c.Scope == plugin.ScopeView || c.Preferred != nil && c.Preferred() {
		item.Boost += viewCommandBoost
	}
	return item, meant
}

func filterTextOf(item plugin.PickItem) string {
	if item.FilterText != "" {
		return item.FilterText
	}
	return item.Label
}

const scatterMinLength = 3

func plausible(text, query string) bool {
	in := words(text)
	for _, term := range words(query) {
		if len([]rune(term)) < scatterMinLength {
			continue
		}
		if !slices.ContainsFunc(in, func(w string) bool { return subsequence(term, w) }) && !wordPrefixes(term, in) {
			return false
		}
	}
	return true
}

func wordPrefixes(term string, in []string) bool {
	if term == "" {
		return true
	}
	for i, w := range in {
		for n := min(len(term), len(w)); n > 0; n-- {
			if strings.HasPrefix(w, term[:n]) && wordPrefixes(term[n:], in[i+1:]) {
				return true
			}
		}
	}
	return false
}

func subsequence(term, text string) bool {
	want := []rune(term)
	for _, r := range text {
		if len(want) > 0 && r == want[0] {
			want = want[1:]
		}
	}
	return len(want) == 0
}

func startsAWord(phrase string, terms []string) bool {
	for _, word := range strings.Fields(fuzzy.Fold(strings.ToLower(phrase))) {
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

type templateText struct {
	file, name, heading, body string
}

var placeholder = regexp.MustCompile(`\{\{[^}]*\}\}`)

func (p *Plugin) templateTexts() []templateText {
	var out []templateText
	for _, file := range p.templateFiles() {
		data, _ := p.h.FS().ReadFile(file)
		text := placeholder.ReplaceAllString(string(data), " ")
		out = append(out, templateText{file: file, name: templateTitle(file), heading: firstHeading(text), body: text})
	}
	return out
}

func (t templateText) fit(terms []string) (int, bool) {
	terms = words(strings.Join(terms, " "))
	switch {
	case len(terms) == 0:
		return 0, false
	case wordStarts(t.name, terms) || meansAll(t.name, terms):
		return noteBonus + intentStep, true
	case wordStarts(t.heading, terms) || meansAll(t.heading, terms):
		return noteBonus, true
	case meansAll(t.body, terms):
		return synonymBonus - intentStep, true
	}
	return 0, false
}

func templateTerms(query string) []string {
	terms := strings.Fields(query)
	if len(terms) > 1 && slices.Contains(newWords, terms[0]) {
		return terms[1:]
	}
	return terms
}

func (p *Plugin) noteItems(query string, templates []templateText) []plugin.PickItem {
	query = paletteQuery(query)
	wanted, opening := strings.CutPrefix(query, "open ")
	if len(wanted) < intentMinPrefix {
		return nil
	}
	open := map[string]bool{}
	for _, d := range p.h.Documents() {
		open[d.Path()] = true
	}
	var items []plugin.PickItem
	for _, t := range templates {
		if boost, ok := t.fit(templateTerms(wanted)); ok && !opening {
			items = append(items, plugin.PickItem{
				Label: "New from Template: " + t.name, Hint: p.h.RelPath(t.file), Section: "Templates",
				FilterText: query + " " + strings.ToLower(t.name), Boost: boost, Data: paletteTemplate(t.file),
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
	templates := p.templateTexts()
	query := ""
	p.h.Pick(plugin.PickOptions{
		Title:       "Command Palette",
		Placeholder: "Type a command",
		Items:       paletteItems(entries, "", context),
		Normalize:   paletteQuery,
		OnQuery: func(typed string, picker plugin.Picker) {
			query = paletteQuery(typed)
			context.git = askedForGit(typed)
			picker.SetItems(append(p.noteItems(query, templates), paletteItems(entries, query, context)...))
		},
		EmptyText: "No matching commands",
		OnAccept: func(item plugin.PickItem) {
			switch data := item.Data.(type) {
			case paletteNote:
				_, err := p.h.OpenDocument(string(data))
				p.fail("Open", err)
			case paletteTemplate:
				p.createFromTemplate(string(data))
			case unavailableCommand:
				p.h.SetStatusMessage(item.Label + ": " + string(data))
			case string:
				p.rememberCommand(data)
				if data == comparePrevious && context.dated(query) {
					p.inANote("Earlier versions of which note?", func() { p.comparePreviousFrom(datePart(query)) })()
					return
				}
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
