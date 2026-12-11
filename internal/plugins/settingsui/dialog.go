package settingsui

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"mdoffice/internal/core/settings"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ports"
	"mdoffice/internal/ui/keys"
	"mdoffice/internal/ui/widget"
)

type zone int

const (
	zoneSearch zone = iota
	zoneCategories
	zoneList
	zoneActions
	zoneFooter
	zoneCount
)

type mode int

const (
	modeBrowse mode = iota
	modeEdit
	modeDropdown
	modeCapture
	modeConflict
)

type noteLevel int

const (
	noteWarn noteLevel = iota
	noteError
	noteGood
)

type note struct {
	text  string
	level noteLevel
}

type dropdown struct {
	options  []option
	selected int
	offset   int
}

type pendingBinding struct {
	command string
	key     string
	add     bool
	holders []string
}

type dialog struct {
	h     plugin.Host
	close func()

	pages []page
	page  int
	rows  []*row

	search   *widget.Input
	selected int
	offset   int
	listH    int
	reveal   bool

	zone zone
	mode mode

	editor       *widget.Input
	editProblem  string
	candidates   []string
	drop         dropdown
	addBinding   bool
	captureFirst string
	pending      pendingBinding
	undo         *undoStep
	unsaved      string
	lastQuery    string
	beforeSearch searchOrigin
	notes        map[string]note

	actions widget.Buttons
	footer  widget.Buttons
	hits    []rowHit
	geo     geometry
}

type undoStep struct {
	row     string
	restore func()
}

type searchOrigin struct {
	row    *row
	offset int
	saved  bool
}

var (
	_ plugin.Component = (*dialog)(nil)
	_ plugin.Paster    = (*dialog)(nil)
	_ plugin.Canceller = (*dialog)(nil)
)

func newDialog(h plugin.Host) *dialog {
	d := &dialog{h: h, search: widget.NewInput(), editor: widget.NewInput(), notes: map[string]note{}, zone: zoneCategories}
	d.search.Placeholder = "Search settings, shortcuts and plugins"
	d.search.OnChange = d.searchChanged
	d.search.OnPress = func() {
		d.leaveModes()
		d.zone = zoneSearch
	}
	d.actions.OnPress = d.actionPressed
	d.footer.OnPress = d.footerPressed
	d.buildPages()
	d.refreshRows()
	return d
}

type brokenFile interface {
	BrokenPath() string
	BrokenLine() int
}

func (d *dialog) fail(err error) {
	if err == nil {
		d.unsaved = ""
		return
	}
	repeated := d.unsaved != ""
	var broken brokenFile
	if !errors.As(err, &broken) {
		d.unsaved = "Not saved: " + err.Error()
		if !repeated {
			d.h.Toast(plugin.ToastError, "Preferences: "+err.Error())
		}
		return
	}
	path := broken.BrokenPath()
	name := filepath.Base(path)
	problem := fmt.Sprintf("%s has a syntax error on line %d", name, broken.BrokenLine())
	d.unsaved = "Not saved: " + problem + ". Fix the file or replace it to keep these changes."
	if repeated {
		return
	}
	d.h.Confirm(plugin.ConfirmOptions{
		Title:   "Settings Not Saved",
		Message: problem + " and was left untouched. Your changes apply until you quit.\n\nReplacing moves the broken file to " + name + brokenSuffix + " and writes the current settings.",
		Buttons: []plugin.Button{{Label: "Replace file", Danger: true}, {Label: "Open " + name}, {Label: "Not now", Default: true}},
		OnChoice: func(index int) {
			switch index {
			case 0:
				d.replaceBroken(path)
			case 1:
				d.openConfig()
			}
		},
	})
}

const brokenSuffix = ".broken"

func setBrokenAside(fsys ports.FS, path string) (string, error) {
	for n := 1; ; n++ {
		aside := path + brokenSuffix
		if n > 1 {
			aside += "." + strconv.Itoa(n)
		}
		err := ports.RenameNoReplace(fsys, path, aside)
		if !errors.Is(err, fs.ErrExist) || n == maxBrokenCopies {
			return aside, err
		}
	}
}

const maxBrokenCopies = 99

func (d *dialog) replaceBroken(path string) {
	aside, err := setBrokenAside(d.h.FS(), path)
	if err != nil {
		d.h.Toast(plugin.ToastError, "Preferences: "+err.Error())
		return
	}
	d.unsaved = ""
	if err := d.h.UpdateSettings(func(*settings.Settings) {}); err != nil {
		d.unsaved = "Not saved: " + err.Error()
		d.h.Toast(plugin.ToastError, "Preferences: "+err.Error())
		return
	}
	saved := "Settings saved; the old file is " + filepath.Base(aside)
	if r := d.selectedRow(); r != nil {
		d.notes[r.id()] = note{text: saved, level: noteGood}
		return
	}
	d.h.Toast(plugin.ToastSuccess, saved)
}

func (d *dialog) HandleMouse(plugin.MouseEvent) bool { return true }

func (d *dialog) Cancel() {
	if d.mode != modeBrowse {
		d.leaveModes()
		return
	}
	d.close()
}

func (d *dialog) searchChanged(value string) {
	was, now := strings.TrimSpace(d.lastQuery) != "", strings.TrimSpace(value) != ""
	d.lastQuery = value
	if !was && now {
		d.beforeSearch = searchOrigin{row: d.selectedRow(), offset: d.offset, saved: true}
	}
	if now {
		d.selected = -1
	}
	d.refreshRows()
	if was && !now && d.beforeSearch.saved {
		origin := d.beforeSearch
		d.beforeSearch = searchOrigin{}
		for i, r := range d.rows {
			if r == origin.row {
				d.selected, d.offset = i, origin.offset
			}
		}
	}
}

func (d *dialog) HandlePaste(text string) bool {
	switch {
	case d.mode == modeEdit:
		d.candidates, d.editProblem = nil, ""
		return d.editor.HandlePaste(text)
	case d.mode == modeBrowse:
		d.zone = zoneSearch
		return d.search.HandlePaste(text)
	}
	return false
}

func (d *dialog) HandleKey(e plugin.KeyEvent) bool {
	d.syncButtons()
	switch d.mode {
	case modeCapture:
		return d.captureKey(e)
	case modeConflict:
		return d.conflictKey(e)
	case modeEdit:
		return d.editKey(e)
	case modeDropdown:
		return d.dropdownKey(e)
	}
	switch e.Key {
	case "tab":
		d.cycleZone(1)
		return true
	case "shift+tab":
		d.cycleZone(-1)
		return true
	case "ctrl+f":
		d.zone = zoneSearch
		return true
	case "ctrl+z":
		d.undoReset()
		return true
	}
	if d.cycleTheme(e) {
		return true
	}
	switch e.Key {
	case "esc":
		if d.search.Value() != "" {
			d.clearSearch()
			return true
		}
		return false
	}
	switch d.zone {
	case zoneSearch:
		return d.searchKey(e)
	case zoneCategories:
		return d.categoryKey(e)
	case zoneList:
		return d.listKey(e)
	case zoneActions:
		return d.buttonKey(&d.actions, e)
	default:
		return d.buttonKey(&d.footer, e)
	}
}

var themeCommands = []string{"view.next-theme", "view.previous-theme"}

func (d *dialog) cycleTheme(e plugin.KeyEvent) bool {
	key := keys.Normalize(e.Key)
	if key == "" || e.Text != "" {
		return false
	}
	for _, id := range themeCommands {
		if slices.Contains(normalizeAll(d.h.AllCommandKeys(id)), key) {
			return d.h.RunCommand(id)
		}
	}
	return false
}

func (d *dialog) clearSearch() {
	d.search.Clear()
	d.searchChanged("")
}

func (d *dialog) zoneAvailable(z zone) bool {
	switch z {
	case zoneList:
		return d.selectedRow() != nil
	case zoneActions:
		return len(actionsFor(d.selectedRow())) > 0
	}
	return true
}

func (d *dialog) cycleZone(step int) {
	next := d.zone
	for range int(zoneCount) {
		next = zone((int(next) + step + int(zoneCount)) % int(zoneCount))
		if d.zoneAvailable(next) {
			break
		}
	}
	d.zone = next
	d.syncButtons()
	if next == zoneActions {
		d.actions.SetFocused(0)
	}
}

func (d *dialog) typeIntoSearch(e plugin.KeyEvent) bool {
	if e.Text == "" || e.Key == "space" {
		return true
	}
	d.zone = zoneSearch
	d.search.HandleKey(e)
	return true
}

func (d *dialog) searchKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "down", "enter":
		r := d.selectedRow()
		if r == nil {
			return true
		}
		d.zone = zoneList
	default:
		d.search.HandleKey(e)
	}
	return true
}

func (d *dialog) showPage(title string) {
	for i, pg := range d.pages {
		if pg.title == title {
			d.setPage(i)
			return
		}
	}
}

func (d *dialog) showPageRows(title string) {
	d.showPage(title)
	if first := d.nextSelectable(0, 1); first >= 0 {
		d.selectRow(first)
		d.zone = zoneList
	}
}

func (d *dialog) setPage(i int) {
	d.page = (i + len(d.pages)) % len(d.pages)
	d.beforeSearch, d.lastQuery = searchOrigin{}, ""
	d.search.Clear()
	d.selected, d.offset = -1, 0
	d.refreshRows()
}

func (d *dialog) categoryKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "up":
		d.setPage(d.page - 1)
	case "down":
		d.setPage(d.page + 1)
	case "home", "pgup":
		d.setPage(0)
	case "end", "pgdown":
		d.setPage(len(d.pages) - 1)
	case "right", "enter", "space":
		if d.selectedRow() != nil {
			d.zone = zoneList
		}
	default:
		return d.typeIntoSearch(e)
	}
	return true
}

func (d *dialog) buttonKey(b *widget.Buttons, e plugin.KeyEvent) bool {
	switch e.Key {
	case "left", "right", "enter", "space":
		b.HandleKey(e)
	case "up":
		d.cycleZone(-1)
	case "down":
		d.cycleZone(1)
	default:
		return d.typeIntoSearch(e)
	}
	return true
}

func (d *dialog) listKey(e plugin.KeyEvent) bool {
	r := d.selectedRow()
	if r == nil {
		return d.typeIntoSearch(e)
	}
	d.reveal = true
	switch e.Key {
	case "up":
		if d.nextSelectable(d.selected-1, -1) < 0 {
			d.zone = zoneSearch
			return true
		}
		d.moveSelection(-1)
	case "down":
		d.moveSelection(1)
	case "pgup":
		d.moveSelection(-max(1, d.listH-1))
	case "pgdown":
		d.moveSelection(max(1, d.listH-1))
	case "home", "ctrl+home":
		d.selectRow(d.nextSelectable(0, 1))
	case "end", "ctrl+end":
		d.selectRow(d.nextSelectable(len(d.rows)-1, -1))
	case "left":
		if !d.adjust(r, -1) {
			d.zone = zoneCategories
		}
	case "right":
		d.adjust(r, 1)
	case "enter", "space":
		d.activate(r)
	case "ctrl+r":
		d.resetRow(r)
	case "delete", "backspace":
		if r.kind == rowKey {
			d.removeBinding(r)
		}
	case "insert":
		if r.kind == rowKey {
			d.startCapture(true)
		}
	default:
		if e.Text == "+" && r.kind == rowKey {
			d.startCapture(true)
			return true
		}
		return d.typeIntoSearch(e)
	}
	return true
}

func (d *dialog) adjust(r *row, direction int) bool {
	if r.kind != rowField {
		return false
	}
	f := r.field
	switch {
	case f.kind == fieldInt:
		current := d.fieldValue(f).(int)
		d.applyField(f, f.step(current, direction))
		return true
	case f.kind == fieldString && len(d.optionsFor(f)) > 0:
		options := choices(d.optionsFor(f))
		at := slices.IndexFunc(options, func(o option) bool { return o.Value == d.fieldValue(f).(string) })
		next := (max(at, 0) + direction + len(options)) % len(options)
		if at < 0 {
			next = 0
		}
		d.applyField(f, options[next].Value)
		return true
	}
	return false
}

func (d *dialog) activate(r *row) {
	switch r.kind {
	case rowField:
		f := r.field
		switch {
		case f.key == historyEnabledKey && d.fieldValue(f).(bool):
			d.confirmHistoryOff(func() { d.applyField(f, false) })
		case f.kind == fieldBool:
			d.applyField(f, !d.fieldValue(f).(bool))
		case f.key == themeKey && d.sessionTheme():
			d.applyField(f, d.h.Theme().ID)
		case f.kind == fieldString && len(d.optionsFor(f)) > 0:
			d.openDropdown(f)
		default:
			d.startEdit(f)
		}
	case rowButton, rowInfo:
		if r.run != nil && (r.enabled == nil || r.enabled()) {
			r.run()
		}
	case rowKey:
		d.startCapture(false)
	case rowPlugin:
		d.togglePlugin(r)
	}
}

func (d *dialog) applyField(f *field, v any) {
	delete(d.notes, f.key)
	if f.key == themeKey {
		d.fail(d.h.SetTheme(v.(string), true))
		return
	}
	if text := validationNote(d.h.Settings(), f, v); text != "" {
		d.notes[f.key] = note{text: text}
	}
	d.fail(d.h.UpdateSettings(func(s *settings.Settings) { f.set(s, v) }))
}

func (d *dialog) resetRow(r *row) {
	id := r.id()
	switch r.kind {
	case rowField:
		f := r.field
		if d.fieldIsDefault(f) {
			return
		}
		old := d.fieldValue(f)
		if f.key == themeKey {
			d.applyField(f, theme.DefaultID)
		} else {
			d.applyField(f, f.defaultValue())
		}
		d.undo = &undoStep{row: id, restore: func() { d.applyField(f, old) }}
	case rowKey:
		command := r.command.ID
		old, overridden := d.h.Settings().Keybindings[command]
		if !overridden {
			return
		}
		old = slices.Clone(old)
		d.fail(d.h.UpdateSettings(func(s *settings.Settings) { delete(s.Keybindings, command) }))
		d.undo = &undoStep{row: id, restore: func() {
			d.fail(d.h.UpdateSettings(func(s *settings.Settings) { s.Keybindings[command] = slices.Clone(old) }))
		}}
	case rowPlugin:
		owner := r.status.Manifest.ID
		old, overridden := d.h.Settings().Plugins[owner]
		if !overridden || old.Enabled == !r.status.Manifest.DisabledByDefault {
			return
		}
		d.fail(d.h.UpdateSettings(func(s *settings.Settings) { resetPlugin(s, r.status) }))
		d.undo = &undoStep{row: id, restore: func() {
			d.fail(d.h.UpdateSettings(func(s *settings.Settings) {
				entry := s.Plugins[owner]
				entry.Enabled = old.Enabled
				s.Plugins[owner] = entry
			}))
		}}
	default:
		return
	}
	d.notes[id] = note{text: "Back to the default. Ctrl+Z undoes this.", level: noteGood}
}

func (d *dialog) undoReset() {
	step := d.undo
	if step == nil {
		return
	}
	d.undo = nil
	step.restore()
	if _, noted := d.notes[step.row]; !noted || d.notes[step.row].level == noteGood {
		d.notes[step.row] = note{text: "Restored the value from before the reset.", level: noteGood}
	}
	for i, r := range d.rows {
		if r.id() == step.row && r.selectable() {
			d.selectRow(i)
		}
	}
}

func resetPlugin(s *settings.Settings, status plugin.PluginStatus) {
	id := status.Manifest.ID
	entry, ok := s.Plugins[id]
	if !ok {
		return
	}
	entry.Enabled = !status.Manifest.DisabledByDefault
	s.Plugins[id] = entry
}

func (d *dialog) togglePlugin(r *row) {
	id := r.status.Manifest.ID
	if pluginLocked(id) {
		d.notes[r.id()] = note{text: r.label + " is required and cannot be switched off"}
		return
	}
	on := !d.pluginWanted(r.status)
	d.fail(d.h.UpdateSettings(func(s *settings.Settings) {
		entry := s.Plugins[id]
		entry.Enabled = on
		s.Plugins[id] = entry
	}))
}

func (d *dialog) resetPage() {
	p := d.pages[d.page]
	title, message := "Reset "+p.title, "Return every setting on the "+p.title+" page to its default?"
	if p.title == pageKeyboard {
		title, message = "Reset Key Bindings", "Remove every custom key binding and return to the defaults?"
	}
	d.h.Confirm(plugin.ConfirmOptions{
		Title: title, Message: message,
		Buttons: []plugin.Button{{Label: "Reset", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(index int) {
			if index == 0 {
				d.resetPageNow(p)
			}
		},
	})
}

func (d *dialog) resetPageNow(p page) {
	d.undo = nil
	if p.title == pageKeyboard {
		d.fail(d.h.UpdateSettings(func(s *settings.Settings) { s.Keybindings = map[string][]string{} }))
		return
	}
	resetTheme := false
	d.fail(d.h.UpdateSettings(func(s *settings.Settings) {
		for _, r := range p.rows {
			switch {
			case r.kind == rowField && r.field.key == themeKey:
				resetTheme = true
			case r.kind == rowField:
				r.field.set(s, r.field.defaultValue())
			case r.kind == rowPlugin:
				resetPlugin(s, r.status)
			}
		}
	}))
	if resetTheme {
		d.fail(d.h.SetTheme(theme.DefaultID, true))
	}
	for _, r := range p.rows {
		delete(d.notes, r.id())
	}
}

func (d *dialog) openConfig() {
	path := d.h.SettingsPath()
	d.close()
	if _, err := d.h.OpenDocument(path); err != nil {
		d.h.Toast(plugin.ToastError, "Open: "+err.Error())
	}
}

func (d *dialog) leaveAndRun(command string) {
	if command == "" {
		return
	}
	d.close()
	d.h.RunCommand(command)
}

func (d *dialog) openDropdown(f *field) {
	options := d.optionsFor(f)
	at := slices.IndexFunc(options, func(o option) bool { return o.Value == d.fieldValue(f).(string) })
	d.drop = dropdown{options: options, selected: max(at, 0)}
	d.settleDrop(d.drop.selected, 1)
	d.drop.offset = max(0, d.drop.selected-1)
	d.mode = modeDropdown
}

func (d *dialog) settleDrop(at, step int) {
	n := len(d.drop.options)
	at = max(0, min(n-1, at))
	for range n {
		if !d.drop.options[at].Header {
			d.drop.selected = at
			return
		}
		at = (at + step + n) % n
	}
}

func (d *dialog) dropdownKey(e plugin.KeyEvent) bool {
	n := len(d.drop.options)
	switch e.Key {
	case "up":
		d.settleDrop((d.drop.selected-1+n)%n, -1)
	case "down":
		d.settleDrop((d.drop.selected+1)%n, 1)
	case "pgup":
		d.settleDrop(max(0, d.drop.selected-5), -1)
	case "pgdown":
		d.settleDrop(min(n-1, d.drop.selected+5), 1)
	case "home":
		d.settleDrop(0, 1)
	case "end":
		d.settleDrop(n-1, -1)
	case "enter", "space":
		d.chooseOption(d.drop.selected)
	case "esc", "tab", "left":
		d.mode = modeBrowse
	}
	return true
}

func (d *dialog) chooseOption(i int) {
	d.mode = modeBrowse
	r := d.selectedRow()
	if r == nil || r.kind != rowField || i < 0 || i >= len(d.drop.options) || d.drop.options[i].Header {
		return
	}
	d.applyField(r.field, d.drop.options[i].Value)
}

func (d *dialog) startEdit(f *field) {
	d.editor.SetValue(f.format(d.fieldValue(f)))
	d.editor.SelectAll()
	d.editProblem, d.candidates = "", nil
	delete(d.notes, f.key)
	d.mode = modeEdit
}

func (d *dialog) editKey(e plugin.KeyEvent) bool {
	r := d.selectedRow()
	if r == nil || r.kind != rowField {
		d.mode = modeBrowse
		return true
	}
	switch e.Key {
	case "esc":
		d.mode = modeBrowse
	case "enter":
		d.commitEdit()
	case "tab":
		if r.field.path && r.field.key != "vault.root" {
			d.completePath(r.field)
		} else {
			d.commitEdit()
		}
	case "up", "down", "pgup", "pgdown":
		if d.commitEdit() {
			page := max(1, d.listH-1)
			d.moveSelection(map[string]int{"up": -1, "down": 1, "pgup": -page, "pgdown": page}[e.Key])
		}
	default:
		d.candidates, d.editProblem = nil, ""
		d.editor.HandleKey(e)
	}
	return true
}

func (d *dialog) commitEdit() bool {
	r := d.selectedRow()
	if r == nil || r.kind != rowField {
		d.mode = modeBrowse
		return true
	}
	value, problem := r.field.parse(d.editor.Value())
	if preview := r.field.option.Preview; problem == "" && preview != nil {
		if text, valid := preview(d.editor.Value()); !valid {
			problem = text
		}
	}
	if problem != "" {
		d.editProblem = problem
		return false
	}
	d.mode = modeBrowse
	d.applyField(r.field, value)
	return true
}

func (d *dialog) completePath(f *field) {
	value := d.editor.Value()
	dir, base := "", value
	if i := strings.LastIndex(value, "/"); i >= 0 {
		dir, base = value[:i+1], value[i+1:]
	}
	entries, err := d.h.ListDir(strings.TrimSuffix(dir, "/"))
	if err != nil {
		d.candidates = nil
		return
	}
	var found []string
	for _, entry := range entries {
		if !strings.HasPrefix(strings.ToLower(entry.Name), strings.ToLower(base)) {
			continue
		}
		switch {
		case entry.IsDir && f.key == "notes.folder":
			found = append(found, dir+entry.Name)
		case entry.IsDir:
			found = append(found, dir+entry.Name+"/")
		case f.key != "notes.folder":
			found = append(found, dir+entry.Name)
		}
	}
	d.candidates = nil
	switch len(found) {
	case 0:
	case 1:
		d.editor.SetValue(found[0])
	default:
		if prefix := sharedPrefix(found); len(prefix) > len(value) {
			d.editor.SetValue(prefix)
		}
		d.candidates = found
	}
}

func sharedPrefix(values []string) string {
	prefix := values[0]
	for _, v := range values[1:] {
		n := 0
		for n < len(prefix) && n < len(v) && prefix[n] == v[n] {
			n++
		}
		prefix = prefix[:n]
	}
	return prefix
}

func (d *dialog) startCapture(add bool) {
	r := d.selectedRow()
	if r == nil || r.kind != rowKey {
		return
	}
	delete(d.notes, r.id())
	d.addBinding = add
	d.captureFirst = ""
	d.mode = modeCapture
	d.zone = zoneList
}

func (d *dialog) enhanced() bool {
	return d.h.EnhancedKeyboard()
}

func (d *dialog) captureKey(e plugin.KeyEvent) bool {
	r := d.selectedRow()
	if e.Key == "esc" || r == nil || r.kind != rowKey {
		d.mode, d.captureFirst = modeBrowse, ""
		return true
	}
	key := keys.Normalize(e.Key)
	if key == "" {
		return true
	}
	if d.captureFirst == "" {
		if e.Text != "" {
			d.notes[r.id()] = note{text: keys.Display(key) + " types text; hold Ctrl or Alt, or use a function key", level: noteError}
			return true
		}
		delete(d.notes, r.id())
		d.captureFirst = key
		return true
	}
	first := d.captureFirst
	d.captureFirst = ""
	if key == "enter" {
		d.captured(r, first)
		return true
	}
	d.captured(r, first+" "+key)
	return true
}

func (d *dialog) captured(r *row, key string) {
	set := d.bindings()
	self := r.command.ID
	if d.addBinding {
		self = ""
	}
	first, _, chord := strings.Cut(key, " ")
	if !chord {
		if other, sequence, found := set.chordStartedBy(key, self, set.scopes[r.command.ID]); found {
			d.notes[r.id()] = note{level: noteError,
				text: keys.Display(key) + " begins the chord " + keys.Display(sequence) + " (" + d.commandTitle(other) + ") and cannot be a key on its own"}
			return
		}
	} else if other, found := set.boundAlone(first, self, set.scopes[r.command.ID]); found {
		d.notes[r.id()] = note{level: noteError,
			text: keys.Display(first) + " already runs " + d.commandTitle(other) + " on its own, so a chord cannot start with it"}
		return
	}
	d.pending = pendingBinding{command: r.command.ID, key: key, add: d.addBinding, holders: set.holders(key, r.command.ID)}
	if len(d.pending.holders) > 0 {
		d.mode = modeConflict
		d.zone = zoneActions
		d.syncButtons()
		d.actions.SetFocused(0)
		return
	}
	d.commitBinding(false)
}

func (d *dialog) conflictKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "esc":
		d.cancelConflict()
	case "left", "right", "tab", "shift+tab", "enter", "space":
		d.actions.HandleKey(e)
	default:
		switch strings.ToLower(e.Text) {
		case "s":
			d.commitBinding(true)
		case "k":
			d.commitBinding(false)
		case "c":
			d.cancelConflict()
		}
	}
	return true
}

func (d *dialog) cancelConflict() {
	d.mode, d.zone = modeBrowse, zoneList
	if r := d.selectedRow(); r != nil {
		d.notes[r.id()] = note{text: "Nothing changed; " + keys.Display(d.pending.key) + " stays with " + d.commandTitle(d.pending.holders[0])}
	}
}

func (d *dialog) commitBinding(swap bool) {
	p := d.pending
	set := d.bindings()
	var change bindingChange
	replaced := ""
	if p.add {
		change = set.add(p.command, p.key)
	} else {
		change = set.rebind(p.command, p.key)
		if old := set.current[p.command]; len(old) > 0 {
			replaced = old[0]
		}
	}
	if swap {
		change = set.takeFrom(change, p.key, p.holders, replaced)
	}
	d.fail(d.h.UpdateSettings(func(s *settings.Settings) { set.apply(s.Keybindings, change) }))
	d.mode, d.zone = modeBrowse, zoneList
	text := keys.Display(p.key) + " now runs " + d.commandTitle(p.command) + "; " + reachability(p.key, d.enhanced())
	level := noteGood
	if len(p.holders) > 0 && !swap {
		text = keys.Display(p.key) + " is shared with " + d.commandTitle(p.holders[0]) + "; " + reachability(p.key, d.enhanced())
		level = noteWarn
	}
	if others := set.elsewhere(p.key, p.command); len(others) > 0 {
		text += "; " + d.commandTitle(others[0]) + " keeps it " + set.scopes[others[0]].where()
	}
	d.notes["key:"+p.command] = note{text: text, level: level}
}

func (d *dialog) removeBinding(r *row) {
	set := d.bindings()
	change := set.removeLast(r.command.ID)
	if len(change) == 0 {
		return
	}
	delete(d.notes, r.id())
	d.fail(d.h.UpdateSettings(func(s *settings.Settings) { set.apply(s.Keybindings, change) }))
}

const (
	actionReset     = "Reset to default"
	actionRebind    = "Rebind"
	actionAddKey    = "Add key"
	actionRemoveKey = "Remove key"
	actionResetKey  = "Reset"
	actionSwap      = "Swap"
	actionKeepBoth  = "Keep both"
	actionCancel    = "Cancel"
	footerResetPage = "Reset page"
	footerConfig    = "Open as Text"
	footerClose     = "Close"
)

func labels(names ...string) []plugin.Button {
	out := make([]plugin.Button, len(names))
	for i, n := range names {
		out[i] = plugin.Button{Label: n}
	}
	return out
}

func (d *dialog) actionItems() []plugin.Button {
	if d.mode == modeConflict {
		return labels(actionSwap, actionKeepBoth, actionCancel)
	}
	return actionsFor(d.contextRow())
}

func actionsFor(r *row) []plugin.Button {
	if r == nil {
		return nil
	}
	switch r.kind {
	case rowField:
		return labels(actionReset)
	case rowKey:
		return labels(actionRebind, actionAddKey, actionRemoveKey, actionResetKey)
	}
	return nil
}

func (d *dialog) contextRow() *row {
	if d.mode != modeBrowse || d.zone == zoneList || d.zone == zoneActions || (d.zone == zoneSearch && d.searching()) {
		return d.selectedRow()
	}
	return nil
}

func sameLabels(a, b []plugin.Button) bool {
	return slices.EqualFunc(a, b, func(x, y plugin.Button) bool { return x.Label == y.Label })
}

func (d *dialog) syncButtons() {
	if items := d.actionItems(); !sameLabels(items, d.actions.Items) {
		d.actions.Items = items
		d.actions.SetFocused(0)
	}
	footer := labels(footerResetPage, footerConfig, footerClose)
	if d.searching() {
		footer = labels(footerConfig, footerClose)
	}
	if !sameLabels(footer, d.footer.Items) {
		d.footer.Items = footer
		d.footer.SetFocused(len(footer) - 1)
	}
	if d.zone == zoneActions && len(d.actions.Items) == 0 {
		d.zone = zoneList
	}
	if d.zone == zoneList && d.selectedRow() == nil {
		d.zone = zoneSearch
	}
}

func (d *dialog) actionPressed(index int) {
	if index < 0 || index >= len(d.actions.Items) {
		return
	}
	label := d.actions.Items[index].Label
	if d.mode == modeConflict {
		switch label {
		case actionSwap:
			d.commitBinding(true)
		case actionKeepBoth:
			d.commitBinding(false)
		default:
			d.cancelConflict()
		}
		return
	}
	d.leaveModes()
	r := d.selectedRow()
	if r == nil {
		return
	}
	switch label {
	case actionReset, actionResetKey:
		d.resetRow(r)
	case actionRebind:
		d.startCapture(false)
	case actionAddKey:
		d.startCapture(true)
	case actionRemoveKey:
		d.removeBinding(r)
	}
}

func (d *dialog) footerPressed(index int) {
	if index < 0 || index >= len(d.footer.Items) {
		return
	}
	d.leaveModes()
	d.zone = zoneFooter
	switch d.footer.Items[index].Label {
	case footerResetPage:
		d.resetPage()
	case footerConfig:
		d.openConfig()
	case footerClose:
		d.close()
	}
}

func (d *dialog) leaveModes() {
	d.captureFirst = ""
	switch d.mode {
	case modeEdit:
		d.commitEdit()
	case modeConflict:
		d.cancelConflict()
	}
	d.mode = modeBrowse
}
