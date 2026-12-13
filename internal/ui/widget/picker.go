package widget

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	"mdoffice/internal/core/fuzzy"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
	"mdoffice/internal/ui/keys"
)

type Body interface {
	plugin.Component
	Measure(maxW, maxH int) (w, h int)
}

const (
	pickerWidth            = 72
	pickerWidthWithPreview = 110
	pickerMaxRows          = 14
	pickerChromeRows       = 2
	pickerPreviewMinWidth  = 70
	pickerBusyMinWidth     = 30
	noHighlight            = -1
)

type Picker struct {
	opts  plugin.PickOptions
	close func()

	input *Input
	list  *List
	items []plugin.PickItem

	busy        bool
	closed      bool
	hadItems    bool
	tallestRows int
	highlighted int

	icons     icons.Set
	iconsSeen bool

	previewLines []string
	previewItem  int
}

var (
	_ Body          = (*Picker)(nil)
	_ plugin.Picker = (*Picker)(nil)
	_ plugin.Paster = (*Picker)(nil)
	_ plugin.Copier = (*Picker)(nil)
)

func NewPicker(o plugin.PickOptions, close func()) *Picker {
	p := &Picker{
		opts:        o,
		close:       close,
		input:       NewInput(),
		list:        NewList(),
		items:       o.Items,
		hadItems:    len(o.Items) > 0,
		highlighted: noHighlight,
		previewItem: noHighlight,
	}
	p.input.Placeholder = o.Placeholder
	p.input.SetValue(o.Query)
	p.input.OnChange = p.queryChanged
	p.list.EmptyText = o.EmptyText
	if p.list.EmptyText == "" {
		p.list.EmptyText = "No matches"
	}
	p.list.AcceptOnClick = o.Preview == nil && o.OnHighlight == nil
	p.list.OnSelect = func(int) { p.notifyHighlight() }
	p.list.OnAccept = func(int) { p.accept() }
	p.refresh(true)
	if o.OnQuery != nil {
		o.OnQuery(p.input.Value(), p)
	}
	return p
}

func (p *Picker) Query() string { return p.input.Value() }

func (p *Picker) SetBusy(busy bool) { p.busy = busy }

func (p *Picker) SetItems(items []plugin.PickItem) {
	p.items = items
	p.hadItems = p.hadItems || len(items) > 0
	p.highlighted = noHighlight
	p.refresh(false)
}

func (p *Picker) Close() {
	if p.closed {
		return
	}
	p.closed = true
	if p.close != nil {
		p.close()
	}
}

func (p *Picker) Input() *Input { return p.input }

func (p *Picker) List() *List { return p.list }

func (p *Picker) SetNavKeys(nav NavKeys) { p.list.SetNavKeys(nav) }

type pickActionRow int

func (p *Picker) HighlightedItem() (plugin.PickItem, bool) {
	if index := p.highlightedIndex(); index != noHighlight {
		return p.items[index], true
	}
	return plugin.PickItem{}, false
}

func (p *Picker) highlightedIndex() int {
	if row, ok := p.list.SelectedRow(); ok {
		if index, item := row.Data.(int); item {
			return index
		}
	}
	return noHighlight
}

func (p *Picker) highlightedAction() (plugin.PickAction, bool) {
	if row, ok := p.list.SelectedRow(); ok {
		if index, action := row.Data.(pickActionRow); action {
			return p.opts.Actions[index], true
		}
	}
	return plugin.PickAction{}, false
}

func (p *Picker) actionRows(query string) []Row {
	var rows []Row
	for i, action := range p.opts.Actions {
		if action.Key != "" {
			continue
		}
		var positions []int
		if query != "" {
			_, at, matched := fuzzy.Match(query, action.Label)
			if !matched {
				continue
			}
			positions = at
		}
		row := Row{Label: action.Label, Detail: action.Detail, Positions: positions, Data: pickActionRow(i)}
		if action.HasIcon && p.iconsSeen {
			row.Icon = p.icons.Glyph(action.Icon)
		}
		rows = append(rows, row)
	}
	return rows
}

func (p *Picker) queryChanged(query string) {
	p.refresh(true)
	if p.opts.OnQuery != nil {
		p.opts.OnQuery(query, p)
	}
}

func (p *Picker) refresh(selectFirst bool) {
	p.list.SetRows(p.buildRows())
	if selectFirst {
		p.list.SetSelectedAtTop(p.initialRow())
	}
	p.previewItem, p.previewLines = noHighlight, nil
	p.notifyHighlight()
}

func (p *Picker) initialRow() int {
	if p.filtering() {
		return 0
	}
	for i, row := range p.list.Rows() {
		if index, ok := row.Data.(int); ok && !row.Header && p.items[index].Current {
			return i
		}
	}
	return 0
}

func (p *Picker) notifyHighlight() {
	index := p.highlightedIndex()
	if index == p.highlighted {
		return
	}
	p.highlighted = index
	if index != noHighlight && p.opts.OnHighlight != nil {
		p.opts.OnHighlight(p.items[index])
	}
}

func (p *Picker) filtering() bool {
	return !p.opts.Unfiltered && strings.TrimSpace(p.query()) != ""
}

func (p *Picker) query() string {
	if p.opts.Normalize != nil {
		return p.opts.Normalize(p.input.Value())
	}
	return p.input.Value()
}

func (p *Picker) buildRows() []Row {
	if p.filtering() {
		return append(p.rankedRows(p.query()), p.actionRows(strings.TrimSpace(p.query()))...)
	}
	return append(p.sectionedRows(), p.actionRows("")...)
}

func filterTextOf(item plugin.PickItem) string {
	if item.FilterText != "" {
		return item.FilterText
	}
	return item.Label
}

func (p *Picker) rankedRows(query string) []Row {
	results := fuzzy.RankFunc(query, len(p.items), func(i int) string { return filterTextOf(p.items[i]) }, 0)
	terms := strings.Fields(fuzzy.Fold(strings.ToLower(query)))
	for i := range results {
		item := p.items[results[i].Index]
		results[i].Score += item.Boost + wordBonus(terms, results[i].Text)
		if exactLabel(query, item.Label) {
			results[i].Score += exactLabelBonus
		}
		if p.opts.Bonus != nil {
			results[i].Score += p.opts.Bonus(query, item)
		}
	}
	slices.SortStableFunc(results, func(a, b fuzzy.Result) int {
		return cmp.Or(b.Score-a.Score, len(p.items[a.Index].Label)-len(p.items[b.Index].Label))
	})
	rows := make([]Row, 0, len(results))
	for _, result := range results {
		item := p.items[result.Index]
		positions := result.Positions
		if item.FilterText != "" && item.FilterText != item.Label {
			_, positions, _ = fuzzy.Match(query, item.Label)
		}
		rows = append(rows, p.rowFor(result.Index, positions))
	}
	return rows
}

func (p *Picker) sectionedRows() []Row {
	var order []string
	groups := map[string][]int{}
	for i, item := range p.items {
		if _, seen := groups[item.Section]; !seen {
			order = append(order, item.Section)
		}
		groups[item.Section] = append(groups[item.Section], i)
	}
	rows := make([]Row, 0, len(p.items)+len(order))
	for _, section := range order {
		if section != "" {
			rows = append(rows, Row{Label: section, Header: true})
		}
		for _, i := range groups[section] {
			rows = append(rows, p.rowFor(i, p.items[i].Positions))
		}
	}
	return rows
}

func (p *Picker) rowFor(index int, positions []int) Row {
	item := p.items[index]
	row := Row{Label: item.Label, Detail: item.Detail, Hint: item.Hint, Positions: positions, Dimmed: item.Dimmed, Data: index}
	if item.HasIcon && p.iconsSeen {
		row.Icon = p.icons.Glyph(item.Icon)
	}
	return row
}

func (p *Picker) adoptIcons(set icons.Set) {
	if p.iconsSeen && p.icons.Kind() == set.Kind() {
		return
	}
	p.icons, p.iconsSeen = set, true
	p.refresh(false)
}

func (p *Picker) Measure(maxW, maxH int) (w, h int) {
	w = pickerWidth
	if p.opts.Preview != nil {
		w = pickerWidthWithPreview
	}
	rows := 1
	if p.opts.Preview != nil && p.hadItems {
		rows = pickerMaxRows
	} else if p.hadItems {
		p.tallestRows = max(p.tallestRows, draw.Clamp(len(p.list.Rows()), 1, pickerMaxRows))
		rows = p.tallestRows
	}
	return max(0, min(maxW, w)), max(0, min(maxH, pickerChromeRows+rows+p.footerRows()))
}

func (p *Picker) footer() []plugin.PickAction {
	var out []plugin.PickAction
	for _, a := range p.opts.Actions {
		if a.Key != "" {
			out = append(out, a)
		}
	}
	return out
}

func (p *Picker) footerRows() int {
	if len(p.footer()) > 0 {
		return 1
	}
	return 0
}

func (p *Picker) runFooter(a plugin.PickAction) {
	if p.closed {
		return
	}
	p.cancel()
	if a.Run != nil {
		a.Run()
	}
}

func (p *Picker) drawFooter(c draw.Canvas, y int, surface draw.Style) {
	x := 1
	muted := mutedOn(c, surface)
	for i, a := range p.footer() {
		if i > 0 {
			x += c.Text(x, y, " · ", muted)
		}
		text := keys.Display(a.Key) + " " + a.Label
		if a.Detail != "" {
			text += " · " + a.Detail
		}
		width := c.TextMax(x, y, max(0, c.Width()-1-x), text, muted)
		run := a
		c.OnMouse(draw.Rect{X: x, Y: y, W: width, H: 1}, func(e draw.MouseEvent) {
			if e.Action == draw.MousePress && e.Button == draw.ButtonLeft {
				p.runFooter(run)
			}
		})
		x += width
	}
}

func (p *Picker) accept() {
	if action, ok := p.highlightedAction(); ok && !p.closed {
		p.cancel()
		if action.Run != nil {
			action.Run()
		}
		return
	}
	item, ok := p.HighlightedItem()
	if !ok || p.closed {
		return
	}
	p.Close()
	if p.opts.OnAccept != nil {
		p.opts.OnAccept(item)
	}
}

func (p *Picker) cancel() {
	if p.closed {
		return
	}
	p.Close()
	if p.opts.OnCancel != nil {
		p.opts.OnCancel()
	}
}

func (p *Picker) HandleKey(e plugin.KeyEvent) bool {
	switch e.Key {
	case "esc":
		p.cancel()
	case "enter":
		p.accept()
	case "tab", "shift+tab":
		p.runKey(e.Key)
	case "up":
		p.list.Move(-1)
	case "down":
		p.list.Move(1)
	case "pgup", "pgdown", "ctrl+home", "ctrl+end":
		p.list.HandleKey(e)
	default:
		if p.runKey(e.Key) {
			return true
		}
		if e.Key != "home" && e.Key != "end" && p.handleListNav(e.Key) {
			return true
		}
		return p.input.HandleKey(e)
	}
	return true
}

func (p *Picker) handleListNav(key string) bool {
	action := p.list.nav.Action(key)
	switch action {
	case NavUp, NavDown, NavPageUp, NavPageDown, NavHome, NavEnd:
		if len(p.list.rows) == 0 {
			return true
		}
		return p.list.handleNavAction(action)
	}
	return false
}

func (p *Picker) runKey(key string) bool {
	for _, a := range p.footer() {
		if a.Key == key {
			p.runFooter(a)
			return true
		}
	}
	for _, k := range p.opts.Keys {
		if k.Key != key || k.Run == nil {
			continue
		}
		item, ok := p.HighlightedItem()
		if !ok || p.closed {
			return false
		}
		if !k.Stay {
			p.Close()
		}
		k.Run(item)
		return true
	}
	return false
}

func (p *Picker) HandlePaste(text string) bool { return p.input.HandlePaste(text) }

func (p *Picker) CopyText(cut bool) (string, bool) { return p.input.CopyText(cut) }

func (p *Picker) HandleMouse(plugin.MouseEvent) bool { return false }

func (p *Picker) Draw(c draw.Canvas, focused bool) {
	w, h := c.Size()
	if w <= 0 || h <= 0 {
		return
	}
	p.adoptIcons(c.Icons())
	surface := c.Style(theme.Dialog)
	c.Fill(c.Bounds(), surface)
	p.drawInputRow(c, focused)
	if h < 2 {
		return
	}
	line := withFG(c, theme.Border, surface)
	c.FillWith(draw.Rect{Y: 1, W: w, H: 1}, c.Icon(icons.BorderHorizontal), line)
	body := draw.Rect{Y: pickerChromeRows, W: w, H: h - pickerChromeRows}
	if p.footerRows() > 0 && body.H > 1 {
		body.H--
		p.drawFooter(c, body.Bottom(), surface)
	}
	if p.opts.Preview == nil || w < pickerPreviewMinWidth {
		p.list.Draw(c.Sub(body), focused)
		return
	}
	listArea, previewArea := body.SplitRight(w * 2 / 5)
	listArea.W--
	c.Set(listArea.Right(), 1, c.Icon(icons.JunctionTop), 1, line)
	c.FillWith(draw.Rect{X: listArea.Right(), Y: body.Y, W: 1, H: body.H}, c.Icon(icons.BorderVertical), line)
	p.list.Draw(c.Sub(listArea), focused)
	p.drawPreview(c.Sub(previewArea), surface)
}

func (p *Picker) drawInputRow(c draw.Canvas, focused bool) {
	w := c.Width()
	p.input.Prefix = " " + c.Icon(icons.Search) + " "
	inputW := w
	if p.busy && w >= pickerBusyMinWidth {
		frame := c.Icons().SpinnerFrame(int(time.Now().UnixMilli() / 80))
		label := frame + " Loading" + c.Icon(icons.Ellipsis) + " "
		inputW = w - draw.TextWidth(label)
		c.Text(inputW, 0, label, mutedOn(c, c.Style(theme.Input)))
	}
	p.input.Draw(c.Sub(draw.Rect{W: inputW, H: 1}), focused)
}

func (p *Picker) drawPreview(c draw.Canvas, surface draw.Style) {
	index := p.highlightedIndex()
	if index != p.previewItem {
		p.previewItem, p.previewLines = index, nil
		if index != noHighlight {
			p.previewLines = p.opts.Preview(p.items[index])
		}
		if p.opts.WrapPreview {
			p.previewLines = wrapEach(p.previewLines, c.Width()-2)
		}
	}
	for y := 0; y < c.Height() && y < len(p.previewLines); y++ {
		c.TextTruncated(1, y, c.Width()-2, p.previewLines[y], surface)
	}
}

func wrapEach(lines []string, width int) []string {
	var out []string
	for _, line := range lines {
		if line == "" {
			out = append(out, line)
			continue
		}
		out = append(out, WrapText(line, max(1, width))...)
	}
	return out
}

func exactLabel(query, label string) bool {
	query = strings.TrimSpace(query)
	if strings.EqualFold(query, label) {
		return true
	}
	_, title, found := strings.Cut(label, ": ")
	return found && strings.EqualFold(query, title)
}

const (
	exactLabelBonus = 1 << 10
	wholeWordBonus  = 32
	wordPrefixBonus = 16
	earlyWordBonus  = 32
	earlyWordDecay  = 8
)

func wordBonus(terms []string, text string) int {
	lower := fuzzy.Fold(strings.ToLower(text))
	split := func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }
	words := strings.FieldsFunc(lower, split)
	titleStart := 0
	if category, _, found := strings.Cut(lower, ": "); found {
		titleStart = len(strings.FieldsFunc(category, split))
	}
	tokens := strings.FieldsFunc(lower, func(r rune) bool { return unicode.IsSpace(r) || r == '/' })
	bonus := 0
	for _, term := range terms {
		best := 0
		for i, w := range words {
			early := 0
			if i >= titleStart {
				early = max(0, earlyWordBonus-earlyWordDecay*(i-titleStart))
			}
			switch {
			case w == term:
				best = max(best, wholeWordBonus+early)
			case len(term) > 1 && strings.HasPrefix(w, term):
				best = max(best, wordPrefixBonus+early/2)
			}
		}
		if strings.ContainsFunc(term, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) && slices.Contains(tokens, term) {
			best = max(best, wholeWordBonus+earlyWordBonus)
		}
		bonus += best
	}
	return bonus
}
