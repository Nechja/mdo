package themestudio

import (
	"fmt"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

type entry struct {
	header string
	note   string
	theme  *theme.Theme
}

type action struct {
	label  string
	key    string
	danger bool
	run    func()
}

type browser struct {
	s        *studio
	rows     []entry
	list     listBox
	actions  []action
	buttons  buttonFlow
	onButton bool
	width    int
}

func newBrowser(s *studio) *browser {
	b := &browser{s: s}
	b.list.count = func() int { return len(b.rows) }
	b.list.selectable = func(i int) bool { return b.rows[i].theme != nil }
	b.list.onSelect = func(int) { b.selectionChanged() }
	b.list.onAccept = func(int) { b.apply() }
	b.list.onFocus = func() { b.onButton = false }
	b.buttons.onPress = func(i int) { b.actions[i].run() }
	b.reload(s.p.activeID)
	return b
}

func (b *browser) reload(selectID string) {
	b.rows = b.rows[:0]
	hasMine := false
	for _, g := range theme.Grouped(b.s.h.Themes().List()) {
		b.rows = append(b.rows, entry{header: g.Collection})
		for _, t := range g.Themes {
			b.rows = append(b.rows, entry{theme: t})
		}
		hasMine = hasMine || g.Collection == theme.CollectionMine
	}
	if !hasMine {
		b.rows = append(b.rows, entry{header: theme.CollectionMine}, entry{note: "None yet. Press N to make your own flag."})
	}
	for i, row := range b.rows {
		if row.theme != nil && row.theme.ID == selectID {
			b.list.setSelected(i)
			b.list.pinTop = true
		}
	}
	b.selectionChanged()
}

func (b *browser) selected() *theme.Theme {
	if i := b.list.current(); i >= 0 {
		return b.rows[i].theme
	}
	return nil
}

func (b *browser) selectionChanged() {
	b.actions = []action{{label: "Apply", key: "a", run: b.apply}}
	if t := b.selected(); t != nil && !isBuiltin(t.ID) {
		b.actions = append(b.actions, action{label: "Edit", key: "e", run: b.edit})
	}
	b.actions = append(b.actions, action{label: "New", key: "n", run: b.newTheme}, action{label: "Duplicate", key: "d", run: b.duplicate})
	if t := b.selected(); t != nil && !isBuiltin(t.ID) {
		b.actions = append(b.actions, action{label: "Rename", key: "r", run: b.rename}, action{label: "Delete", key: "delete", danger: true, run: b.remove})
	}
	b.actions = append(b.actions, action{label: "Export", key: "x", run: b.export}, action{label: "Import", key: "i", run: b.importTheme})
	if t := b.selected(); t != nil {
		if _, paired := b.s.h.Themes().Counterpart(t.ID); !paired {
			b.actions = append(b.actions, action{label: titleCase(opposite(t.Dark)) + " twin", key: "c", run: b.counterpart})
		}
	}
	b.buttons.items = b.buttons.items[:0]
	for _, a := range b.actions {
		b.buttons.items = append(b.buttons.items, plugin.Button{Label: a.label, Danger: a.danger})
	}
	b.s.syncPreview()
}

func (b *browser) back() { b.s.close() }

func (b *browser) paste(string) bool { return false }

func (b *browser) hint() []string {
	if t := b.selected(); t != nil && isBuiltin(t.ID) {
		return []string{"Enter apply", "N new", "D duplicate to edit", "X export", "I import", "Esc close"}
	}
	return []string{"Enter apply", "E edit", "N new", "D duplicate", "R rename", "Del delete", "Esc close"}
}

func (b *browser) key(e plugin.KeyEvent) bool {
	if e.Key == "tab" || e.Key == "shift+tab" {
		b.onButton = !b.onButton
		return true
	}
	for _, a := range b.actions {
		if e.Key == a.key || (len(a.key) == 1 && strings.EqualFold(e.Text, a.key)) {
			a.run()
			return true
		}
	}
	if b.onButton {
		if !b.buttons.key(e, b.width-2) && (e.Key == "up" || e.Key == "down") {
			b.onButton = false
		}
		return e.Key != "esc"
	}
	return b.list.key(e)
}

const stripeBarWidth = 8

func (b *browser) draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	title := c.StyleOn(theme.DialogTitle, theme.Dialog)
	c.TextTruncated(1, 0, w-2, "Themes", title)
	b.width = w
	buttonsH := b.buttons.height(w - 2)
	b.list.draw(c.Sub(draw.Rect{Y: 1, W: w, H: h - 2 - buttonsH}), b.drawRow)
	b.buttons.draw(c.Sub(draw.Rect{X: 1, Y: h - buttonsH, W: w - 2, H: buttonsH}), focused && b.onButton)
}

func (b *browser) drawRow(c draw.Canvas, y, index int, selected bool) {
	row, w := b.rows[index], c.Width()
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	switch {
	case row.header != "":
		c.TextTruncated(1, y, w-2, row.header, muted.With(draw.Bold))
		return
	case row.theme == nil:
		c.TextTruncated(3, y, w-4, row.note, muted)
		return
	}
	st := c.Style(theme.PickerItem)
	if selected {
		st = c.Style(theme.PickerItemSelected)
	}
	c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
	if row.theme.ID == b.s.p.activeID {
		c.Text(1, y, c.Icon(icons.Check), st)
	}
	right := w - 1
	if w >= 30 {
		right -= stripeBarWidth + 1
		for i, colour := range row.theme.StripeBar(stripeBarWidth) {
			c.Set(right+1+i, y, " ", 1, draw.Style{BG: draw.FromThemeColor(colour)})
		}
	}
	kind := "light"
	if row.theme.Dark {
		kind = "dark"
	}
	if right-3 >= draw.TextWidth(row.theme.Name)+len(kind)+2 {
		faded := st
		if !selected {
			faded = muted.WithBG(st.BG)
		}
		c.TextRight(right, y, kind, faded)
		right -= len(kind) + 1
	}
	c.TextTruncated(3, y, right-3, row.theme.Name, st)
}

func (b *browser) apply() {
	if t := b.selected(); t != nil && b.s.p.activate(t) {
		b.s.resync()
	}
}

func (b *browser) edit() {
	if t := b.selected(); t != nil && !isBuiltin(t.ID) {
		b.s.openEditor(b.s.lib.definitionOf(t), false)
	}
}

func (b *browser) promptName(title, label, initial, keepID string, accept func(name string)) {
	b.s.h.Prompt(plugin.PromptOptions{
		Title: title, Label: label, Initial: initial, Placeholder: "My flag",
		Validate: func(value string) string { return b.s.lib.nameProblem(value, keepID) },
		OnAccept: func(value string) { accept(strings.TrimSpace(value)) },
	})
}

func (b *browser) newTheme() {
	b.promptName("New Theme", "Name your theme. You can change everything else afterwards.", "", "", func(name string) {
		b.pickBase(func(base *theme.Theme) {
			b.pickAppearance(base.Dark, func(dark bool) {
				b.s.openEditor(theme.Definition{
					ID: theme.NormalizeID(name), Name: name, Base: base.ID, Dark: &dark,
					Stripes: hexList(base.Stripes()), Roles: map[string]theme.RoleOverride{},
				}, true)
			})
		})
	})
}

func themeItems(themes []*theme.Theme, currentID string) []plugin.PickItem {
	items := make([]plugin.PickItem, 0, len(themes))
	for _, t := range themes {
		section := "Light"
		if t.Dark {
			section = "Dark"
		}
		items = append(items, plugin.PickItem{
			Label: t.Name, Detail: t.ID, Section: section, Icon: icons.Palette, HasIcon: true, Data: t.ID, Current: t.ID == currentID,
		})
	}
	return items
}

func (b *browser) pickBase(accept func(base *theme.Theme)) {
	current := ""
	if t := b.selected(); t != nil {
		current = t.ID
	}
	b.s.h.Pick(plugin.PickOptions{
		Title: "Base Theme", Placeholder: "Start from which theme?", Items: themeItems(b.s.h.Themes().List(), current),
		OnAccept: func(item plugin.PickItem) {
			if t, ok := b.s.h.Themes().Get(item.Data.(string)); ok {
				accept(t)
			}
		},
	})
}

func (b *browser) pickAppearance(dark bool, accept func(dark bool)) {
	b.s.h.Pick(plugin.PickOptions{
		Title: "Appearance", Placeholder: "Dark or light?",
		Items: []plugin.PickItem{
			{Label: "Dark", Detail: "light text on a dark background", Data: true, Current: dark},
			{Label: "Light", Detail: "dark text on a light background", Data: false, Current: !dark},
		},
		OnAccept: func(item plugin.PickItem) { accept(item.Data.(bool)) },
	})
}

func (b *browser) duplicate() {
	t := b.selected()
	if t == nil {
		return
	}
	b.promptName("Duplicate "+t.Name, "Name the copy.", t.Name+" Copy", "", func(name string) {
		def := b.s.lib.definitionOf(t)
		def.ID, def.Name = theme.NormalizeID(name), name
		b.s.openEditor(def, true)
	})
}

func (b *browser) rename() {
	t := b.selected()
	if t == nil || isBuiltin(t.ID) {
		return
	}
	label := "Its file " + t.ID + ".toml is renamed too."
	if twin, ok := b.s.lib.twinOf(t); ok {
		label = "Its file " + t.ID + ".toml and its " + opposite(t.Dark) + " twin " + twin.Name + " are renamed too."
	}
	b.s.h.Prompt(plugin.PromptOptions{
		Title: "Rename " + t.Name, Label: label, Initial: t.Name,
		Validate: func(value string) string { return b.s.lib.renameProblem(t, strings.TrimSpace(value)) },
		OnAccept: func(value string) { b.renameTo(t, strings.TrimSpace(value)) },
	})
}

func (b *browser) renameTo(t *theme.Theme, name string) {
	twin, paired := b.s.lib.twinOf(t)
	saved, ok := b.renameOne(t, theme.NormalizeID(name), name)
	if !ok {
		return
	}
	if paired && saved.ID != t.ID {
		id, twinName := twinTarget(twin, saved.ID, saved.Name)
		if id != twin.ID {
			if _, ok := b.renameOne(twin, id, twinName); !ok {
				b.reload(saved.ID)
				b.s.resync()
				return
			}
		}
	}
	if saved.ID != t.ID {
		message := "Renamed to " + saved.Name + " (" + saved.ID + ".toml)"
		if other, ok := b.s.h.Themes().Counterpart(saved.ID); ok && paired {
			message = "Renamed the twins to " + saved.Name + " and " + other.Name
		}
		b.s.p.say(plugin.ToastSuccess, message)
	}
	b.reload(saved.ID)
	b.s.resync()
}

func (b *browser) renameOne(t *theme.Theme, id, name string) (*theme.Theme, bool) {
	def := b.s.lib.definitionOf(t)
	def.ID, def.Name = id, name
	wasActive := b.s.p.activeID == t.ID
	saved, err := b.s.lib.rename(t.ID, def)
	if b.s.p.fail("Rename", err) {
		return nil, false
	}
	if wasActive && b.s.p.fail("Theme", b.s.h.SetTheme(saved.ID, true)) {
		return nil, false
	}
	if saved.ID != t.ID && b.s.p.fail("Rename", b.s.lib.remove(t.ID)) {
		b.reload(saved.ID)
		b.s.resync()
		return nil, false
	}
	return saved, true
}

func (b *browser) counterpart() {
	t := b.selected()
	if t == nil {
		return
	}
	if other, ok := b.s.h.Themes().Counterpart(t.ID); ok {
		b.reload(other.ID)
		b.s.resync()
		return
	}
	b.s.p.offerCounterpart(t, func(created *theme.Theme) {
		b.reload(created.ID)
		b.s.resync()
	})
}

func (b *browser) refreshActive(id string) {
	if b.s.p.activeID == id {
		b.s.p.fail("Theme", b.s.h.SetTheme(id, true))
	}
}

func (b *browser) remove() {
	t := b.selected()
	if t == nil || isBuiltin(t.ID) {
		return
	}
	if users := b.s.lib.dependants(t.ID); len(users) > 0 {
		b.s.h.Confirm(plugin.ConfirmOptions{
			Title:   "Cannot delete " + t.Name,
			Message: "It is the base of " + strings.Join(users, ", ") + ". Delete or re-base those themes first.",
		})
		return
	}
	message := "Delete the theme " + t.Name + " and its file " + t.ID + ".toml?"
	if t.ID == b.s.p.activeID {
		message += "\nIt is the active theme, so the default theme takes over."
	}
	b.s.h.Confirm(plugin.ConfirmOptions{
		Title: "Delete Theme", Message: message,
		Buttons: []plugin.Button{{Label: "Delete", Danger: true}, {Label: "Cancel", Default: true}},
		OnChoice: func(choice int) {
			if choice == 0 {
				b.deleteTheme(t)
			}
		},
	})
}

func (b *browser) deleteTheme(t *theme.Theme) {
	if t.ID == b.s.p.activeID && b.s.p.fail("Theme", b.s.h.SetTheme(theme.DefaultID, true)) {
		return
	}
	if b.s.p.fail("Delete", b.s.lib.remove(t.ID)) {
		return
	}
	at := b.list.current()
	b.reload("")
	b.list.setSelected(min(at, len(b.rows)-1))
	b.selectionChanged()
	b.s.resync()
	b.s.p.say(plugin.ToastSuccess, "Deleted the theme "+t.Name)
}

func (b *browser) export() {
	if t := b.selected(); t != nil {
		openExport(b.s, t)
	}
}

func (b *browser) importTheme() {
	b.s.h.Prompt(plugin.PromptOptions{
		Title: "Import Theme", Label: "Path of a theme .toml file (relative paths start at the notes folder).", Placeholder: "~/Downloads/my-flag.toml",
		Validate: func(value string) string {
			if strings.TrimSpace(value) == "" {
				return "Enter the path of a .toml file"
			}
			return ""
		},
		OnAccept: func(value string) {
			plan, err := b.s.lib.planImport(value)
			if b.s.p.fail("Import", err) {
				return
			}
			if !plan.replaces {
				b.runImport(plan)
				return
			}
			b.s.h.Confirm(plugin.ConfirmOptions{
				Title: "Replace Theme", Message: "A theme with the id " + plan.id + " already exists. Replace it with the imported file?",
				Buttons: []plugin.Button{{Label: "Replace", Danger: true}, {Label: "Cancel", Default: true}},
				OnChoice: func(choice int) {
					if choice == 0 {
						b.runImport(plan)
					}
				},
			})
		},
	})
}

func (b *browser) runImport(plan importPlan) {
	t, notes, err := b.s.lib.runImport(plan)
	if err != nil {
		b.reportImportProblems(plan.id, err)
		return
	}
	if len(notes) > 0 {
		b.s.p.say(plugin.ToastWarn, "Imported "+t.Name+", but "+plan.id+".toml: "+notes[0])
	} else {
		b.s.p.say(plugin.ToastSuccess, "Imported the theme "+t.Name)
	}
	b.refreshActive(t.ID)
	b.reload(t.ID)
	b.s.resync()
}

func problemList(err error) []string {
	var out []string
	for _, line := range strings.Split(err.Error(), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "valid roles:") {
			continue
		}
		if _, rest, found := strings.Cut(line, "\": "); found && strings.HasPrefix(line, "theme \"") {
			line = rest
		}
		out = append(out, line)
	}
	return out
}

func (b *browser) reportImportProblems(id string, err error) {
	problems := problemList(err)
	if len(problems) <= 1 {
		b.s.p.fail("Import", err)
		return
	}
	for i, problem := range problems {
		problems[i] = b.s.h.Icons().Glyph(icons.Bullet) + " " + problem
	}
	b.s.h.Confirm(plugin.ConfirmOptions{
		Title:   "Cannot Import " + id,
		Message: fmt.Sprintf("The file has %d problems; nothing was imported.\n%s", len(problems), strings.Join(problems, "\n")),
	})
}
