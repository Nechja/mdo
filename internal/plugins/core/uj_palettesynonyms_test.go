package core

import (
	"slices"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/plugin"
)

func paletteFixture(commands ...plugin.Command) []paletteEntry {
	var entries []paletteEntry
	for _, c := range commands {
		entries = append(entries, paletteEntry{command: c, section: "Commands"})
	}
	return entries
}

func ranked(items []plugin.PickItem, query string) []string {
	results := fuzzy.RankFunc(query, len(items), func(i int) string { return filterTextOf(items[i]) }, 0)
	for i := range results {
		results[i].Score += items[results[i].Index].Boost
	}
	slices.SortStableFunc(results, func(a, b fuzzy.Result) int { return b.Score - a.Score })
	var out []string
	for _, r := range results {
		out = append(out, items[r.Index].Label)
	}
	return out
}

var (
	tasksByPerson = plugin.Command{ID: "tasks.person", Title: "Open Tasks by Person", Category: "File", Keywords: []string{"people", "who", "assignee"}}
	shortcuts     = plugin.Command{ID: "help.keys", Title: "Keyboard Shortcuts", Category: "Help"}
	sortRows      = plugin.Command{ID: "sheet.sort", Title: "Sort Ascending", Category: "Sheet"}
	newSheet      = plugin.Command{ID: "sheet.new", Title: "New Spreadsheet…", Category: "Sheet", Keywords: []string{"budget", "spreadsheet", "table"}}
	talkLength    = plugin.Command{ID: "deck.talk", Title: "Set Talk Length…", Category: "Deck", Keywords: []string{"timer", "minutes"}}
	present       = plugin.Command{ID: "deck.present", Title: "Present from First Slide", Category: "Deck", Keywords: []string{"slides", "slideshow"}, Preferred: func() bool { return false }}
	makeDeck      = plugin.Command{ID: "deck.make", Title: "New Presentation from This Document…", Category: "Deck", Keywords: []string{"slides", "slideshow"}}
	timeline      = plugin.Command{ID: "insert.timeline", Title: "Insert Timeline", Category: "Insert"}
)

func everyCommand() []paletteEntry {
	return paletteFixture(tasksByPerson, shortcuts, sortRows, newSheet, talkLength, present, makeDeck, timeline)
}

func TestUJPaletteStemsPluralsAndVerbForms(t *testing.T) {
	for _, pair := range [][2]string{
		{"minutes", "minute"}, {"sorting", "sort"}, {"sorted", "sort"}, {"changes", "change"}, {"changed", "changing"},
		{"spelling", "spell"}, {"boxes", "box"}, {"categories", "category"}, {"notes", "note"}, {"spreadsheets", "spreadsheet"},
	} {
		if wordStem(pair[0]) != wordStem(pair[1]) {
			t.Errorf("%q and %q stem apart: %q %q", pair[0], pair[1], wordStem(pair[0]), wordStem(pair[1]))
		}
	}
	for _, pair := range [][2]string{{"time", "timer"}, {"note", "notebook"}, {"sort", "shortcuts"}} {
		if wordStem(pair[0]) == wordStem(pair[1]) {
			t.Errorf("%q and %q should stay different words", pair[0], pair[1])
		}
	}
}

func TestUJPaletteSynonymsLiftTheirCommandWithoutHidingTheRest(t *testing.T) {
	entries := everyCommand()
	for query, top := range map[string]string{
		"people":       "File: Open Tasks by Person",
		"who":          "File: Open Tasks by Person",
		"assignees":    "File: Open Tasks by Person",
		"budgets":      "Sheet: New Spreadsheet…",
		"spreadsheets": "Sheet: New Spreadsheet…",
		"timer":        "Deck: Set Talk Length…",
	} {
		items := paletteItems(entries, query, paletteContext{})
		for _, e := range entries {
			label := commandLabel(e.command)
			if _, ok := fuzzy.Compile(query).Score(label); ok && plausible(label, query) && !slices.ContainsFunc(items, func(item plugin.PickItem) bool { return item.Label == label }) {
				t.Errorf("%q dropped %q", query, label)
			}
		}
		if rows := ranked(items, query); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q ranks %q, want %q first", query, rows, top)
		}
	}
}

func TestUJPaletteAWordPrefixDoesNotBoostAnUnrelatedCommand(t *testing.T) {
	for _, item := range paletteItems(everyCommand(), "time", paletteContext{}) {
		if item.Boost >= synonymBonus {
			t.Errorf("%q is boosted for a mere prefix of one of its keywords", item.Label)
		}
	}
	if rows := ranked(paletteItems(everyCommand(), "time", paletteContext{}), "time"); len(rows) == 0 || rows[0] != "Insert: Insert Timeline" {
		t.Errorf("time: %q", rows)
	}
}

func TestUJPaletteOtherFuzzyMatchesStillShow(t *testing.T) {
	rows := ranked(paletteItems(everyCommand(), "sort", paletteContext{}), "sort")
	if len(rows) < 2 || rows[0] != "Sheet: Sort Ascending" || !slices.Contains(rows, "Help: Keyboard Shortcuts") {
		t.Errorf("sort: %q", rows)
	}
}

func TestUJPaletteUnsuitedCommandsShowButAreNotLifted(t *testing.T) {
	items := paletteItems(everyCommand(), "slides", paletteContext{})
	rows := ranked(items, "slides")
	if len(rows) < 2 || rows[0] != "Deck: New Presentation from This Document…" || !slices.Contains(rows, "Deck: Present from First Slide") {
		t.Errorf("slides: %q", rows)
	}
}

func TestUJPaletteDateWordsOfferEarlierVersions(t *testing.T) {
	now := time.Date(2026, 12, 9, 15, 0, 0, 0, time.Local)
	c := paletteContext{now: now}
	for _, query := range []string{"yesterday", "last week", "this morning", "3 days ago", "Monday"} {
		if got := c.intendedCommands(query, []string{"Open Today's Note"}); !slices.Equal(got, []string{comparePrevious}) {
			t.Errorf("%q: %q", query, got)
		}
	}
	if got := c.intendedCommands("today", []string{"Open Today's Note"}); got != nil {
		t.Errorf("a word a title already says is not a date intent: %q", got)
	}
	if got := c.intendedCommands("river", nil); got != nil {
		t.Errorf("river: %q", got)
	}
}

func TestUJPaletteAmbiguousWordsDependOnWhereYouAre(t *testing.T) {
	if got := (paletteContext{merging: true}).intendedCommands("merge", nil); len(got) == 0 || !strings.HasPrefix(got[0], "git.") {
		t.Errorf("merging: %q", got)
	}
	if got := (paletteContext{}).intendedCommands("merge", nil); got != nil {
		t.Errorf("not merging: %q", got)
	}
	if got := (paletteContext{developer: true}).intendedCommands("history", nil); len(got) == 0 || got[0] != "git.file-history" {
		t.Errorf("developer history: %q", got)
	}
	if got := (paletteContext{}).intendedCommands("history", nil); got != nil {
		t.Errorf("notes history comes from keywords, not a table: %q", got)
	}
}

func TestUJPaletteTemplatesMatchTheirOwnNameHeadingAndText(t *testing.T) {
	set := []templateText{
		{name: "Agenda", heading: "Agenda for {{title}}", body: "# Agenda for {{title}}\n\n- item\n"},
		{name: "Meeting", heading: "Meeting {{title}}", body: "# Meeting {{title}}\n\n## Agenda\n\n## Actions\n"},
		{name: "Board Minutes", heading: "Minutes", body: "# Minutes\n\nPresent:\n"},
		{name: "Standup", heading: "Daily stand-up", body: "# Daily stand-up\n\nBlockers:\n"},
		{name: "Lesson", heading: "Lesson plan", body: "# Lesson plan\n\nObjectives\n"},
	}
	best := func(query string) []string {
		var fits []string
		top := 0
		for _, tt := range set {
			fit, ok := tt.fit(strings.Fields(query))
			switch {
			case !ok:
			case fit > top:
				fits, top = []string{tt.name}, fit
			case fit == top:
				fits = append(fits, tt.name)
			}
		}
		return fits
	}
	for query, want := range map[string]string{
		"agenda":     "Agenda",
		"minutes":    "Board Minutes",
		"minute":     "Board Minutes",
		"meetings":   "Meeting",
		"blockers":   "Standup",
		"objective":  "Lesson",
		"lesson pl":  "Lesson",
		"daily":      "Standup",
		"stand":      "Standup",
		"board":      "Board Minutes",
		"actions":    "Meeting",
		"lessons":    "Lesson",
		"standups":   "Standup",
		"agendas":    "Agenda",
		"present":    "Board Minutes",
		"stand-up":   "Standup",
		"blocker":    "Standup",
		"objectives": "Lesson",
	} {
		if got := best(query); len(got) != 1 || got[0] != want {
			t.Errorf("%q: best templates %q, want %q", query, got, want)
		}
	}
	if boost, ok := set[1].fit([]string{"agenda"}); !ok || boost >= synonymBonus {
		t.Errorf("a template whose text mentions the word is offered below the commands named by it: %d %v", boost, ok)
	}
	if _, ok := set[1].fit([]string{"minutes"}); ok {
		t.Error("a meeting template without minutes in it is not offered for minutes")
	}
}

func TestUJPaletteTemplatePlaceholdersAreNotWordsOfTheTemplate(t *testing.T) {
	text := placeholder.ReplaceAllString("# {{title}}\n\nDate: {{date}}\n", " ")
	tt := templateText{name: "Invoice", heading: firstHeading(text), body: text}
	if _, ok := tt.fit([]string{"title"}); ok {
		t.Error("{{title}} is a placeholder, not the word title")
	}
	if boost, ok := tt.fit([]string{"date"}); ok && boost >= synonymBonus {
		t.Errorf("a template's body never outranks a command named by the word: %d", boost)
	}
}

func TestUJPaletteSettingsAndDeclaredWordsRankInTiers(t *testing.T) {
	setting := plugin.Command{ID: settingCommandPrefix + "template", Title: "Note template…", Category: "Preferences"}
	newFrom := plugin.Command{ID: "file.from", Title: "New from Template…", Category: "File", Keywords: []string{"template"}}
	spellLanguage := plugin.Command{ID: "spell.language", Title: "Spelling Language…", Category: "Tools"}
	checkSpelling := plugin.Command{ID: "spell.check", Title: "Check Spelling…", Category: "Tools", Keywords: []string{"spelling", "spell"}}
	entries := paletteFixture(setting, newFrom, spellLanguage, checkSpelling)
	for query, top := range map[string]string{"template": "File: New from Template…", "templates": "File: New from Template…", "spelling": "Tools: Check Spelling…"} {
		if rows := ranked(paletteItems(entries, query, paletteContext{}), query); len(rows) == 0 || rows[0] != top {
			t.Errorf("%q: %q", query, rows)
		}
	}
	if rows := ranked(paletteItems(entries, "template", paletteContext{}), "template"); !slices.Contains(rows, "Preferences: Note template…") {
		t.Errorf("the setting still shows: %q", rows)
	}
}
