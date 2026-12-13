package settingsui

import (
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"mdoffice/internal/core/datefmt"
	"mdoffice/internal/core/notetmpl"
	"mdoffice/internal/core/settings"
	corespell "mdoffice/internal/core/spell"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
)

type rowKind int

const (
	rowHeader rowKind = iota
	rowField
	rowButton
	rowInfo
	rowKey
	rowPlugin
)

type row struct {
	kind     rowKind
	page     int
	label    string
	help     string
	keywords []string
	field    *field
	command  plugin.Command
	status   plugin.PluginStatus
	run      func()
	enabled  func() bool
	text     func() string

	unavailable string
	versions    versionsOrder
}

func (r *row) id() string {
	switch r.kind {
	case rowField:
		return r.field.key
	case rowKey:
		return "key:" + r.command.ID
	case rowPlugin:
		return "plugin:" + r.status.Manifest.ID
	}
	return r.label
}

func (r *row) selectable() bool { return r.kind != rowHeader }

type page struct {
	title string
	icon  icons.Name
	rows  []*row
}

var pageIcons = map[string]icons.Name{
	pageAppearance: icons.Palette, pageEditor: icons.Write, pageFiles: icons.File, pageSpelling: icons.Text,
	pageGrammar: icons.Info, pageVoice: icons.Radio, pageFolder: icons.Folder, pageKeyboard: icons.Keyboard, pagePlugins: icons.Plugin,
}

var lockedPlugins = []string{"core", ID}

func (d *dialog) buildPages() {
	d.pages = nil
	index := map[string]int{}
	for _, title := range pageOrder {
		index[title] = len(d.pages)
		d.pages = append(d.pages, page{title: title, icon: pageIcons[title]})
	}
	add := func(title string, r *row) {
		r.page = index[title]
		d.pages[r.page].rows = append(d.pages[r.page].rows, r)
	}
	for _, title := range pageOrder {
		if name, off := d.pageSwitchedOff(title); off {
			add(title, &row{kind: rowInfo, label: name + " plugin", help: "These settings take effect once " + name + " is enabled on the Plugins page.",
				text: func() string { return "switched off" }})
		}
	}
	d.addFolderRows(add)
	for _, f := range discoverFields() {
		if f.key == "date_format" {
			f.option.Preview = d.previewDate
		}
		add(f.page, &row{kind: rowField, label: f.label, help: f.help, keywords: f.keywords, field: f, versions: fieldVersions[f.key]})
	}
	if d.commandExists(studioCommand) {
		add(pageAppearance, &row{kind: rowButton, label: d.h.Icons().Label("Open Theme Studio…"), help: "Build your own theme and preview every colour role.",
			run: func() { d.leaveAndRun(studioCommand) }})
	}
	add(pageFiles, &row{kind: rowInfo, label: "Settings file", help: "Everything here is stored in this file; unknown keys are kept.",
		text: d.h.SettingsPath})
	add(pageFiles, &row{kind: rowButton, label: "Open Settings File", help: "Edit the settings file in a tab.", run: d.openConfig})
	add(pageGrammar, &row{kind: rowInfo, label: "Now using", help: "The provider, server and model grammar checks run against.", keywords: aiDataKeywords, text: d.grammarSummary})
	add(pageGrammar, &row{kind: rowButton, label: d.h.Icons().Label("Run grammar setup…"), help: "Detect a local model server and pick a model.",
		unavailable: "No grammar plugin is active, so there is nothing to set up. Enable it on the Plugins page.",
		enabled:     func() bool { return d.grammarSetupCommand() != "" },
		run:         func() { d.leaveAndRun(d.grammarSetupCommand()) }})
	if cmds := d.sortedCommands(); len(cmds) > 0 {
		add(pageKeyboard, &row{kind: rowHeader, label: "Shortcuts"})
		for _, c := range cmds {
			add(pageKeyboard, &row{kind: rowKey, label: commandLabel(c), help: c.ID, command: c})
		}
	}
	for _, status := range d.pluginStatuses() {
		name := status.Manifest.Name
		if name == "" {
			name = status.Manifest.ID
		}
		add(pagePlugins, &row{kind: rowPlugin, label: name, help: status.Manifest.Description, status: status})
	}
	d.addOptionRows(add)
	d.orderFolderPage(index[pageFolder])
}

var optionPages = map[string]string{"grammar": pageGrammar, "voice": pageVoice, "spell": pageSpelling, "mdedit": pageEditor, "daily": pageFolder}

const backupSwitch = "auto_commit"

var backupOptions = map[string]bool{
	"git.backup_folders": true, "git.push_after_commit": true,
	"git.auto_commit_minutes": true, "git.auto_commit_skip_new": true,
}

func (d *dialog) addOptionRows(add func(title string, r *row)) {
	directory := d.h
	statuses := map[string]plugin.PluginStatus{}
	for _, status := range d.pluginStatuses() {
		statuses[status.Manifest.ID] = status
	}
	headed := false
	for _, declared := range directory.DeclaredOptions() {
		status := statuses[declared.Plugin]
		name := status.Manifest.Name
		if name == "" {
			name = declared.Plugin
		}
		pluginPage, pluginOwn := optionPages[declared.Plugin]
		if !pluginOwn {
			pluginPage = pagePlugins
		}
		for _, spec := range declared.Options {
			page, own := pluginPage, pluginOwn
			var versions versionsOrder
			if declared.Plugin+"."+spec.Key == "git."+backupSwitch || spec.Hidden != nil && spec.Hidden() {
				continue
			}
			if backupOptions[declared.Plugin+"."+spec.Key] {
				page, own, versions = pageFolder, true, versionsBackupOption
			}
			f := optionField(declared.Plugin, !status.Manifest.DisabledByDefault, page, spec)
			label := f.label
			if !own {
				label = name + ": " + label
				if !headed {
					add(page, &row{kind: rowHeader, label: "Plugin options"})
					headed = true
				}
			}
			add(page, &row{kind: rowField, label: label, help: f.help, field: f, versions: versions})
		}
	}
}

const studioCommand = "themestudio.open"

var pageOwners = map[string]string{pageSpelling: "spell", pageGrammar: "grammar", pageVoice: "voice"}

func (d *dialog) pageSwitchedOff(title string) (name string, off bool) {
	id, owned := pageOwners[title]
	if !owned {
		return "", false
	}
	for _, status := range d.pluginStatuses() {
		if status.Manifest.ID == id {
			return status.Manifest.Name, !status.Active
		}
	}
	return "", false
}

func commandLabel(c plugin.Command) string {
	if c.Category == "" {
		return c.Title
	}
	return c.Category + ": " + c.Title
}

func (d *dialog) commandExists(id string) bool {
	for _, c := range d.h.Commands() {
		if c.ID == id {
			return true
		}
	}
	return false
}

func (d *dialog) sortedCommands() []plugin.Command {
	var out []plugin.Command
	for _, c := range d.h.Commands() {
		if strings.TrimSpace(c.Title) != "" && !(c.Hidden && len(c.Keys) == 0) && !strings.HasPrefix(c.ID, settingCommandPrefix) {
			out = append(out, c)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(commandLabel(out[i])) < strings.ToLower(commandLabel(out[j]))
	})
	return out
}

func (d *dialog) pluginStatuses() []plugin.PluginStatus {
	return d.h.PluginStatuses()
}

func (d *dialog) grammarSetupCommand() string {
	for _, c := range d.h.Commands() {
		id := strings.ToLower(c.ID)
		if strings.HasPrefix(id, "grammar.") && (strings.Contains(id, "setup") || strings.Contains(id, "configure")) {
			return c.ID
		}
	}
	return ""
}

func (d *dialog) grammarSummary() string {
	g := d.h.Settings().Grammar
	switch {
	case !g.Active():
		return "grammar checking is off"
	case g.Provider == settings.GrammarRules:
		return "built-in rules"
	}
	return g.Model + " at " + g.BaseURL
}

func (d *dialog) optionsFor(f *field) []option {
	switch {
	case f.key == themeKey:
		var out []option
		for _, g := range theme.Grouped(d.h.Themes().List()) {
			out = append(out, option{Label: g.Collection, Header: true})
			for _, t := range g.Themes {
				out = append(out, option{Value: t.ID, Label: t.Name + variantSuffix(t)})
			}
		}
		return out
	case f.key == "spell.language":
		out := make([]option, len(settings.Languages))
		for i, l := range settings.Languages {
			label := corespell.LanguageName(corespell.Language(l))
			if l == settings.LanguageAuto {
				label = corespell.AutomaticLabel(d.h.Getenv)
			}
			out[i] = option{Value: l, Label: label}
		}
		return out
	}
	return f.options
}

func variantSuffix(t *theme.Theme) string {
	lower := strings.ToLower(t.Name)
	if strings.Contains(lower, "dark") || strings.Contains(lower, "light") {
		return ""
	}
	if t.Dark {
		return " (dark)"
	}
	return " (light)"
}

func (d *dialog) fieldValue(f *field) any {
	if f.key == themeKey {
		return d.h.Theme().ID
	}
	return f.get(d.h.Settings())
}

const sessionThemeRemark = "(this session — Keep?)"

func (d *dialog) sessionTheme() bool { return d.h.Theme().ID != d.h.Settings().Theme }

func (d *dialog) previewDate(value string) (string, bool) {
	if !datefmt.Valid(value) {
		return "Not a date format. Try YYYY-MM-DD, DD/MM/YYYY or dddd D MMMM YYYY.", false
	}
	s := d.h.Settings()
	s.DateFormat = value
	used := notetmpl.DateFormat(s)
	text := "Insert Date gives " + datefmt.FormatIn(time.Now(), used, datefmt.Language(d.h.Getenv))
	if used != value {
		text += " (the daily-note format " + used + " is used)"
	}
	return text, true
}

func (d *dialog) fieldIsDefault(f *field) bool {
	if f.key == themeKey {
		return d.h.Theme().ID == theme.DefaultID
	}
	return f.isDefault(d.h.Settings())
}

func (d *dialog) pluginWanted(status plugin.PluginStatus) bool {
	return d.h.Settings().PluginEnabled(status.Manifest.ID, !status.Manifest.DisabledByDefault)
}

func pluginLocked(id string) bool { return slices.Contains(lockedPlugins, id) }

func (d *dialog) bindings() bindingSet {
	set := bindingSet{current: map[string][]string{}, defaults: map[string][]string{}, scopes: map[string]keyScope{}}
	for _, c := range d.h.Commands() {
		set.order = append(set.order, c.ID)
		set.scopes[c.ID] = scopeOf(c)
		set.current[c.ID] = normalizeAll(d.h.AllCommandKeys(c.ID))
		set.defaults[c.ID] = normalizeAll(c.Keys)
	}
	return set
}

func (d *dialog) commandTitle(id string) string {
	for _, c := range d.h.Commands() {
		if c.ID == id {
			return commandLabel(c)
		}
	}
	return id
}

func (d *dialog) matches(r *row, words []string) bool {
	if r.kind == rowHeader {
		return false
	}
	hay := strings.ToLower(r.label + " " + r.help + " " + strings.Join(r.keywords, " ") + " " + d.pages[r.page].title)
	switch r.kind {
	case rowField:
		hay += " " + r.field.key
	case rowKey:
		hay += " " + strings.ToLower(displayKeys(d.h.AllCommandKeys(r.command.ID)))
	case rowPlugin:
		hay += " " + r.status.Manifest.ID
	}
	for _, w := range words {
		if !strings.Contains(hay, w) {
			return false
		}
	}
	return true
}

func (d *dialog) refreshRows() {
	words := strings.Fields(strings.ToLower(d.search.Value()))
	previous := d.selectedRow()
	d.rows = d.rows[:0]
	if len(words) == 0 {
		d.rows = append(d.rows, d.pages[d.page].rows...)
	} else {
		query := strings.Join(words, " ")
		type group struct {
			page int
			rows []*row
		}
		var groups []group
		for i := range d.pages {
			g := group{page: i}
			for _, r := range d.pages[i].rows {
				if d.matches(r, words) {
					g.rows = append(g.rows, r)
				}
			}
			if len(g.rows) > 0 {
				slices.SortStableFunc(g.rows, func(a, b *row) int { return labelRank(a, query) - labelRank(b, query) })
				groups = append(groups, g)
			}
		}
		slices.SortStableFunc(groups, func(a, b group) int { return labelRank(a.rows[0], query) - labelRank(b.rows[0], query) })
		for _, g := range groups {
			d.rows = append(d.rows, &row{kind: rowHeader, page: g.page, label: d.pages[g.page].title})
			d.rows = append(d.rows, g.rows...)
		}
	}
	d.selected = -1
	for i, r := range d.rows {
		if r == previous && previous != nil {
			d.selected = i
		}
	}
	if d.selected < 0 {
		d.selected = d.nextSelectable(0, 1)
	}
	query := strings.TrimSpace(d.search.Value())
	for i, r := range d.rows {
		if r.kind == rowField && r.field.key == query {
			d.selected = i
		}
	}
	d.reveal = true
}

func labelRank(r *row, query string) int {
	label := strings.ToLower(r.label)
	switch {
	case strings.HasPrefix(strings.TrimLeftFunc(label, func(c rune) bool { return !unicode.IsLetter(c) && !unicode.IsDigit(c) }), query):
		return 0
	case strings.Contains(label, query):
		return 1
	}
	return 2
}

func (d *dialog) searching() bool { return strings.TrimSpace(d.search.Value()) != "" }

func (d *dialog) selectedRow() *row {
	if d.selected < 0 || d.selected >= len(d.rows) {
		return nil
	}
	return d.rows[d.selected]
}

func (d *dialog) nextSelectable(from, step int) int {
	for i := from; i >= 0 && i < len(d.rows); i += step {
		if d.rows[i].selectable() {
			return i
		}
	}
	return -1
}

func (d *dialog) revealSetting(key string) {
	for i, pg := range d.pages {
		for _, r := range pg.rows {
			if r.kind == rowField && r.field.key == key {
				d.setPage(i)
				d.selectRow(slices.Index(d.rows, r))
				d.zone = zoneList
				return
			}
		}
	}
}

func (d *dialog) moveSelection(delta int) {
	if len(d.rows) == 0 {
		return
	}
	step := 1
	if delta < 0 {
		step, delta = -1, -delta
	}
	at := d.selected
	for ; delta > 0; delta-- {
		next := d.nextSelectable(at+step, step)
		if next < 0 {
			break
		}
		at = next
	}
	d.selectRow(at)
}

func (d *dialog) selectRow(i int) {
	if i < 0 || i >= len(d.rows) || !d.rows[i].selectable() {
		return
	}
	d.selected, d.reveal = i, true
}
