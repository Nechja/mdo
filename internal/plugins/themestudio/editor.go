package themestudio

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/widget"
)

const (
	tabStripes = iota
	tabRoles
	tabDetails
	tabCount
)

var tabTitles = [tabCount]string{"Stripes", "Roles", "Details"}

const (
	zoneTabs = iota
	zonePrimary
	zoneSecondary
	zoneBottom
	zoneCount
)

type roleRow struct {
	header string
	role   theme.Role
}

type editor struct {
	s        *studio
	def      theme.Definition
	isNew    bool
	dirty    bool
	pristine string
	resolved *theme.Theme
	problem  string

	tab   int
	focus int

	stripes       listBox
	stripeActions widget.Buttons
	search        *widget.Input
	roleRows      []roleRow
	collapsed     map[string]bool
	roles         listBox
	details       *fieldList
	bottom        widget.Buttons
}

func newEditor(s *studio, def theme.Definition, isNew bool) *editor {
	e := &editor{s: s, def: cloneDefinition(def), isNew: isNew, dirty: isNew, focus: zonePrimary, search: widget.NewInput()}
	e.stripes.count = func() int { return len(e.stripeList()) }
	e.stripes.onAccept = func(int) { e.editStripe() }
	e.stripes.onMove = e.moveStripe
	e.stripes.onFocus = func() { e.focus = zonePrimary }
	e.stripeActions.Items = []plugin.Button{{Label: "Add"}, {Label: "Remove"}, {Label: "Up"}, {Label: "Down"}, {Label: "Colour"}}
	e.stripeActions.OnPress = func(i int) {
		e.focus = zoneSecondary
		[]func(){e.addStripe, e.removeStripe, func() { e.shiftStripe(-1) }, func() { e.shiftStripe(1) }, e.editStripe}[i]()
	}
	e.search.Placeholder = "Filter roles"
	e.search.OnChange = func(string) { e.filterRoles() }
	e.roles.count = func() int { return len(e.roleRows) }
	e.collapsed = map[string]bool{}
	e.roles.acceptOnClick = func(i int) bool { return e.roleRows[i].header != "" }
	e.roles.onAccept = func(i int) {
		if header := e.roleRows[i].header; header != "" {
			e.setCollapsed(header, !e.collapsed[header])
			return
		}
		s.preview.reveal(e.roleRows[i].role)
		s.push(newRoleScreen(e, e.roleRows[i].role))
	}
	e.roles.onFocus = func() { e.focus = zoneSecondary }
	e.details = newFieldList(func() { e.focus = zonePrimary }, e.detailFields()...)
	e.bottom.Items = []plugin.Button{{Label: "Save", Default: true}, {Label: "Save & Apply"}, {Label: "Cancel"}}
	e.bottom.OnPress = func(i int) {
		e.focus = zoneBottom
		[]func(){func() { e.save(false) }, func() { e.save(true) }, e.back}[i]()
	}
	e.pristine = encodeDefinition(e.def)
	e.filterRoles()
	e.rebuild()
	return e
}

func (e *editor) rebuild() {
	t, err := e.s.h.Themes().Resolve(e.def)
	if err != nil {
		e.problem = firstLine(err.Error())
	} else {
		e.resolved, e.problem = t, ""
	}
	e.dirty = e.isNew || encodeDefinition(e.def) != e.pristine
	e.s.syncPreview()
}

func (e *editor) touch() { e.rebuild() }

func (e *editor) stripeList() []string {
	if len(e.def.Stripes) > 0 || e.resolved == nil {
		return e.def.Stripes
	}
	return hexList(e.resolved.Stripes())
}

func (e *editor) ownStripes() {
	if len(e.def.Stripes) == 0 {
		e.def.Stripes = e.stripeList()
	}
}

func (e *editor) setStripes(stripes []string) {
	e.def.Stripes = stripes
	e.touch()
}

const maxStripes = 16

func (e *editor) addStripe() {
	if len(e.stripeList()) >= maxStripes {
		e.s.p.say(plugin.ToastInfo, fmt.Sprintf("A flag holds at most %d stripes", maxStripes))
		return
	}
	e.ownStripes()
	at := max(0, e.stripes.current())
	colour := "#FFFFFF"
	if at < len(e.def.Stripes) {
		colour = e.def.Stripes[at]
	}
	at = min(at+1, len(e.def.Stripes))
	e.setStripes(slices.Insert(slices.Clone(e.def.Stripes), at, colour))
	e.stripes.setSelected(at)
}

func (e *editor) removeStripe() {
	at := e.stripes.current()
	if at < 0 {
		return
	}
	if len(e.stripeList()) <= 1 {
		e.s.p.say(plugin.ToastInfo, "A flag needs at least one stripe")
		return
	}
	e.ownStripes()
	e.setStripes(slices.Delete(slices.Clone(e.def.Stripes), at, at+1))
	e.stripes.setSelected(min(at, len(e.def.Stripes)-1))
}

func (e *editor) moveStripe(from, to int) bool {
	if n := len(e.stripeList()); from < 0 || to < 0 || from >= n || to >= n || from == to {
		return false
	}
	e.ownStripes()
	stripes := slices.Clone(e.def.Stripes)
	moved := stripes[from]
	stripes = slices.Insert(slices.Delete(stripes, from, from+1), to, moved)
	e.setStripes(stripes)
	return true
}

func (e *editor) shiftStripe(delta int) {
	from := e.stripes.current()
	if e.moveStripe(from, from+delta) {
		e.stripes.setSelected(from + delta)
	}
}

func (e *editor) editStripe() {
	at := e.stripes.current()
	if at < 0 {
		return
	}
	before := slices.Clone(e.def.Stripes)
	e.ownStripes()
	initial, err := theme.Hex(e.def.Stripes[at])
	if err != nil {
		initial = theme.RGB(255, 255, 255)
	}
	e.s.push(newColourPicker(e.s, fmt.Sprintf("Stripe %d", at+1), initial,
		func(c theme.Color) {
			stripes := slices.Clone(e.def.Stripes)
			stripes[at] = c.Hex()
			e.setStripes(stripes)
		},
		func(commit bool) {
			if !commit {
				e.def.Stripes = before
				e.rebuild()
			}
			e.s.pop()
		}))
}

func roleGroup(r theme.Role) string {
	switch {
	case r < theme.MDHeading1:
		return "UI"
	case r < theme.CodeKeyword:
		return "Markdown"
	case r < theme.DiagSpelling:
		return "Code"
	}
	return "Diagnostics"
}

func matchesAll(name string, terms []string) bool {
	for _, term := range terms {
		if !strings.Contains(name, term) {
			return false
		}
	}
	return true
}

func filteredRoles(query string, collapsed map[string]bool) []roleRow {
	terms := strings.Fields(strings.ToLower(query))
	var rows []roleRow
	group := ""
	for _, r := range theme.Roles() {
		if !matchesAll(strings.ToLower(roleGroup(r)+" "+r.String()), terms) {
			continue
		}
		g := roleGroup(r)
		if g != group {
			group = g
			rows = append(rows, roleRow{header: g})
		}
		if len(terms) == 0 && collapsed[g] {
			continue
		}
		rows = append(rows, roleRow{role: r})
	}
	return rows
}

func (e *editor) filterRoles() {
	e.roleRows = filteredRoles(e.search.Value(), e.collapsed)
	e.roles.setSelected(e.firstRole())
}

func (e *editor) firstRole() int {
	for i, row := range e.roleRows {
		if row.header == "" {
			return i
		}
	}
	return 0
}

func (e *editor) setCollapsed(group string, collapsed bool) {
	if e.search.Value() != "" {
		return
	}
	e.collapsed[group] = collapsed
	e.roleRows = filteredRoles("", e.collapsed)
	for i, row := range e.roleRows {
		if row.header == group {
			e.roles.setSelected(i)
		}
	}
}

func (e *editor) groupCount(group string) (roles, overridden int) {
	for _, r := range theme.Roles() {
		if roleGroup(r) != group {
			continue
		}
		roles++
		if _, ok := e.def.Roles[r.String()]; ok {
			overridden++
		}
	}
	return roles, overridden
}

func (e *editor) clearOverrides() {
	e.def.Roles = map[string]theme.RoleOverride{}
	e.touch()
}

func (e *editor) override(r theme.Role) theme.RoleOverride { return e.def.Roles[r.String()] }

func (e *editor) setOverride(r theme.Role, o theme.RoleOverride) {
	if o == (theme.RoleOverride{}) {
		delete(e.def.Roles, r.String())
	} else {
		e.def.Roles[r.String()] = o
	}
	e.touch()
}

func (e *editor) detailFields() []field {
	return []field{
		{
			label: "Name", value: func() string { return e.def.Name },
			enter: func() {
				e.s.h.Prompt(plugin.PromptOptions{
					Title: "Theme Name", Initial: e.def.Name,
					Validate: e.nameProblem,
					OnAccept: func(value string) {
						e.def.Name = strings.TrimSpace(value)
						if e.isNew {
							e.def.ID = theme.NormalizeID(e.def.Name)
						}
						e.touch()
					},
				})
			},
		},
		{
			label: "Appearance", value: func() string { return e.appearance() },
			cycle: func(int) {
				dark := !e.dark()
				e.def.Dark = &dark
				e.touch()
			},
		},
		{
			label: "Base theme", value: func() string { return e.baseName() },
			enter: e.pickBase,
		},
		{
			label: "Background tint",
			value: func() string {
				if e.def.Tint == "" {
					return "automatic"
				}
				return e.def.Tint
			},
			swatch: func() (theme.Color, bool) {
				c, err := theme.Hex(e.def.Tint)
				return c, err == nil
			},
			marked: func() bool { return e.def.Tint != "" },
			enter:  e.editTint,
			reset: func() {
				e.def.Tint = ""
				e.touch()
			},
		},
		{
			label: "Role overrides",
			value: func() string {
				if n := len(e.def.Roles); n > 0 {
					return fmt.Sprintf("%d overridden", n)
				}
				return "none"
			},
			marked: func() bool { return len(e.def.Roles) > 0 },
			reset:  e.clearOverrides,
			enter:  func() { e.switchTab(tabRoles - e.tab) },
		},
		{
			label: "Collection",
			value: func() string {
				if e.def.Collection == "" {
					return theme.CollectionMine
				}
				return e.def.Collection
			},
			marked: func() bool { return e.def.Collection != "" },
			enter:  e.pickCollection,
			reset: func() {
				e.def.Collection = ""
				e.touch()
			},
		},
		{label: "File", value: func() string { return e.def.ID + ".toml" }},
	}
}

func (e *editor) pickCollection() {
	var items []plugin.PickItem
	seen := map[string]bool{}
	add := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			items = append(items, plugin.PickItem{Label: name, Data: name, Current: name == e.def.Collection || (e.def.Collection == "" && name == theme.CollectionMine)})
		}
	}
	add(theme.CollectionMine)
	for _, g := range theme.Grouped(e.s.h.Themes().List()) {
		add(g.Collection)
	}
	e.s.h.Pick(plugin.PickOptions{
		Title: "Collection", Placeholder: "Group this theme under…", Items: items,
		OnQuery: func(query string, p plugin.Picker) {
			custom := strings.TrimSpace(query)
			all := items
			if custom != "" && !seen[custom] {
				all = append(append([]plugin.PickItem(nil), items...), plugin.PickItem{Label: custom, Detail: "new collection", Data: custom})
			}
			p.SetItems(all)
		},
		OnAccept: func(item plugin.PickItem) {
			e.def.Collection = item.Data.(string)
			if e.def.Collection == theme.CollectionMine {
				e.def.Collection = ""
			}
			e.touch()
		},
	})
}

func (e *editor) nameProblem(value string) string {
	name := strings.TrimSpace(value)
	if e.isNew {
		return e.s.lib.nameProblem(name, e.def.ID)
	}
	if name == "" {
		return "Give the theme a name"
	}
	for _, t := range e.s.h.Themes().List() {
		if t.ID != e.def.ID && strings.EqualFold(t.Name, name) {
			return "Another theme is already called " + t.Name
		}
	}
	return ""
}

func (e *editor) dark() bool {
	if e.def.Dark != nil {
		return *e.def.Dark
	}
	return e.resolved != nil && e.resolved.Dark
}

func (e *editor) appearance() string {
	if e.dark() {
		return "Dark"
	}
	return "Light"
}

func (e *editor) baseName() string {
	if t, ok := e.s.h.Themes().Get(e.def.Base); ok {
		return t.Name
	}
	return e.def.Base
}

func (e *editor) pickBase() {
	var candidates []*theme.Theme
	for _, t := range e.s.h.Themes().List() {
		if t.ID != e.def.ID {
			candidates = append(candidates, t)
		}
	}
	e.s.h.Pick(plugin.PickOptions{
		Title: "Base Theme", Placeholder: "Derive from which theme?", Items: themeItems(candidates, theme.NormalizeID(e.def.Base)),
		OnAccept: func(item plugin.PickItem) {
			e.def.Base = item.Data.(string)
			e.touch()
		},
	})
}

func (e *editor) editTint() {
	before := e.def.Tint
	initial, err := theme.Hex(before)
	if err != nil && e.resolved != nil {
		initial = e.resolved.Style(theme.EditorBG).BG
	}
	e.s.push(newColourPicker(e.s, "Background tint", initial,
		func(c theme.Color) {
			e.def.Tint = c.Hex()
			e.touch()
		},
		func(commit bool) {
			if !commit {
				e.def.Tint = before
				e.rebuild()
			}
			e.s.pop()
		}))
}

func (e *editor) save(apply bool) {
	if e.problem != "" {
		e.s.p.say(plugin.ToastError, "Cannot save: "+e.problem)
		return
	}
	wasActive := e.s.p.activeID == e.def.ID
	saved, err := e.s.lib.save(e.def)
	if e.s.p.fail("Save", err) {
		return
	}
	e.dirty, e.isNew, e.pristine = false, false, encodeDefinition(e.def)
	message := "Saved the theme " + saved.Name
	if apply || wasActive {
		if e.s.p.fail("Theme", e.s.h.SetTheme(saved.ID, true)) {
			return
		}
	}
	if apply {
		message += " and applied it"
	}
	if apply {
		e.s.closeEditor(saved.ID)
	} else {
		e.s.resync()
	}
	e.s.p.say(plugin.ToastSuccess, message)
}

func (e *editor) back() {
	if !e.dirty {
		e.s.closeEditor(e.def.ID)
		return
	}
	e.s.h.Confirm(plugin.ConfirmOptions{
		Title: "Discard Changes", Message: e.def.Name + " has unsaved changes.",
		Buttons: []plugin.Button{{Label: "Discard", Danger: true}, {Label: "Keep Editing", Default: true}},
		OnChoice: func(choice int) {
			if choice == 0 {
				e.s.closeEditor(e.s.p.activeID)
			}
		},
	})
}

func (e *editor) paste(text string) bool {
	if e.tab != tabRoles {
		return false
	}
	e.focus = zonePrimary
	return e.search.HandlePaste(text)
}

func (e *editor) hint() []string {
	switch {
	case e.focus == zoneTabs:
		return []string{"Left/Right switch page", "Tab next", "Ctrl+S save", "Esc back"}
	case e.focus == zoneBottom:
		return []string{"Enter press", "Tab next", "Esc back"}
	case e.tab == tabStripes:
		return []string{"Enter colour", "Ins add", "Del remove", "Alt+Up/Down move", "Ctrl+S save"}
	case e.tab == tabRoles:
		return []string{"Type to filter", "Enter override", "Left/Right fold group", "Ctrl+S save", "Esc back"}
	}
	return []string{"Enter change", "Del reset", "Ctrl+S save", "Esc back"}
}

func (e *editor) hasZone(zone int) bool {
	return zone != zoneSecondary || e.tab != tabDetails
}

func (e *editor) moveFocus(delta int) {
	for {
		e.focus = (e.focus + delta + zoneCount) % zoneCount
		if e.hasZone(e.focus) {
			return
		}
	}
}

func (e *editor) switchTab(delta int) {
	e.tab = (e.tab + delta + tabCount) % tabCount
	if !e.hasZone(e.focus) {
		e.focus = zonePrimary
	}
}

func (e *editor) key(ev plugin.KeyEvent) bool {
	switch ev.Key {
	case "tab":
		e.moveFocus(1)
		return true
	case "shift+tab":
		e.moveFocus(-1)
		return true
	case "ctrl+s":
		e.save(false)
		return true
	case "ctrl+pgdown":
		e.switchTab(1)
		return true
	case "ctrl+pgup":
		e.switchTab(-1)
		return true
	}
	switch e.focus {
	case zoneTabs:
		return e.tabsKey(ev)
	case zoneBottom:
		return e.buttonsKey(&e.bottom, ev)
	}
	switch e.tab {
	case tabStripes:
		if e.focus == zoneSecondary {
			return e.buttonsKey(&e.stripeActions, ev)
		}
		return e.stripesKey(ev)
	case tabRoles:
		return e.rolesKey(ev)
	}
	if e.details.key(ev) {
		return true
	}
	return e.edgeKey(ev)
}

func (e *editor) edgeKey(ev plugin.KeyEvent) bool {
	switch ev.Key {
	case "up":
		e.moveFocus(-1)
	case "down":
		e.moveFocus(1)
	default:
		return false
	}
	return true
}

func (e *editor) tabsKey(ev plugin.KeyEvent) bool {
	switch ev.Key {
	case "left":
		e.switchTab(-1)
	case "right":
		e.switchTab(1)
	case "down", "enter":
		e.focus = zonePrimary
	default:
		return false
	}
	return true
}

func (e *editor) buttonsKey(buttons *widget.Buttons, ev plugin.KeyEvent) bool {
	switch ev.Key {
	case "left", "right", "enter", "space":
		return buttons.HandleKey(ev)
	}
	return e.edgeKey(ev)
}

func (e *editor) stripesKey(ev plugin.KeyEvent) bool {
	switch ev.Key {
	case "insert", "+", "a":
		e.addStripe()
	case "delete", "backspace", "-":
		e.removeStripe()
	case "alt+up", "shift+up":
		e.shiftStripe(-1)
	case "alt+down", "shift+down":
		e.shiftStripe(1)
	case "up":
		if e.stripes.current() <= 0 {
			e.focus = zoneTabs
			break
		}
		e.stripes.key(ev)
	case "down":
		if e.stripes.current() >= len(e.stripeList())-1 {
			e.focus = zoneSecondary
			break
		}
		e.stripes.key(ev)
	default:
		return e.stripes.key(ev)
	}
	return true
}

func (e *editor) rolesKey(ev plugin.KeyEvent) bool {
	switch ev.Key {
	case "up", "down", "pgup", "pgdown", "enter":
		if e.focus == zonePrimary && ev.Key == "up" {
			e.focus = zoneTabs
			return true
		}
		if e.focus == zonePrimary && ev.Key != "enter" {
			e.focus = zoneSecondary
			return true
		}
		if at := e.roles.current(); e.focus == zonePrimary && ev.Key == "enter" && at >= 0 && at < len(e.roleRows) && e.roleRows[at].header != "" {
			e.roles.setSelected(e.firstRole())
		}
		if e.focus == zoneSecondary && ev.Key == "up" && e.roles.current() <= e.roles.nearest(0) {
			e.focus = zonePrimary
			return true
		}
		return e.roles.key(ev)
	}
	if at := e.roles.current(); e.focus == zoneSecondary && at >= 0 && at < len(e.roleRows) && e.roleRows[at].header != "" {
		switch ev.Key {
		case "left":
			e.setCollapsed(e.roleRows[at].header, true)
			return true
		case "right":
			e.setCollapsed(e.roleRows[at].header, false)
			return true
		}
	}
	if ev.Key == "esc" && e.search.Value() != "" {
		e.search.Clear()
		e.filterRoles()
		e.focus = zonePrimary
		return true
	}
	return e.search.HandleKey(ev)
}

func (e *editor) draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	e.drawTitle(c, w)
	e.drawTabs(c, w, focused && e.focus == zoneTabs)
	statusH := e.statusHeight(h)
	content := draw.Rect{Y: 2, W: w, H: h - 4 - statusH}
	if h < crampedBelow {
		content.H = h - 3
	}
	switch e.tab {
	case tabStripes:
		e.drawStripes(c.Sub(content), focused)
	case tabRoles:
		e.drawRoles(c.Sub(content), focused)
	default:
		e.details.draw(c.Sub(content), focused && e.focus == zonePrimary)
	}
	e.drawStatus(c, content.Bottom(), statusH)
	e.bottom.Draw(c.Sub(draw.Rect{X: 1, Y: h - 1, W: w - 2, H: 1}), focused && e.focus == zoneBottom)
}

func (e *editor) drawTitle(c draw.Canvas, w int) {
	title := c.StyleOn(theme.DialogTitle, theme.Dialog)
	muted := c.StyleOn(theme.TextMuted, theme.Dialog)
	state := "saved"
	if e.dirty {
		state = "unsaved"
	}
	right := w - 1
	if w > len(state)+12 {
		st := muted
		if e.dirty {
			st.FG = c.Style(theme.TabModified).FG
		}
		c.TextRight(right, 0, state, st)
		right -= len(state) + 2
	}
	used := c.TextTruncated(1, 0, right-1, e.def.Name, title)
	c.TextTruncated(2+used, 0, right-2-used, strings.ToLower(e.appearance())+", from "+e.baseName(), muted)
}

func (e *editor) drawTabs(c draw.Canvas, w int, focused bool) {
	x := 1
	for i, name := range tabTitles {
		st := c.StyleOn(theme.TextMuted, theme.Dialog)
		switch {
		case i == e.tab && focused:
			st = c.Style(theme.ButtonFocused)
		case i == e.tab:
			st = c.Style(theme.Button).With(draw.Bold)
		}
		label := " " + name + " "
		index := i
		c.OnMouse(draw.Rect{X: x, Y: 1, W: draw.TextWidth(label), H: 1}, func(ev draw.MouseEvent) {
			if ev.Action == draw.MousePress && ev.Button == draw.ButtonLeft {
				e.focus = zoneTabs
				e.switchTab(index - e.tab)
			}
		})
		x += c.TextMax(x, 1, w-x-1, label, st) + 1
	}
}

const crampedBelow = 8

func (e *editor) statusHeight(paneHeight int) int {
	if paneHeight < crampedBelow {
		return 0
	}
	return min(len(e.statusLines()), draw.Clamp(paneHeight-12, 1, 4))
}

func (e *editor) drawStatus(c draw.Canvas, top, rows int) {
	status := e.statusLines()
	for i := 0; i < rows && i < len(status); i++ {
		line := status[i]
		if i == rows-1 && len(status) > rows {
			line.text = fmt.Sprintf("%s, and %d more", line.text, len(status)-rows)
		}
		st := c.StyleOn(theme.Text, theme.Dialog)
		st.FG = c.Style(line.role).FG
		c.TextTruncated(1, top+i, c.Width()-2, line.text, st)
	}
}

func floorTenth(v float64) float64 { return math.Floor(v*10) / 10 }

type statusLine struct {
	text string
	role theme.Role
}

func (e *editor) statusLines() []statusLine {
	if e.problem != "" {
		return []statusLine{{e.problem, theme.GutterError}}
	}
	if e.resolved == nil {
		return nil
	}
	ic := e.s.h.Icons()
	var lines []statusLine
	if ratio, ok := minBodyContrast(e.resolved); ok {
		want := e.resolved.MinContrast(theme.TierBody)
		glyph, role := ic.Glyph(icons.Check), theme.GutterInfo
		if ratio < want {
			glyph, role = ic.Glyph(icons.Warning), theme.GutterWarning
		}
		lines = append(lines, statusLine{fmt.Sprintf("%s Body text contrast %.1f:1 (needs %.1f)", glyph, floorTenth(ratio), want), role})
	}
	lines = append(lines, e.overrideWarnings(ic)...)
	for _, issue := range e.resolved.ContrastIssues() {
		lines = append(lines, statusLine{
			fmt.Sprintf("%s %s on %s is %.1f:1, needs %.1f", ic.Glyph(icons.Warning), issue.Pairing.Role, issue.Pairing.On, floorTenth(issue.Ratio), issue.Want),
			theme.GutterWarning,
		})
	}
	return lines
}

func roleTier(r theme.Role) theme.Tier {
	tier, found := theme.TierBody, false
	for _, p := range theme.Pairings() {
		if p.Role != r || p.Underline {
			continue
		}
		if !found || p.Tier < tier {
			tier, found = p.Tier, true
		}
	}
	return tier
}

func pairedOnItself(r theme.Role) bool {
	for _, p := range theme.Pairings() {
		if p.Role == r && p.On == r && !p.Underline {
			return true
		}
	}
	return false
}

func (e *editor) overrideWarnings(ic icons.Set) []statusLine {
	var lines []statusLine
	for _, r := range theme.Roles() {
		o, overridden := e.def.Roles[r.String()]
		if !overridden || strings.TrimSpace(o.BG) == "" || pairedOnItself(r) {
			continue
		}
		st := e.resolved.Style(r)
		fg := st.FG
		if !fg.IsSet() {
			fg = e.resolved.Style(theme.Text).FG
		}
		if !st.BG.IsSet() || !fg.IsSet() {
			continue
		}
		want := e.resolved.MinContrast(roleTier(r))
		if ratio := theme.Contrast(fg, st.BG); ratio < want {
			lines = append(lines, statusLine{
				fmt.Sprintf("%s %s on its own bg is %.1f:1, needs %.1f", ic.Glyph(icons.Warning), r, floorTenth(ratio), want),
				theme.GutterWarning,
			})
		}
	}
	return lines
}

func (e *editor) drawStripes(c draw.Canvas, focused bool) {
	w, h := c.Size()
	stripes := e.stripeList()
	gap := 1
	if h < len(stripes)+2 {
		gap = 0
	}
	listH := draw.Clamp(len(stripes), 1, h-1-gap)
	e.stripes.draw(c.Sub(draw.Rect{W: w, H: listH}), func(c draw.Canvas, y, index int, selected bool) {
		st := c.StyleOn(theme.Text, theme.Dialog)
		if selected {
			st = c.Style(theme.PickerItemSelected)
			if !(focused && e.focus == zonePrimary) {
				st = c.Style(theme.PickerItem).With(draw.Bold)
			}
			c.Fill(draw.Rect{Y: y, W: c.Width(), H: 1}, st)
		}
		c.Text(1, y, fmt.Sprintf("%2d", index+1), st)
		if colour, err := theme.Hex(stripes[index]); err == nil {
			c.Fill(draw.Rect{X: 5, Y: y, W: 8, H: 1}, draw.Style{BG: draw.FromThemeColor(colour)})
		}
		c.TextTruncated(15, y, c.Width()-16, strings.ToUpper(stripes[index]), st)
	})
	e.stripeActions.Draw(c.Sub(draw.Rect{X: 1, Y: listH + gap, W: w - 2, H: 1}), focused && e.focus == zoneSecondary)
}

func roleSample(th *theme.Theme, r theme.Role) draw.Style {
	st := draw.FromTheme(th.Style(r))
	if !st.FG.Set {
		st.FG = draw.FromThemeColor(th.Style(theme.Text).FG)
	}
	if !st.BG.Set {
		st.BG = draw.FromThemeColor(th.Style(theme.EditorBG).BG)
	}
	return st
}

func (e *editor) drawRoles(c draw.Canvas, focused bool) {
	w, h := c.Size()
	e.search.Prefix = " " + c.Icons().Padded(icons.Search)
	field := draw.Rect{X: 1, W: w - 2, H: 1}
	e.search.Draw(c.Sub(field), focused && e.focus == zonePrimary)
	c.OnMouse(field, func(ev draw.MouseEvent) {
		if ev.Action == draw.MousePress && ev.Button == draw.ButtonLeft {
			e.focus = zonePrimary
			e.search.SetCursor(len(e.search.Value()))
		}
	})
	list := c.Sub(draw.Rect{Y: 1, W: w, H: h - 1})
	if len(e.roleRows) == 0 {
		list.TextTruncated(1, 0, w-2, "No role matches the filter", c.StyleOn(theme.TextMuted, theme.Dialog))
		return
	}
	e.roles.draw(list, func(c draw.Canvas, y, index int, selected bool) {
		row := e.roleRows[index]
		if row.header != "" {
			st := c.StyleOn(theme.TextMuted, theme.Dialog).With(draw.Bold)
			if selected && focused && e.focus == zoneSecondary {
				st = c.Style(theme.PickerItemSelected)
				c.Fill(draw.Rect{Y: y, W: c.Width(), H: 1}, st)
			}
			chevron := icons.ChevronDown
			if e.collapsed[row.header] && e.search.Value() == "" {
				chevron = icons.ChevronRight
			}
			roles, overridden := e.groupCount(row.header)
			label := fmt.Sprintf("%s %s (%d)", c.Icon(chevron), row.header, roles)
			if overridden > 0 {
				label = fmt.Sprintf("%s %s (%d, %d overridden)", c.Icon(chevron), row.header, roles, overridden)
			}
			c.TextTruncated(1, y, c.Width()-2, label, st)
			return
		}
		st := c.StyleOn(theme.Text, theme.Dialog)
		if selected {
			st = c.Style(theme.PickerItemSelected)
			if !(focused && e.focus == zoneSecondary) {
				st = c.Style(theme.PickerItem).With(draw.Bold)
			}
			c.Fill(draw.Rect{Y: y, W: c.Width(), H: 1}, st)
		}
		if e.resolved != nil {
			c.Text(1, y, " Aa ", roleSample(e.resolved, row.role))
		}
		right := c.Width() - 1
		if _, overridden := e.def.Roles[row.role.String()]; overridden {
			mark := st
			if !selected {
				mark.FG = c.Style(theme.TabModified).FG
			}
			c.Text(right-1, y, c.Icon(icons.Dirty), mark)
			right -= 2
		}
		c.TextTruncated(6, y, right-6, row.role.String(), st)
	})
}
