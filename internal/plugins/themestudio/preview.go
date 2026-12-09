package themestudio

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
	textview "mdoffice/internal/ui/editor"
)

type sampleMark struct {
	text string
	role theme.Role
}

type sampleLine struct {
	text    string
	marks   []sampleMark
	current bool
}

var sampleDocument = []sampleLine{
	{text: "# Heading 1"},
	{text: "## Heading 2"},
	{text: "### Heading 3"},
	{text: "#### Heading 4"},
	{text: "##### Heading 5"},
	{text: "###### Heading 6"},
	{text: "Plain text, **bold**, *italic*, `code`, ~~gone~~ and ==marked==.", current: true},
	{text: "[link](https://ex.org) [[Wikilink]] [[Missing note]] #tag", marks: []sampleMark{{"Missing note", theme.MDWikilinkBroken}}},
	{text: "- A list item with a footnote[^1]"},
	{text: "- [ ] An open task"},
	{text: "- [x] A finished task"},
	{text: "1. An ordered item"},
	{text: "> A quote from someone wise."},
	{text: "| Item | Qty |"},
	{text: "|------|----:|"},
	{text: "| Tea  |   2 |"},
	{text: "```go"},
	{text: "total := sum(n, 42) // add them up"},
	{text: "return fmt.Sprint(\"ok\", total)"},
	{text: "```"},
	{text: "Selected text, a find match, the active match.", marks: []sampleMark{
		{"Selected text", theme.Selection}, {"find match", theme.FindMatch}, {"active match", theme.FindMatchActive},
	}},
	{text: "A speling mistake and a grammar are slip.", marks: []sampleMark{
		{"speling", theme.DiagSpelling}, {"are slip", theme.DiagGrammar},
	}},
}

type previewPane struct {
	scroll  int
	total   int
	height  int
	pending *theme.Role
}

func (p *previewPane) reveal(r theme.Role) { p.pending = &r }

var sampleRoleText = map[theme.Role]string{
	theme.MDHeading1: "# Heading 1", theme.MDHeading2: "## Heading 2", theme.MDHeading3: "### Heading 3",
	theme.MDHeading4: "#### Heading 4", theme.MDHeading5: "##### Heading 5", theme.MDHeading6: "###### Heading 6",
	theme.MDHeadingMarker: "# Heading 1",
	theme.CurrentLine:     "Plain text", theme.LineNumberActive: "Plain text", theme.MDBold: "Plain text", theme.MDItalic: "Plain text",
	theme.MDInlineCode: "Plain text", theme.MDStrikethrough: "Plain text", theme.MDHighlight: "Plain text", theme.MDSyntaxMarker: "Plain text",
	theme.MDLinkText: "[link]", theme.MDLinkURL: "[link]", theme.MDWikilink: "[link]", theme.MDWikilinkBroken: "[link]", theme.MDTag: "[link]",
	theme.MDListMarker: "- A list item", theme.MDFootnote: "- A list item",
	theme.MDTaskUnchecked: "- [ ]", theme.MDTaskChecked: "- [x]", theme.MDTaskCheckedText: "- [x]",
	theme.MDOrderedMarker: "1. An ordered", theme.MDBlockquote: "> A quote", theme.MDBlockquoteMarker: "> A quote",
	theme.MDTableHeader: "| Item", theme.MDTablePipe: "| Item", theme.MDTableDelimiter: "|---",
	theme.MDCodeFence: "```go", theme.MDCodeInfo: "```go", theme.MDCodeBlock: "total :=",
	theme.CodeKeyword: "return fmt", theme.CodeString: "return fmt", theme.CodeNumber: "total :=", theme.CodeComment: "total :=",
	theme.CodeFunction: "total :=", theme.CodeType: "total :=", theme.CodeOperator: "total :=", theme.CodePunctuation: "total :=",
	theme.CodeVariable: "total :=", theme.CodePlain: "total :=", theme.CodeConstant: "total :=", theme.CodeBuiltin: "total :=",
	theme.CodeTag: "total :=", theme.CodeAttribute: "total :=", theme.CodeProperty: "total :=", theme.CodeEscape: "return fmt",
	theme.CodeRegex: "return fmt", theme.CodeInserted: "total :=", theme.CodeDeleted: "total :=", theme.CodeHeading: "total :=",
	theme.Selection: "Selected text", theme.FindMatch: "Selected text", theme.FindMatchActive: "Selected text",
	theme.DiagSpelling: "A speling", theme.DiagGrammar: "A speling",
}

func sampleRow(r theme.Role, documentTop, widgetsTop, statusTop int) int {
	if text, ok := sampleRoleText[r]; ok {
		for i, line := range sampleDocument {
			if strings.HasPrefix(line.text, text) {
				return documentTop + i
			}
		}
	}
	switch r {
	case theme.MenuBar, theme.TabBar, theme.TabActive, theme.TabInactive, theme.TabModified, theme.TabHover, theme.AppBG:
		return 0
	case theme.StatusBar, theme.StatusMode, theme.StatusAccent, theme.StatusMuted:
		return statusTop
	case theme.Dialog, theme.Input, theme.InputPlaceholder, theme.PickerItem, theme.PickerItemSelected, theme.PickerMatch,
		theme.MenuItem, theme.MenuItemSelected, theme.MenuItemDisabled, theme.MenuShortcut, theme.Button, theme.ButtonFocused,
		theme.ButtonDanger, theme.ToastInfo, theme.ToastSuccess, theme.ToastWarn, theme.ToastError, theme.Tooltip, theme.LinkHover:
		return statusTop - 1
	}
	if r >= theme.MDHeading1 {
		return documentTop + 6
	}
	return documentTop
}

func (p *previewPane) settle(documentTop, widgetsTop, statusTop int) bool {
	if p.pending == nil {
		return false
	}
	row := sampleRow(*p.pending, documentTop, widgetsTop, statusTop)
	p.pending = nil
	before := p.scroll
	switch {
	case row < p.scroll:
		p.scroll = row
	case row >= p.scroll+p.height:
		p.scroll = row - p.height + 1
	}
	p.scroll = clampInt(p.scroll, 0, p.total-p.height)
	return p.scroll != before
}

func (p *previewPane) scrollBy(delta int) {
	p.scroll = clampInt(p.scroll+delta, 0, p.total-p.height)
}

type painter struct {
	c     draw.Canvas
	th    *theme.Theme
	ic    icons.Set
	y     int
	w     int
	clear bool
}

var clearedRoles = map[theme.Role]bool{theme.AppBG: true, theme.EditorBG: true, theme.Sidebar: true, theme.SidebarItem: true, theme.TabBar: true, theme.MenuBar: true}

func (p *painter) role(r theme.Role) draw.Style {
	st := draw.FromTheme(p.th.Style(r))
	if p.clear && clearedRoles[r] {
		st.BG = draw.Color{}
	}
	return st
}

func (p *painter) on(r, surface theme.Role) draw.Style { return draw.FromTheme(p.th.On(r, surface)) }

func (p *painter) fillRow(st draw.Style) { p.c.Fill(draw.Rect{Y: p.y, W: p.w, H: 1}, st) }

type chip struct {
	text string
	st   draw.Style
}

func (p *painter) chips(x, gap int, chips ...chip) int {
	for _, ch := range chips {
		if x >= p.w {
			break
		}
		x += p.c.TextMax(x, p.y, p.w-x, ch.text, ch.st) + gap
	}
	return x
}

func (p *previewPane) draw(c draw.Canvas, th *theme.Theme, ic icons.Set, clear bool) {
	w, h := c.Size()
	if w <= 0 || h <= 0 || th == nil {
		return
	}
	p.height = h
	p.scroll = clampInt(p.scroll, 0, p.total-h)
	bar := draw.Scrollbar{Total: p.total, Visible: h, Offset: p.scroll}
	bodyW := w
	if bar.Needed() && w > 1 {
		bodyW = w - 1
	}
	body := c.Sub(draw.Rect{W: bodyW, H: h})
	paint := func() (documentTop, widgetsTop, statusTop int) {
		pt := &painter{c: body, th: th, ic: ic, y: -p.scroll, w: bodyW, clear: clear}
		body.Fill(body.Bounds(), pt.role(theme.EditorBG))
		pt.menuBar()
		pt.tabBar()
		pt.stripeBand()
		documentTop = pt.y + p.scroll
		pt.document()
		widgetsTop = pt.y + p.scroll
		pt.widgets()
		statusTop = pt.y + p.scroll
		pt.statusBar()
		p.total = pt.y + p.scroll
		return
	}
	if p.settle(paint()) {
		paint()
		bar.Offset = p.scroll
	}
	pt := &painter{th: th, clear: clear}
	c.OnMouse(c.Bounds(), func(e draw.MouseEvent) {
		if e.Action == draw.MouseWheel {
			p.scrollBy(3 * e.WheelY)
		}
	})
	if bodyW < w {
		c.Fill(draw.Rect{X: bodyW, W: 1, H: h}, pt.role(theme.EditorBG))
		bar.Draw(c, draw.Rect{X: bodyW, W: 1, H: h}, func(offset int) { p.scroll = offset })
	}
}

func (p *painter) menuBar() {
	bar := p.role(theme.MenuBar)
	p.fillRow(bar)
	selected := p.role(theme.MenuItemSelected)
	p.chips(1, 0, chip{" File ", bar}, chip{" Edit ", selected}, chip{" View ", bar}, chip{" Tools ", bar}, chip{" Help ", bar})
	p.y++
}

func (p *painter) tabBar() {
	bar := p.role(theme.TabBar)
	p.fillRow(bar)
	active := p.role(theme.TabActive).Over(bar)
	x := p.chips(0, 0, chip{" notes.md ", active}, chip{p.ic.Glyph(icons.Dirty) + " ", p.role(theme.TabModified).Over(active)})
	p.chips(x, 0, chip{" draft.md   ", p.role(theme.TabInactive).Over(bar)}, chip{" hover.md   ", p.role(theme.TabHover).Over(bar)})
	p.y++
}

const stripeLabelWidth = 9

func (p *painter) stripeBand() {
	stripes := p.th.Stripes()
	if len(stripes) == 0 {
		return
	}
	perRow := clampInt(p.w/stripeLabelWidth, 1, len(stripes))
	for first := 0; first < len(stripes); first += perRow {
		row := stripes[first:min(len(stripes), first+perRow)]
		for i, colour := range row {
			x0, x1 := i*p.w/len(row), (i+1)*p.w/len(row)
			st := draw.Style{FG: draw.FromThemeColor(readableOn(colour)), BG: draw.FromThemeColor(colour)}
			cell := draw.Rect{X: x0, Y: p.y, W: x1 - x0, H: 1}
			p.c.Fill(cell, st)
			if cell.W >= 7 {
				p.c.TextCentered(cell, strings.ToUpper(colour.Hex()), st)
			}
		}
		p.y++
	}
}

func markRanges(line sampleLine) map[int]theme.Role {
	out := map[int]theme.Role{}
	for _, m := range line.marks {
		at := strings.Index(line.text, m.text)
		for i := at; at >= 0 && i < at+len(m.text); i++ {
			out[i] = m.role
		}
	}
	return out
}

const previewGutter = 4

func (p *painter) document() {
	base := p.role(theme.Text).Over(p.role(theme.EditorBG))
	var state markdown.State
	for i, line := range sampleDocument {
		next := ""
		if i+1 < len(sampleDocument) {
			next = sampleDocument[i+1].text
		}
		spans, after, info := markdown.TokenizeLine(line.text, next, state)
		state = after
		p.documentLine(i, line, spans, info, base)
		p.y++
	}
}

func (p *painter) documentLine(index int, line sampleLine, spans []markdown.Span, info markdown.Info, base draw.Style) {
	number := p.role(theme.LineNumber).Over(base)
	gap := textview.SpanStyle(p.th, markdown.Span{}, info, base)
	if line.current {
		current := p.role(theme.CurrentLine)
		number = p.role(theme.LineNumberActive).Over(base)
		number.BG, gap.BG, base.BG = current.BG, current.BG, current.BG
	}
	p.fillRow(gap)
	label := strconv.Itoa(index + 1)
	p.c.Text(0, p.y, strings.Repeat(" ", max(0, previewGutter-1-len(label)))+label+" ", number)
	styles := make([]draw.Style, len(line.text))
	for i := range styles {
		styles[i] = gap
	}
	for _, span := range spans {
		st := textview.SpanStyle(p.th, span, info, base)
		for i := max(0, span.Start); i < span.End && i < len(styles); i++ {
			styles[i] = st
		}
	}
	for i, role := range markRanges(line) {
		styles[i] = p.role(role).Over(styles[i])
	}
	x := previewGutter
	buffer.EachCluster(line.text, func(start, end, width int) bool {
		if x+width > p.w {
			return false
		}
		p.c.Set(x, p.y, line.text[start:end], width, styles[start])
		x += width
		return true
	})
}

func (p *painter) flow(surface draw.Style, groups ...[]chip) {
	p.fillRow(surface)
	x := 1
	for _, group := range groups {
		width := 0
		for _, ch := range group {
			width += draw.TextWidth(ch.text)
		}
		if x > 1 && x+width > p.w-1 {
			p.y++
			p.fillRow(surface)
			x = 1
		}
		x = p.chips(x, 0, group...) + 1
	}
	p.y++
}

func (p *painter) widgets() {
	dialog := p.role(theme.Dialog)
	mutedOn := func(surface draw.Style) draw.Style { return draw.Style{FG: p.role(theme.TextMuted).FG}.Over(surface) }
	input, selected, item := p.role(theme.Input), p.role(theme.PickerItemSelected), p.role(theme.MenuItem)
	danger := p.role(theme.ButtonDanger)
	if !danger.BG.Set {
		danger = danger.Over(p.role(theme.Button))
	}
	toast := func(icon icons.Name, label string, role theme.Role) []chip {
		return []chip{{" " + p.ic.Padded(icon) + label + " ", p.role(role)}}
	}
	p.flow(dialog,
		[]chip{{" " + p.ic.Padded(icons.Search), mutedOn(input)}, {"Search themes" + p.ic.Glyph(icons.Ellipsis) + "   ", p.role(theme.InputPlaceholder).Over(input)}},
		[]chip{{" " + p.ic.Padded(icons.Palette), selected}, {"Pick", p.role(theme.PickerMatch).Over(selected)}, {"er row, selected ", selected}},
		[]chip{{" Another row ", p.role(theme.PickerItem)}},
		[]chip{{" Save  ", item}, {"Ctrl+S ", p.role(theme.MenuShortcut).Over(item)}},
		[]chip{{" Save As" + p.ic.Glyph(icons.Ellipsis) + " ", p.role(theme.MenuItemSelected)}},
		[]chip{{" Reload ", p.role(theme.MenuItemDisabled).Over(item)}},
		[]chip{{"  OK  ", p.role(theme.ButtonFocused)}},
		[]chip{{"  Cancel  ", p.role(theme.Button)}},
		[]chip{{"  Delete  ", danger}},
		toast(icons.Info, "Info", theme.ToastInfo),
		toast(icons.Success, "Saved", theme.ToastSuccess),
		toast(icons.Warning, "Warning", theme.ToastWarn),
		toast(icons.Error, "Error", theme.ToastError),
		[]chip{{" Tooltip ", p.role(theme.Tooltip)}},
		[]chip{{" link hover ", p.role(theme.LinkHover).Over(dialog)}},
	)
}

func (p *painter) statusBar() {
	bar := p.role(theme.StatusBar)
	p.fillRow(bar)
	x := p.chips(0, 0, chip{" WRITE ", p.role(theme.StatusMode).Over(bar)}, chip{" notes.md ", bar}, chip{" 13 selected ", p.role(theme.StatusAccent).Over(bar)})
	tail := "Ln 7, Col 12   UTF-8 "
	if at := p.w - draw.TextWidth(tail); at > x {
		p.c.Text(at, p.y, tail, p.role(theme.StatusMuted).Over(bar))
	}
	p.y++
}
