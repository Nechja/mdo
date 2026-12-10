package settingsui

import (
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
	"mdoffice/internal/ui/widget"
)

type geometry struct {
	search, cats, list, detail, actions, footer draw.Rect
	divider                                     int
	rule                                        int
	icons                                       bool
}

type rowHit struct {
	valueX, valueW int
	reserved       int
}

const (
	roomyHeight    = 18
	roomyWidth     = 72
	narrowCatWidth = 18
	wideCatWidth   = 22
	maxTextBox     = 30
	minTextBox     = 8
)

func computeGeometry(w, h int) geometry {
	g := geometry{rule: -1}
	top := 1
	bottom := h - 3
	if h >= roomyHeight {
		top = 2
		bottom = h - 4
		g.rule = bottom - 1
	}
	listBottom := bottom
	if g.rule >= 0 {
		listBottom = g.rule
	}
	catW := narrowCatWidth
	if w >= roomyWidth {
		catW, g.icons = wideCatWidth, true
	}
	catW = min(catW, w/2)
	listH := max(0, listBottom-top)
	g.search = draw.Rect{W: w, H: 1}
	g.cats = draw.Rect{Y: top, W: catW, H: listH}
	g.divider = catW
	g.list = draw.Rect{X: catW + 1, Y: top, W: max(0, w-catW-1), H: listH}
	g.detail = draw.Rect{Y: bottom, W: w, H: h - 2 - bottom}
	g.actions = draw.Rect{Y: h - 2, W: w, H: 1}
	g.footer = draw.Rect{Y: h - 1, W: w, H: 1}
	return g
}

type palette struct {
	base, muted, selected, passive, accent, input, placeholder draw.Style
}

func recolor(c draw.Canvas, role theme.Role, on draw.Style) draw.Style {
	st := on.Without(draw.Bold)
	if fg := c.Style(role).FG; fg.Set {
		st.FG = fg
	}
	return st
}

func newPalette(c draw.Canvas) palette {
	base := c.StyleOn(theme.PickerItem, theme.Dialog)
	return palette{
		base:        base,
		muted:       recolor(c, theme.TextMuted, base),
		selected:    c.Style(theme.PickerItemSelected).Over(base),
		passive:     c.Style(theme.Selection).Over(base),
		accent:      c.Style(theme.PickerMatch).Over(base),
		input:       c.Style(theme.Input).Over(base),
		placeholder: c.Style(theme.InputPlaceholder).Over(c.Style(theme.Input).Over(base)),
	}
}

func (d *dialog) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w < 20 || h < 5 {
		return
	}
	d.syncButtons()
	p := newPalette(c)
	c.Fill(c.Bounds(), p.base)
	d.geo = computeGeometry(w, h)
	g := d.geo
	d.drawSearch(c.Sub(g.search), focused)
	d.drawCategories(c.Sub(g.cats), p, focused)
	divider := recolor(c, theme.DialogBorder, p.base)
	for y := g.cats.Y; y < g.cats.Bottom(); y++ {
		c.Set(g.divider, y, c.Icon(icons.Splitter), 1, divider)
	}
	if g.rule >= 0 {
		c.FillWith(draw.Rect{Y: g.rule, W: w, H: 1}, ruleGlyph(c), divider)
	}
	d.drawList(c.Sub(g.list), p, focused)
	d.drawDetail(c.Sub(g.detail), p)
	d.drawActions(c.Sub(g.actions), p, focused)
	d.drawFooter(c.Sub(g.footer), p, focused)
	d.drawModal(c, p, focused)
}

func focusMark(c draw.Canvas, x int, st draw.Style) {
	if c.Monochrome() {
		c.Text(x, 0, c.Icon(icons.Stripe), st)
	}
}

func ruleGlyph(c draw.Canvas) string {
	if c.Icons().Kind() == icons.KindASCII {
		return "-"
	}
	return "─"
}

func (d *dialog) press(z zone, fn func(e draw.MouseEvent)) draw.MouseHandler {
	return func(e draw.MouseEvent) {
		if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
			d.leaveModes()
			d.zone = z
		}
		if fn != nil {
			fn(e)
		}
	}
}

func (d *dialog) drawSearch(c draw.Canvas, focused bool) {
	d.search.Prefix = " " + c.Icon(icons.Search) + " "
	d.search.Draw(c, focused && d.zone == zoneSearch && d.mode == modeBrowse)
}

func (d *dialog) drawCategories(c draw.Canvas, p palette, focused bool) {
	w, h := c.Size()
	if h <= 0 {
		return
	}
	offset := 0
	if d.page >= h {
		offset = d.page - h + 1
	}
	for y := 0; y < h && offset+y < len(d.pages); y++ {
		i := offset + y
		st := p.base
		if i == d.page && !d.searching() {
			st = p.passive
			if focused && d.zone == zoneCategories {
				st = p.selected
			}
			c.Fill(draw.Rect{Y: y, W: w, H: 1}, st)
			if st == p.selected {
				focusMark(c.Sub(draw.Rect{Y: y, W: w, H: 1}), 0, st)
			}
		}
		x := 1
		if d.geo.icons {
			c.TextMax(x, y, 2, c.Icon(d.pages[i].icon), recolorOn(c, st, p))
			x += 3
		}
		c.TextTruncated(x, y, w-x-1, d.pages[i].title, st)
	}
	c.OnMouse(c.Bounds(), d.press(zoneCategories, func(e draw.MouseEvent) {
		switch e.Action {
		case draw.MousePress:
			if i := offset + e.Y; e.Button == draw.ButtonLeft && i < len(d.pages) {
				d.setPage(i)
			}
		case draw.MouseWheel:
			d.setPage(min(len(d.pages)-1, max(0, d.page+e.WheelY)))
		}
	}))
}

func recolorOn(c draw.Canvas, st draw.Style, p palette) draw.Style {
	if st == p.base {
		return p.muted
	}
	return st
}

func (d *dialog) clampOffset(h int) {
	if d.reveal && d.selected >= 0 {
		if d.selected < d.offset {
			d.offset = d.selected
			if d.offset > 0 && d.rows[d.offset-1].kind == rowHeader {
				d.offset--
			}
		}
		if d.selected >= d.offset+h {
			d.offset = d.selected - h + 1
		}
	}
	d.reveal = false
	d.offset = max(0, min(d.offset, len(d.rows)-h))
}

func (d *dialog) drawList(c draw.Canvas, p palette, focused bool) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	if d.listH != h {
		d.listH, d.reveal = h, true
	}
	if len(d.rows) == 0 {
		c.TextTruncated(2, 0, w-3, "Nothing matches “"+d.search.Value()+"”", p.muted)
		return
	}
	d.clampOffset(h)
	bar := draw.Scrollbar{Total: len(d.rows), Visible: h, Offset: d.offset}
	rowW := w
	if bar.Needed() && w > 1 {
		rowW = w - 1
	}
	d.hits = make([]rowHit, h)
	for y := 0; y < h && d.offset+y < len(d.rows); y++ {
		d.hits[y] = d.drawRow(c.Sub(draw.Rect{Y: y, W: rowW, H: 1}), p, d.offset+y, focused)
	}
	c.OnMouse(draw.Rect{W: rowW, H: h}, d.listMouse)
	if rowW < w {
		bar.Draw(c, draw.Rect{X: rowW, W: 1, H: h}, func(offset int) { d.offset = offset })
	}
}

func (d *dialog) listMouse(e draw.MouseEvent) {
	switch e.Action {
	case draw.MouseWheel:
		d.offset = max(0, min(d.offset+3*e.WheelY, len(d.rows)-d.listH))
	case draw.MousePress:
		if e.Button != draw.ButtonLeft {
			return
		}
		d.leaveModes()
		index := d.offset + e.Y
		if index >= len(d.rows) || !d.rows[index].selectable() {
			return
		}
		d.zone = zoneList
		d.selected = index
		d.syncButtons()
		d.clickRow(d.rows[index], d.hits[e.Y], e)
	}
}

func (d *dialog) clickRow(r *row, hit rowHit, e draw.MouseEvent) {
	onValue := hit.valueW > 0 && e.X >= hit.valueX && e.X < hit.valueX+hit.valueW
	switch {
	case r.kind == rowKey:
		if e.Clicks >= 2 {
			d.startCapture(false)
		}
	case r.kind == rowButton:
		if onValue {
			d.activate(r)
		}
	case r.kind == rowField && r.field.kind == fieldInt && onValue:
		switch {
		case e.X == hit.valueX:
			d.adjust(r, -1)
		case e.X == hit.valueX+hit.valueW-1:
			d.adjust(r, 1)
		default:
			d.startEdit(r.field)
		}
	case onValue || e.Clicks >= 2:
		d.activate(r)
	}
}

func (d *dialog) checkbox(c draw.Canvas, on bool) (open, mark, shut string) {
	shut = "]"
	if c.Icons().Kind() == icons.KindNerd {
		shut = " ]"
	}
	if on {
		return "[", c.Icon(icons.Check), shut
	}
	return "[", " ", shut
}

func (d *dialog) drawCheckbox(c draw.Canvas, right int, on bool, st, accent draw.Style) rowHit {
	open, mark, shut := d.checkbox(c, on)
	width := draw.TextWidth(open + mark + shut)
	x := right - width
	x += c.Text(x, 0, open, st)
	x += c.Text(x, 0, mark, accent.With(draw.Bold))
	c.Text(x, 0, shut, st)
	return rowHit{valueX: right - width, valueW: width}
}

func (d *dialog) drawRow(c draw.Canvas, p palette, index int, focused bool) rowHit {
	r, w := d.rows[index], c.Width()
	if r.kind == rowHeader {
		c.TextTruncated(1, 0, w-2, r.label, p.muted.With(draw.Bold))
		return rowHit{}
	}
	st, muted, accent := p.base, p.muted, p.accent
	selected := index == d.selected
	active := selected && focused && (d.zone == zoneList || d.zone == zoneActions || d.mode != modeBrowse)
	if selected && d.contextRow() != nil {
		st = p.passive
		if active {
			st = p.selected
		}
		muted, accent = st, c.Style(theme.PickerMatch).Over(st)
		c.Fill(c.Bounds(), st)
		if active {
			focusMark(c, 1, st)
		}
	}
	right := w - 1
	var hit rowHit
	switch r.kind {
	case rowField:
		if !d.fieldIsDefault(r.field) {
			c.Text(0, 0, c.Icon(icons.Dirty), accent)
		}
		hit = d.drawFieldValue(c, p, r.field, right, st, muted, accent, selected && d.mode == modeEdit)
		if r.field.restart {
			hit.reserved = d.drawRemark(c, r, hit, restartRemark, muted)
		}
	case rowKey:
		hit = d.drawKeys(c, r, right, st, muted, accent, selected)
	case rowPlugin:
		hit = d.drawPlugin(c, r, right, st, muted, accent)
	case rowButton:
		return d.drawButton(c, r, st, active)
	case rowInfo:
		text := r.text()
		tw := min(draw.TextWidth(text), max(0, w-draw.TextWidth(r.label)-6))
		c.TextTruncated(right-tw, 0, tw, text, muted)
		hit = rowHit{valueX: right - tw}
	}
	labelStyle := st
	if r.kind == rowInfo && r.run == nil {
		labelStyle = muted
	}
	c.TextTruncated(2, 0, hit.valueX-hit.reserved-4, r.label, labelStyle)
	return hit
}

func (d *dialog) drawButton(c draw.Canvas, r *row, st draw.Style, active bool) rowHit {
	chip := c.Style(theme.Button)
	switch {
	case r.enabled != nil && !r.enabled():
		chip = recolor(c, theme.MenuItemDisabled, st)
	case active:
		chip = c.Style(theme.ButtonFocused)
	}
	text := " " + r.label + " "
	width := min(draw.TextWidth(text), c.Width()-3)
	c.Fill(draw.Rect{X: 2, W: width, H: 1}, chip)
	c.TextTruncated(2, 0, width, text, chip)
	return rowHit{valueX: 2, valueW: width}
}

func (d *dialog) drawFieldValue(c draw.Canvas, p palette, f *field, right int, st, muted, accent draw.Style, editing bool) rowHit {
	value := d.fieldValue(f)
	options := d.optionsFor(f)
	room := right - 2 - min(draw.TextWidth(f.label), (right-2)/2) - 2
	switch {
	case f.kind == fieldBool:
		return d.drawCheckbox(c, right, value.(bool), st, accent)
	case f.kind == fieldInt && !editing:
		text := c.Icon(icons.ScrollLeft) + " " + f.format(value) + " " + c.Icon(icons.ScrollRight)
		width := draw.TextWidth(text)
		c.Text(right-width, 0, text, st)
		c.Text(right-width, 0, c.Icon(icons.ScrollLeft), muted)
		c.Text(right-1, 0, c.Icon(icons.ScrollRight), muted)
		return rowHit{valueX: right - width, valueW: width}
	case f.kind == fieldString && len(options) > 0:
		chevron := " " + c.Icon(icons.ChevronDown)
		label := f.optionLabel(value.(string), options)
		if f.key == themeKey && d.sessionTheme() {
			label += " " + sessionThemeRemark
		}
		label = draw.Truncate(label, max(4, room-draw.TextWidth(chevron)), c.Icon(icons.Ellipsis))
		width := draw.TextWidth(label + chevron)
		c.Text(right-width, 0, label, st)
		c.Text(right-draw.TextWidth(chevron), 0, chevron, muted)
		return rowHit{valueX: right - width, valueW: width}
	}
	width := max(minTextBox, min(maxTextBox, room))
	if f.kind == fieldInt {
		width = minTextBox
	}
	box := draw.Rect{X: right - width, W: width, H: 1}
	hit := rowHit{valueX: box.X, valueW: width}
	if editing {
		return hit
	}
	c.Fill(box, p.input)
	text := f.format(value)
	switch {
	case text == "":
		c.TextTruncated(box.X+1, 0, width-2, "not set", p.placeholder)
	case f.secret:
		c.TextTruncated(box.X+1, 0, width-2, strings.Repeat("*", min(12, draw.TextWidth(text))), p.input)
	default:
		c.TextTruncated(box.X+1, 0, width-2, text, p.input)
	}
	return hit
}

func (d *dialog) drawKeys(c draw.Canvas, r *row, right int, st, muted, accent draw.Style, selected bool) rowHit {
	text, style := d.markedKeys(d.h.AllCommandKeys(r.command.ID)), recolor(c, theme.MenuShortcut, st)
	switch {
	case selected && d.mode == modeCapture && d.captureFirst != "":
		text, style = keys.Display(d.captureFirst)+" "+c.Icon(icons.Ellipsis), accent
	case selected && d.mode == modeCapture:
		text, style = "press a key"+c.Icon(icons.Ellipsis), accent
	case selected && d.mode == modeConflict:
		text, style = keys.Display(d.pending.key)+"?", accent
	case text == "":
		text, style = "unbound", muted
	case selected:
		style = st
	}
	if _, overridden := d.h.Settings().Keybindings[r.command.ID]; overridden {
		c.Text(0, 0, c.Icon(icons.Dirty), accent)
	}
	width := min(draw.TextWidth(text), max(6, (right-2)*2/3))
	c.TextTruncated(right-width, 0, width, text, style)
	return rowHit{valueX: right - width, valueW: width}
}

func (d *dialog) pluginRemark(r *row) string {
	wanted := d.pluginWanted(r.status)
	switch {
	case pluginLocked(r.status.Manifest.ID):
		return "required"
	case r.status.Failed:
		return "crashed"
	case wanted != r.status.Active:
		return "restart to apply"
	}
	return ""
}

func (d *dialog) drawPlugin(c draw.Canvas, r *row, right int, st, muted, accent draw.Style) rowHit {
	hit := d.drawCheckbox(c, right, d.pluginWanted(r.status), st, accent)
	if _, overridden := d.h.Settings().Plugins[r.status.Manifest.ID]; overridden && d.pluginWanted(r.status) == r.status.Manifest.DisabledByDefault {
		c.Text(0, 0, c.Icon(icons.Dirty), accent)
	}
	extra := d.drawRemark(c, r, hit, d.pluginRemark(r), muted)
	return rowHit{valueX: hit.valueX - extra, valueW: hit.valueW + extra}
}

const restartRemark = "applies on restart"

func (d *dialog) drawRemark(c draw.Canvas, r *row, hit rowHit, remark string, muted draw.Style) int {
	width := draw.TextWidth(remark)
	if remark == "" || hit.valueX-width-2 < 2+min(draw.TextWidth(r.label), 12)+2 {
		return 0
	}
	c.Text(hit.valueX-width-1, 0, remark, muted)
	return width + 1
}

func (d *dialog) detailText(c draw.Canvas, p palette) (string, draw.Style) {
	warn := recolor(c, theme.GutterWarning, p.base)
	bad := recolor(c, theme.GutterError, p.base)
	good := recolor(c, theme.GutterInfo, p.base)
	r := d.contextRow()
	if r != nil {
		if n, ok := d.notes[r.id()]; ok && d.mode != modeConflict {
			return n.text, map[noteLevel]draw.Style{noteWarn: warn, noteError: bad, noteGood: good}[n.level]
		}
	}
	switch d.mode {
	case modeCapture:
		if d.captureFirst != "" {
			return keys.Display(d.captureFirst) + ": press second key or Enter to finish", p.accent
		}
		verb := "Press the new key for "
		if d.addBinding {
			verb = "Press another key for "
		}
		return verb + r.label + " (Esc cancels)", p.accent
	case modeConflict:
		holder := d.commandTitle(d.pending.holders[0])
		return keys.Display(d.pending.key) + " already runs " + holder + ". It can take your old key in exchange.", warn
	case modeEdit:
		switch {
		case d.editProblem != "":
			return d.editProblem, bad
		case len(d.candidates) > 0:
			return strings.Join(d.candidates, "  "), p.muted
		case r.field != nil && r.field.option.Preview != nil:
			text, valid := r.field.option.Preview(d.editor.Value())
			return text, map[bool]draw.Style{true: good, false: bad}[valid]
		}
		return r.help, p.muted
	}
	switch {
	case d.unsaved != "":
		return d.unsaved, bad
	case d.zone == zoneSearch && r == nil:
		return "Search every page by name, shortcut or setting key.", p.muted
	case r == nil:
		return "Changes apply at once and are saved.", p.muted
	case r.kind == rowField && r.field.key == themeKey && d.sessionTheme():
		return "F8 changed the theme for this session only. Press Enter to keep it.", p.accent
	case (r.kind == rowButton || r.kind == rowInfo) && r.enabled != nil && !r.enabled():
		return r.unavailable, p.muted
	case r.kind == rowPlugin && d.pluginRemark(r) != "required":
		return r.help + ". Changes apply after a restart.", p.muted
	}
	return r.help, p.muted
}

func (d *dialog) hints() []string {
	const areas, leave = "Tab areas", "Esc close"
	r := d.selectedRow()
	switch d.mode {
	case modeCapture:
		if d.captureFirst != "" {
			return []string{"Enter finish", "Esc cancel"}
		}
		return []string{"Esc cancel"}
	case modeConflict:
		return []string{"S swap", "K keep both", "C cancel"}
	case modeEdit:
		if r != nil && r.kind == rowField && r.field.path && r.field.key != "vault.root" {
			return []string{"Enter save", "Tab complete", "Esc cancel"}
		}
		return []string{"Enter save", "Esc cancel"}
	case modeDropdown:
		return []string{"Up/Down choose", "Enter select", "Esc cancel"}
	}
	switch d.zone {
	case zoneSearch:
		if d.searching() {
			return []string{"Down results", "Esc clear", areas}
		}
		return []string{"Type to search", areas, leave}
	case zoneCategories:
		return []string{"Up/Down page", "Enter open", areas, leave}
	case zoneActions, zoneFooter:
		return []string{"Left/Right button", "Enter press", areas, leave}
	}
	if r == nil {
		return []string{areas, leave}
	}
	const reset = "Ctrl+R reset"
	switch r.kind {
	case rowKey:
		return []string{"Enter rebind", "+ add", "Del remove", reset, leave}
	case rowPlugin:
		return []string{"Space toggle", reset, areas, leave}
	case rowButton:
		return []string{"Enter run", areas, leave}
	case rowInfo:
		if r.run != nil {
			return []string{"Enter run", areas, leave}
		}
	case rowField:
		switch {
		case r.field.kind == fieldBool:
			return []string{"Space toggle", reset, areas, leave}
		case r.field.kind == fieldInt:
			return []string{"Left/Right adjust", "Enter type", reset, leave}
		case len(d.optionsFor(r.field)) > 0:
			return []string{"Left/Right cycle", "Enter choose", reset, leave}
		}
		return []string{"Enter edit", reset, areas, leave}
	}
	return []string{areas, leave}
}

func fitHints(parts []string, separator string, width int) string {
	for n := len(parts); n > 0; n-- {
		if text := strings.Join(parts[:n], separator); draw.TextWidth(text) <= width {
			return text
		}
	}
	return ""
}

func (d *dialog) drawDetail(c draw.Canvas, p palette) {
	text, st := d.detailText(c, p)
	lines := widget.WrapText(text, c.Width()-2)
	for y, line := range lines {
		if y == c.Height()-1 && y < len(lines)-1 {
			c.TextTruncated(1, y, c.Width()-2, strings.Join(lines[y:], " "), st)
			break
		}
		c.Text(1, y, line, st)
	}
}

func (d *dialog) defaultText() string {
	r := d.contextRow()
	if r == nil || d.mode == modeConflict {
		return ""
	}
	switch r.kind {
	case rowField:
		f := r.field
		if d.fieldIsDefault(f) {
			return ""
		}
		value := f.defaultValue()
		if f.key == themeKey {
			value = theme.DefaultID
		}
		if text, ok := value.(string); ok && len(d.optionsFor(f)) > 0 {
			return "Default: " + f.optionLabel(text, d.optionsFor(f))
		}
		if text := f.format(value); text != "" {
			return "Default: " + text
		}
		return "Default: not set"
	case rowKey:
		if note := d.unsendableNote(r.command.ID); note != "" {
			return note
		}
		if _, overridden := d.h.Settings().Keybindings[r.command.ID]; !overridden {
			return ""
		}
		if text := displayKeys(normalizeAll(r.command.Keys)); text != "" {
			return "Default: " + text
		}
		return "Default: unbound"
	}
	return ""
}

func (d *dialog) drawActions(c draw.Canvas, p palette, focused bool) {
	w := c.Width()
	buttonsW := min(d.actions.Width(), w-2)
	if len(d.actions.Items) > 0 {
		d.actions.Draw(c.Sub(draw.Rect{X: 1, W: buttonsW, H: 1}), focused && d.zone == zoneActions)
		buttonsW += 2
	}
	c.TextTruncated(1+buttonsW, 0, w-buttonsW-2, d.defaultText(), p.muted)
}

func (d *dialog) drawFooter(c draw.Canvas, p palette, focused bool) {
	w := c.Width()
	buttonsW := min(d.footer.Width(), w-2)
	d.footer.Draw(c.Sub(draw.Rect{X: w - 1 - buttonsW, W: buttonsW, H: 1}), focused && d.zone == zoneFooter && d.mode == modeBrowse)
	separator := " " + c.Icon(icons.MiddleDot) + " "
	c.Text(1, 0, fitHints(d.hints(), separator, w-buttonsW-4), p.muted)
}

func (d *dialog) selectedScreenRow() (y int, ok bool) {
	y = d.selected - d.offset
	return d.geo.list.Y + y, y >= 0 && y < d.geo.list.H
}

func (d *dialog) drawModal(c draw.Canvas, p palette, focused bool) {
	switch d.mode {
	case modeCapture:
		c.OnMouse(c.Bounds(), func(e draw.MouseEvent) {
			if e.Action == draw.MousePress {
				d.mode = modeBrowse
			}
		})
	case modeConflict:
		c.BlockMouse(c.Bounds())
		d.drawActions(c.Sub(d.geo.actions), p, focused)
	case modeEdit:
		d.drawEditor(c, focused)
	case modeDropdown:
		d.drawDropdown(c, focused)
	}
}

func (d *dialog) drawEditor(c draw.Canvas, focused bool) {
	y, visible := d.selectedScreenRow()
	if !visible {
		d.reveal = true
		return
	}
	hit := d.hits[y-d.geo.list.Y]
	c.OnMouse(c.Bounds(), func(e draw.MouseEvent) {
		if e.Action == draw.MousePress {
			d.commitEdit()
		}
	})
	d.editor.Prefix = " "
	d.editor.Draw(c.Sub(draw.Rect{X: d.geo.list.X + hit.valueX, Y: y, W: hit.valueW, H: 1}), focused)
}

func placeDropdown(rowY, wanted, dialogH int) (y, height int) {
	height = min(wanted, dialogH)
	switch {
	case rowY+1+height <= dialogH:
		return rowY + 1, height
	case rowY-height >= 0:
		return rowY - height, height
	}
	return dialogH - height, height
}

func (d *dialog) dropdownRect() (draw.Rect, bool) {
	rowY, visible := d.selectedScreenRow()
	if !visible {
		return draw.Rect{}, false
	}
	width := 0
	for _, o := range d.drop.options {
		width = max(width, draw.TextWidth(o.Label))
	}
	width = min(width+7, d.geo.list.W)
	y, height := placeDropdown(rowY, len(d.drop.options)+2, d.geo.footer.Bottom())
	r := draw.Rect{X: d.geo.list.Right() - width, Y: y, W: width, H: height}
	return r, height >= 3 && width >= 8
}

func (d *dialog) drawDropdown(c draw.Canvas, focused bool) {
	outer, ok := d.dropdownRect()
	if !ok {
		d.mode = modeBrowse
		return
	}
	r := outer.Inset(1, 1)
	c.OnMouse(c.Bounds(), func(e draw.MouseEvent) {
		if e.Action == draw.MousePress {
			d.mode = modeBrowse
		}
	})
	drop := &d.drop
	if drop.selected < drop.offset {
		drop.offset = drop.selected
	}
	if drop.selected >= drop.offset+r.H {
		drop.offset = drop.selected - r.H + 1
	}
	drop.offset = max(0, min(drop.offset, len(drop.options)-r.H))
	item := c.Style(theme.MenuItem)
	chosen := c.Style(theme.MenuItemSelected)
	current := ""
	if row := d.selectedRow(); row != nil && row.kind == rowField {
		current, _ = d.fieldValue(row.field).(string)
	}
	c.Shadow(outer, c.Style(theme.DialogShadow))
	c.Fill(outer, item)
	c.Box(outer, recolor(c, theme.DialogBorder, item))
	c.BlockMouse(outer)
	pop := c.Sub(r)
	bar := draw.Scrollbar{Total: len(drop.options), Visible: r.H, Offset: drop.offset}
	textW := r.W
	if bar.Needed() {
		textW--
	}
	for y := 0; y < r.H; y++ {
		o := drop.options[drop.offset+y]
		st := item
		if o.Header {
			pop.TextTruncated(1, y, textW-2, o.Label, recolor(c, theme.MenuShortcut, item).With(draw.Bold))
			continue
		}
		if drop.offset+y == drop.selected {
			st = chosen
			pop.Fill(draw.Rect{Y: y, W: textW, H: 1}, st)
		}
		if o.Value == current {
			pop.Text(1, y, c.Icon(icons.Radio), st)
		}
		pop.TextTruncated(3, y, textW-4, o.Label, st)
	}
	pop.OnMouse(draw.Rect{W: textW, H: r.H}, func(e draw.MouseEvent) {
		switch e.Action {
		case draw.MouseHover:
			if at := min(len(drop.options)-1, drop.offset+e.Y); !drop.options[at].Header {
				drop.selected = at
			}
		case draw.MouseWheel:
			d.settleDrop(max(0, min(len(drop.options)-1, drop.selected+e.WheelY)), max(-1, min(1, e.WheelY)))
		case draw.MousePress:
			d.chooseOption(drop.offset + e.Y)
		}
	})
	if bar.Needed() {
		bar.Draw(pop, draw.Rect{X: textW, W: 1, H: r.H}, func(offset int) {
			drop.offset = offset
			drop.selected = max(offset, min(drop.selected, offset+r.H-1))
		})
	}
}
