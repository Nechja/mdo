package slide

import (
	"fmt"
	"image/color"
	"path"
	"strconv"
	"strings"
	"unicode"

	"mdoffice/internal/core/imagecell"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

type composer struct {
	k            *look
	bare         bool
	opts         Options
	big          bool
	titleMode    bool
	codeWide     bool
	airy         bool
	artRows      int
	artLimit     int
	artUsed      int
	banner       bool
	bannered     bool
	plainHeading bool
	shots        []shot
}

func (c *composer) block(b Block, width int) []Row {
	switch b.Kind {
	case BlockHeading:
		if c.banner && !c.bannered && b.Level <= 2 && !c.opts.Thumbnail || c.banner && !c.bannered && c.opts.Thumbnail && b.Level <= 2 {
			return c.bannerHeading(b, width)
		}
		return c.heading(b, width)
	case BlockParagraph:
		return c.paragraph(b, width)
	case BlockList:
		return c.list(b, width)
	case BlockQuote:
		return c.quote(b, width)
	case BlockCode:
		if Diagram(b) {
			if rows, ok := c.diagram(b, width); ok {
				return rows
			}
		}
		return c.code(b, width)
	case BlockTable:
		return c.table(b, width)
	case BlockImage:
		return c.image(b, width)
	case BlockPixels:
		return c.art(b, width)
	case BlockRule:
		row := blankRow(width, b.Step)
		row.rule = true
		return []Row{row}
	case BlockMath:
		return c.math(b, width)
	}
	return nil
}

func (c *composer) wrapped(gs []glyph, width, indent int, align Align, step int) []Row {
	var rows []Row
	for _, line := range wrapGlyphs(gs, width-indent) {
		rows = append(rows, lineRow(line, width, indent, align, step))
	}
	return rows
}

func (c *composer) paragraph(b Block, width int) []Row {
	base := c.k.text
	if c.titleMode {
		base = c.k.muted
	}
	return c.wrapped(c.k.runGlyphs(b.Text, base), width, 0, b.Align, b.Step)
}

func (c *composer) heading(b Block, width int) []Row {
	plain := plainRuns(b.Text)
	if rows, ok := c.bigTitle(plain, width, b); ok {
		return rows
	}
	if b.Level == 1 {
		if rows, ok := c.spacedTitle(plain, width, b); ok {
			return rows
		}
	}
	base := c.k.on(theme.HeadingRole(min(b.Level, 6))).With(draw.Bold)
	rows := c.wrapped(c.k.runGlyphs(b.Text, base), width, 0, b.Align, b.Step)
	if c.opts.Thumbnail || b.Level > 2 || c.titleMode || c.plainHeading {
		return rows
	}
	return append(rows, c.underline(rows, width, b, b.Level == 1))
}

func (c *composer) bannerHeading(b Block, width int) []Row {
	c.bannered = true
	pal := c.k.pal.Banner()
	saved := c.k
	c.k = newLook(saved.th, saved.icons, pal)
	c.plainHeading = true
	rows := c.heading(b, width)
	c.plainHeading = false
	c.k = saved
	fill := draw.FromThemeColor(pal.Paper[0])
	pad := 1
	if c.opts.Thumbnail {
		pad = 0
	}
	out := make([]Row, 0, len(rows)+2*pad+1)
	for i := 0; i < pad; i++ {
		out = append(out, blankRow(width, b.Step))
	}
	out = append(out, rows...)
	for i := 0; i < pad; i++ {
		out = append(out, blankRow(width, b.Step))
	}
	for i := range out {
		out[i].Fill = fill
	}
	return append(out, c.flagLine(width, b.Step))
}

func (c *composer) flagLine(width, step int) Row {
	row := blankRow(width, step)
	row.FullFlag = true
	return row
}

func (c *composer) underline(rows []Row, width int, b Block, gradient bool) Row {
	left, right, ok := rowsExtent(rows)
	row := blankRow(width, b.Step)
	if !ok {
		return row
	}
	st := c.k.fg(theme.MDHeadingMarker)
	colors := c.k.th.StripeGradient(right - left)
	for x := left; x < right; x++ {
		cell := draw.Cell{Text: c.k.g.Underline, Width: 1, Style: st}
		if gradient && x-left < len(colors) {
			cell.Style.FG = c.readable(colors[x-left])
		}
		row.Cells[x] = cell
	}
	return row
}

func (c *composer) readable(col theme.Color) draw.Color {
	if c.k.pal.Mono || c.k.pal.Flag {
		return draw.FromThemeColor(c.k.pal.Ink)
	}
	return draw.FromThemeColor(col.WithContrast(2.2, c.k.pal.Paper...))
}

func latinTitle(text string) bool {
	for _, r := range text {
		if r > unicode.MaxLatin1 && !unicode.IsPunct(r) {
			return false
		}
	}
	return strings.TrimSpace(text) != ""
}

func (c *composer) spacedTitle(plain string, width int, b Block) ([]Row, bool) {
	if c.opts.Thumbnail || !latinTitle(plain) {
		return nil, false
	}
	words := strings.Fields(strings.ToUpper(plain))
	for i, w := range words {
		words[i] = strings.Join(strings.Split(w, ""), " ")
	}
	spaced := strings.Join(words, "   ")
	if draw.TextWidth(spaced) > width {
		return nil, false
	}
	st := c.k.on(theme.MDHeading1).With(draw.Bold)
	rows := []Row{lineRow(textGlyphs(spaced, st), width, 0, b.Align, b.Step)}
	if c.titleMode || c.plainHeading {
		return rows, true
	}
	return append(rows, c.underline(rows, width, b, true)), true
}

type fontChoice struct {
	font      *bigFont
	minHeight int
	maxLines  int
}

func (c *composer) fontChoices(b Block) []fontChoice {
	switch {
	case b.Level == 1 && c.titleMode:
		return []fontChoice{{largeFont, 20, 2}, {smallFont, 12, 3}}
	case b.Level == 1:
		return []fontChoice{{largeFont, 30, 1}, {smallFont, 16, 2}}
	case b.Level == 2 && b.lead && !c.titleMode:
		return []fontChoice{{largeFont, 46, 1}, {smallFont, 22, 1}, {smallFont, 30, 2}}
	}
	return nil
}

func (c *composer) titleFont(plain string, width int, b Block) (*bigFont, []string) {
	if !c.big || !c.k.g.Blocks || c.opts.Thumbnail {
		return nil, nil
	}
	for _, ch := range c.fontChoices(b) {
		if c.opts.Height < ch.minHeight {
			continue
		}
		if !ch.font.supports(plain) {
			trimmed := strings.TrimRightFunc(plain, func(r rune) bool { return r > 0x2000 || unicode.IsSpace(r) })
			if trimmed == "" || !ch.font.supports(trimmed) {
				continue
			}
			plain = trimmed
		}
		if lines, ok := ch.font.wrap(plain, width); ok && len(lines) <= ch.maxLines {
			return ch.font, lines
		}
	}
	return nil, nil
}

func (c *composer) bigTitle(plain string, width int, b Block) ([]Row, bool) {
	font, lines := c.titleFont(plain, width, b)
	if font == nil {
		return nil, false
	}
	solid := c.k.on(theme.HeadingRole(b.Level)).FG
	var rows []Row
	for i, line := range lines {
		if i > 0 {
			rows = append(rows, blankRow(width, b.Step))
		}
		art := font.render(line)
		lineWidth := len(art[0])
		x0 := alignOffset(width, lineWidth, b.Align)
		colors := c.k.th.StripeGradient(lineWidth)
		for _, bits := range art {
			row := blankRow(width, b.Step)
			for x, half := range bits {
				if half == halfNone {
					continue
				}
				fg := solid
				if c.titleMode && x < len(colors) {
					fg = c.readable(colors[x])
				}
				row.Cells[x0+x] = draw.Cell{Text: halfBlocks[half], Width: 1, Style: draw.Style{FG: fg, BG: c.k.bg}}
			}
			rows = append(rows, row)
		}
	}
	return rows, true
}

func (c *composer) bullet(depth int) string {
	switch depth % 3 {
	case 1:
		return c.k.g.SubBullet
	case 2:
		return c.k.g.DeepBullet
	}
	return c.k.icons.Glyph(icons.Bullet)
}

func (c *composer) itemMarker(item Item) []glyph {
	switch {
	case item.Task == TaskDone:
		mark := c.k.icons.Glyph(icons.Check)
		if !c.k.g.Blocks {
			mark = "[" + mark + "]"
		}
		return textGlyphs(mark, c.k.fg(theme.MDTaskChecked).With(draw.Bold))
	case item.Task == TaskOpen:
		return textGlyphs(c.k.g.Unchecked, c.k.fg(theme.MDTaskUnchecked))
	case item.Ordered:
		return textGlyphs(item.Marker, c.k.fg(theme.MDOrderedMarker).With(draw.Bold))
	}
	return textGlyphs(c.bullet(item.Depth), c.k.fg(theme.MDListMarker).With(draw.Bold))
}

func (c *composer) list(b Block, width int) []Row {
	var rows []Row
	for n, item := range b.Items {
		if c.airy && n > 0 && item.Depth == 0 {
			rows = append(rows, blankRow(width, item.Step))
		}
		marker := c.itemMarker(item)
		indent := min(item.Depth*3, max(0, width/3))
		textIndent := indent + glyphsWidth(marker) + 1
		lines := wrapGlyphs(c.k.runGlyphs(item.Text, c.k.text), width-textIndent)
		if len(lines) == 0 {
			lines = [][]glyph{nil}
		}
		for i, line := range lines {
			row := blankRow(width, item.Step)
			if i == 0 {
				putGlyphs(row.Cells, indent, marker)
			}
			putGlyphs(row.Cells, textIndent, line)
			rows = append(rows, row)
		}
	}
	return shiftRows(rows, width, b.Align)
}

func shiftRows(rows []Row, width int, align Align) []Row {
	left, right, ok := rowsExtent(rows)
	if !ok || align == AlignLeft {
		return rows
	}
	shift := alignOffset(width, right-left, align) - left
	if shift <= 0 {
		return rows
	}
	for i := range rows {
		moved := make([]draw.Cell, width)
		copy(moved[shift:], rows[i].Cells[:width-shift])
		rows[i].Cells = moved
	}
	return rows
}

type calloutLook struct {
	role theme.Role
	icon icons.Name
}

func calloutStyle(kind string) calloutLook {
	switch kind {
	case "tip", "hint", "success", "check", "done":
		return calloutLook{theme.MDTaskChecked, icons.Success}
	case "important":
		return calloutLook{theme.MDHeading2, icons.Info}
	case "warning", "attention":
		return calloutLook{theme.GutterWarning, icons.Warning}
	case "caution", "danger", "error", "bug", "failure", "fail", "missing":
		return calloutLook{theme.GutterError, icons.Error}
	}
	return calloutLook{theme.GutterInfo, icons.Info}
}

func (c *composer) quote(b Block, width int) []Row {
	if b.Callout != "" {
		return c.callout(b, width)
	}
	bar := c.k.fg(theme.MDBlockquoteMarker)
	base := c.k.on(theme.MDBlockquote)
	var lines [][]glyph
	for i, para := range b.Paras {
		if i > 0 {
			lines = append(lines, nil)
		}
		lines = append(lines, wrapGlyphs(c.k.runGlyphs(para, base), width-2)...)
	}
	rows := make([]Row, 0, len(lines))
	for _, line := range lines {
		row := blankRow(width, b.Step)
		row.Cells[0] = draw.Cell{Text: c.k.g.Bar, Width: 1, Style: bar}
		putGlyphs(row.Cells, 2, line)
		rows = append(rows, row)
	}
	return shiftRows(rows, width, b.Align)
}

func (c *composer) callout(b Block, width int) []Row {
	cl := calloutStyle(b.Callout)
	accent := c.k.fg(cl.role)
	tint := mixTheme(c.k.bg, accent.FG, 0.14)
	if c.k.pal.Mono {
		tint = mixTheme(c.k.bg, c.k.text.FG, 0.12)
	}
	head := draw.Style{FG: c.k.fit(accent.FG, 4.5), BG: tint}.With(draw.Bold)
	if !c.k.pal.Custom {
		head.FG = draw.FromThemeColor(theme.RGB(accent.FG.R, accent.FG.G, accent.FG.B).WithContrast(4.5, theme.RGB(tint.R, tint.G, tint.B)))
	}
	body := draw.Style{FG: c.k.text.FG, BG: tint}
	pad := 2
	if c.opts.Thumbnail {
		pad = 1
	}
	inner := max(1, width-1-2*pad)
	title := textGlyphs(c.k.icons.Glyph(cl.icon)+"  ", head)
	title = append(title, c.k.runGlyphs(clearQuote(b.Text), head)...)
	lines := wrapGlyphs(title, inner)
	for _, para := range b.Paras {
		lines = append(lines, wrapGlyphs(c.k.runGlyphs(clearQuote(para), body), inner)...)
	}
	longest := 0
	for _, line := range lines {
		longest = max(longest, glyphsWidth(line))
	}
	panel := min(width, max(longest+1+2*pad, min(width, 36)))
	if b.Align == AlignLeft {
		panel = min(width, max(panel, width*3/5))
	}
	edge := draw.Style{FG: accent.FG, BG: tint}
	newRow := func() Row {
		row := blankRow(width, b.Step)
		row.Cells[0] = draw.Cell{Text: c.k.g.Bar, Width: 1, Style: edge}
		for x := 1; x < panel; x++ {
			row.Cells[x] = draw.Cell{Text: " ", Width: 1, Style: body}
		}
		return row
	}
	var rows []Row
	if !c.opts.Thumbnail {
		rows = append(rows, newRow())
	}
	for _, line := range lines {
		row := newRow()
		putGlyphs(row.Cells, 1+pad, line)
		rows = append(rows, row)
	}
	if !c.opts.Thumbnail {
		rows = append(rows, newRow())
	}
	return shiftRows(rows, width, b.Align)
}

func clearQuote(runs []Run) []Run {
	out := make([]Run, len(runs))
	for i, r := range runs {
		r.Flags &^= markdown.FlagQuote | markdown.FlagCalloutTitle
		out[i] = r
	}
	return out
}

func (c *composer) code(b Block, width int) []Row {
	panel := draw.Style{FG: c.k.on(theme.CodePlain).FG, BG: c.k.codeBG}
	pad := 2
	if c.opts.Thumbnail {
		pad = 1
	}
	label := textGlyphs(b.Lang, draw.Style{FG: c.k.on(theme.MDCodeInfo).FG, BG: c.k.codeBG}.With(draw.Italic))
	longest := glyphsWidth(label)
	lines := make([][]glyph, len(b.Code))
	for i, runs := range b.Code {
		lines[i] = c.k.runGlyphs(runs, panel)
		longest = max(longest, glyphsWidth(lines[i]))
	}
	inner := min(max(longest, 12), width-2*pad)
	if c.codeWide {
		inner = width - 2*pad
	}
	inner = max(inner, 1)
	panelWidth := inner + 2*pad
	x0 := alignOffset(width, panelWidth, b.Align)
	newRow := func() Row {
		row := blankRow(width, b.Step)
		for x := x0; x < x0+panelWidth && x < width; x++ {
			row.Cells[x] = draw.Cell{Text: " ", Width: 1, Style: panel}
		}
		return row
	}
	var rows []Row
	if !c.opts.Thumbnail {
		head := newRow()
		putGlyphs(head.Cells, x0+panelWidth-pad-glyphsWidth(label), label)
		rows = append(rows, head)
	}
	mark := mixTheme(c.k.codeBG, panel.FG, 0.13)
	for n, line := range lines {
		row := newRow()
		putGlyphs(row.Cells, x0+pad, truncateGlyphs(line, inner, c.k.icons.Glyph(icons.Ellipsis), c.k.muted))
		if len(b.Marks) > 0 {
			row.focus = &focus{first: b.Step, lit: litGroups(b.Marks, n+1), dim: c.k.codeBG, mark: mark, panel: c.k.codeBG}
		}
		rows = append(rows, row)
	}
	if !c.opts.Thumbnail {
		rows = append(rows, newRow())
	}
	return rows
}

func numeric(text string) bool {
	t := strings.TrimSpace(strings.NewReplacer(",", "", "%", "", "$", "", "€", "", "£", "").Replace(text))
	if t == "" {
		return false
	}
	_, err := strconv.ParseFloat(t, 64)
	return err == nil
}

const minTableColumn = 5

func tableTotal(widths []int) int {
	sum := len(widths)*3 + 1
	for _, w := range widths {
		sum += w
	}
	return sum
}

func (c *composer) tableWidths(cells [][][]glyph, columns, width int) []int {
	widths := make([]int, columns)
	for _, row := range cells {
		for col, cell := range row {
			widths[col] = max(widths[col], glyphsWidth(cell), 1)
		}
	}
	for tableTotal(widths) > width {
		widest := 0
		for col := range widths {
			if widths[col] > widths[widest] {
				widest = col
			}
		}
		if widths[widest] <= minTableColumn {
			if len(widths) == 1 {
				widths[0] = max(1, width-4)
				break
			}
			widths = widths[:len(widths)-1]
			continue
		}
		widths[widest]--
	}
	return widths
}

func (c *composer) table(b Block, width int) []Row {
	t := b.Table
	columns := 0
	for _, row := range t.Rows {
		columns = max(columns, len(row))
	}
	if columns == 0 {
		return nil
	}
	head := c.k.on(theme.MDTableHeader).With(draw.Bold)
	cells := make([][][]glyph, len(t.Rows))
	aligns := make([][]Align, len(t.Rows))
	for r, row := range t.Rows {
		cells[r] = make([][]glyph, columns)
		aligns[r] = make([]Align, columns)
		for col := 0; col < columns && col < len(row); col++ {
			base := c.k.text
			if r == 0 {
				base = head
			}
			cells[r][col] = c.k.runGlyphs(row[col].Text, base)
			aligns[r][col] = cellAlign(t, col, r > 0 && numeric(plainRuns(row[col].Text)))
		}
	}
	widths := c.tableWidths(cells, columns, width)
	hidden := columns - len(widths)
	columns = len(widths)
	border := c.k.fg(theme.MDTablePipe)
	tableWidth := tableTotal(widths)
	x0 := alignOffset(width, tableWidth, b.Align)
	g := c.k.g
	edge := func(left, mid, right string) Row {
		row := blankRow(width, b.Step)
		x := x0
		set := func(text string) {
			if x < width {
				row.Cells[x] = draw.Cell{Text: text, Width: 1, Style: border}
			}
			x++
		}
		set(left)
		for col, w := range widths {
			for i := 0; i < w+2; i++ {
				set(g.Horizontal)
			}
			if col < columns-1 {
				set(mid)
			}
		}
		set(right)
		return row
	}
	rows := []Row{edge(g.TopLeft, g.TeeDown, g.TopRight)}
	for r := range cells {
		row := blankRow(width, b.Step)
		x := x0
		for col, w := range widths {
			if x < width {
				row.Cells[x] = draw.Cell{Text: g.Vertical, Width: 1, Style: border}
			}
			content := truncateGlyphs(cells[r][col], w, c.k.icons.Glyph(icons.Ellipsis), c.k.muted)
			putGlyphs(row.Cells, x+2+alignOffset(w, glyphsWidth(content), aligns[r][col]), content)
			x += w + 3
		}
		if x < width {
			row.Cells[x] = draw.Cell{Text: g.Vertical, Width: 1, Style: border}
		}
		rows = append(rows, row)
		if r == 0 && len(cells) > 1 {
			rows = append(rows, edge(g.TeeRight, g.Cross, g.TeeLeft))
		}
	}
	rows = append(rows, edge(g.BottomLeft, g.TeeUp, g.BottomRight))
	if hidden > 0 {
		rows = append(rows, c.hiddenColumns(hiddenNames(t, columns, columns+hidden), width, x0, tableWidth, b.Step))
	}
	return rows
}

func hiddenNames(t *Table, from, to int) []string {
	names := make([]string, 0, to-from)
	for col := from; col < to; col++ {
		name := ""
		if len(t.Rows) > 0 && col < len(t.Rows[0]) {
			name = strings.Join(strings.Fields(plainRuns(t.Rows[0][col].Text)), " ")
		}
		if name == "" {
			name = "column " + strconv.Itoa(col+1)
		}
		names = append(names, name)
	}
	return names
}

func (c *composer) hiddenColumns(names []string, width, x0, tableWidth, step int) Row {
	text := "+" + strconv.Itoa(len(names)) + " more: " + strings.Join(names, ", ")
	gs := truncateGlyphs(textGlyphs(text, c.k.muted.With(draw.Italic)), min(tableWidth, width), c.k.icons.Glyph(icons.Ellipsis), c.k.muted)
	row := blankRow(width, step)
	putGlyphs(row.Cells, max(x0, x0+tableWidth-glyphsWidth(gs)), gs)
	return row
}

func cellAlign(t *Table, col int, number bool) Align {
	if col < len(t.Align) {
		switch t.Align[col] {
		case markdown.AlignCenter:
			return AlignCenter
		case markdown.AlignRight:
			return AlignRight
		case markdown.AlignLeft:
			return AlignLeft
		}
	}
	if number {
		return AlignRight
	}
	return AlignLeft
}

const (
	minSideBySideWidth = 16
	sideBySideGap      = 2
)

func (c *composer) pictureRow(b Block, width int) []Row {
	n := len(b.Row)
	cell := (width - sideBySideGap*(n-1)) / n
	if cell < minSideBySideWidth {
		var rows []Row
		for i, item := range b.Row {
			if i > 0 {
				rows = append(rows, blankRow(width, b.Step))
			}
			rows = append(rows, c.image(item, width)...)
		}
		return rows
	}
	parts := make([][]Row, n)
	height := 0
	for i, item := range b.Row {
		item.Align = AlignCenter
		parts[i] = c.image(item, cell)
		height = max(height, len(parts[i]))
	}
	used := n*cell + sideBySideGap*(n-1)
	x0 := alignOffset(width, used, b.Align)
	rows := make([]Row, height)
	for y := range rows {
		rows[y] = blankRow(width, b.Step)
		for i, part := range parts {
			top := (height - len(part)) / 2
			if y < top || y-top >= len(part) {
				continue
			}
			copy(rows[y].Cells[x0+i*(cell+sideBySideGap):], part[y-top].Cells[:cell])
		}
	}
	return rows
}

func (c *composer) image(b Block, width int) []Row {
	if len(b.Row) > 0 {
		return c.pictureRow(b, width)
	}
	if c.opts.Picture == nil || b.Source == "" {
		return c.imageLine(b, width)
	}
	pic := c.opts.Picture(b.Source)
	if pic.Image != nil {
		artWidth := width
		if b.Scale > 0 {
			artWidth = max(4, width*b.Scale/100)
		}
		rows := c.photo(pic.Image, b.Source, artWidth, b.Step)
		for i := range rows {
			rows[i] = widenRow(rows[i], width, b.Align)
		}
		if caption := c.k.runGlyphs(b.Text, c.k.muted.With(draw.Italic)); glyphsWidth(caption) > 1 && !c.opts.Thumbnail && !c.bare {
			caption = truncateGlyphs(caption, width, c.k.icons.Glyph(icons.Ellipsis), c.k.muted)
			rows = append(rows, lineRow(caption, width, 0, b.Align, b.Step))
		}
		return rows
	}
	return c.imageBox(b, pic, width)
}

func (c *composer) imageBox(b Block, pic Picture, width int) []Row {
	frame := c.k.muted
	detail := path.Base(b.Source)
	switch {
	case pic.Problem != "":
		detail += " " + c.k.g.Separator + " " + pic.Problem
	case pic.Width > 0 && pic.Height > 0:
		detail += fmt.Sprintf(" %s %d%s%d px", c.k.g.Separator, pic.Width, c.k.icons.Glyph(icons.Times), pic.Height)
	}
	lines := [][]glyph{c.k.runGlyphs(b.Text, c.k.on(theme.MDEmbed))}
	if !c.opts.Thumbnail {
		lines = append(lines, textGlyphs(detail, c.k.muted.With(draw.Italic)))
	}
	inner := 0
	for _, line := range lines {
		inner = max(inner, glyphsWidth(line))
	}
	inner = max(1, min(inner, width-4))
	boxWidth := inner + 4
	if boxWidth > width {
		return c.imageLine(b, width)
	}
	x0 := alignOffset(width, boxWidth, b.Align)
	edge := func(left, right string) Row {
		row := blankRow(width, b.Step)
		row.Cells[x0] = draw.Cell{Text: left, Width: 1, Style: frame}
		for x := x0 + 1; x < x0+boxWidth-1; x++ {
			row.Cells[x] = draw.Cell{Text: c.k.g.Horizontal, Width: 1, Style: frame}
		}
		row.Cells[x0+boxWidth-1] = draw.Cell{Text: right, Width: 1, Style: frame}
		return row
	}
	rows := []Row{edge(c.k.g.RoundTopLeft, c.k.g.RoundTopRight)}
	for _, line := range lines {
		row := blankRow(width, b.Step)
		row.Cells[x0] = draw.Cell{Text: c.k.g.Vertical, Width: 1, Style: frame}
		row.Cells[x0+boxWidth-1] = draw.Cell{Text: c.k.g.Vertical, Width: 1, Style: frame}
		line = truncateGlyphs(line, inner, c.k.icons.Glyph(icons.Ellipsis), c.k.muted)
		putGlyphs(row.Cells, x0+2+(inner-glyphsWidth(line))/2, line)
		rows = append(rows, row)
	}
	return append(rows, edge(c.k.g.RoundBottomLeft, c.k.g.RoundBottomRight))
}

func (c *composer) imageLine(b Block, width int) []Row {
	st := c.k.on(theme.MDEmbed)
	gs := c.k.runGlyphs(b.Text, st)
	if b.Source != "" && !c.opts.Thumbnail {
		gs = append(gs, textGlyphs("  "+path.Base(b.Source), c.k.muted.With(draw.Italic))...)
	}
	gs = truncateGlyphs(gs, width, c.k.icons.Glyph(icons.Ellipsis), c.k.muted)
	return []Row{lineRow(gs, width, 0, b.Align, b.Step)}
}

func (c *composer) art(b Block, width int) []Row {
	cells := pixels.Thumbnail(b.Art, width, max(1, c.artRows))
	c.artUsed = max(c.artUsed, len(cells))
	cells = cropToInk(cells)
	rows := make([]Row, 0, len(cells))
	for _, line := range cells {
		row := blankRow(width, b.Step)
		x0 := alignOffset(width, len(line), b.Align)
		for x, cell := range line {
			if x0+x >= width {
				break
			}
			if !cell.FG.Set && !cell.BG.Set {
				continue
			}
			st := draw.Style{BG: c.k.bg}
			if cell.FG.Set {
				st.FG = draw.RGB(cell.FG.RGB.R, cell.FG.RGB.G, cell.FG.RGB.B)
			}
			if cell.BG.Set {
				st.BG = draw.RGB(cell.BG.RGB.R, cell.BG.RGB.G, cell.BG.RGB.B)
			}
			row.Cells[x0+x] = draw.Cell{Text: string(cell.Rune), Width: 1, Style: st}
		}
		rows = append(rows, row)
	}
	return rows
}

func (c *composer) photo(im *imagecell.Image, source string, width, step int) []Row {
	cells := photoCells(im, width, max(1, c.artRows), rgbaOf(c.k.bg))
	c.artUsed = max(c.artUsed, len(cells))
	rows := make([]Row, 0, len(cells))
	for _, line := range cells {
		row := blankRow(width, step)
		for x, cell := range line {
			if x >= width {
				break
			}
			row.Cells[x] = draw.Cell{Text: cell.Text, Width: 1, Style: draw.Style{
				FG: draw.RGB(cell.FG.R, cell.FG.G, cell.FG.B), BG: draw.RGB(cell.BG.R, cell.BG.G, cell.BG.B),
			}}
		}
		rows = append(rows, row)
	}
	if len(rows) > 0 && !c.opts.Thumbnail {
		grid := make([][]draw.Cell, len(rows))
		for i, r := range rows {
			grid[i] = r.Cells[:len(cells[i])]
		}
		c.shots = append(c.shots, shot{source: source, cells: grid, bg: c.k.bg})
	}
	return rows
}

func rgbaOf(c draw.Color) color.RGBA { return color.RGBA{R: c.R, G: c.G, B: c.B, A: 255} }

func photoCells(im *imagecell.Image, cols, rows int, bg color.RGBA) [][]imagecell.Cell {
	pw, ph := im.Size()
	if pw < 1 || ph < 1 || cols < 1 || rows < 1 {
		return nil
	}
	scale := min(float64(cols)/float64(pw), float64(2*rows)/float64(ph))
	if scale <= 1 {
		return im.Cells(cols, rows, imagecell.ModeTrueColor, bg)
	}
	w := min(cols, max(1, int(float64(pw)*scale+0.5)))
	pixelRows := min(2*rows, max(1, int(float64(ph)*scale+0.5)))
	at := func(x, y int) color.RGBA {
		return imagecell.Blend(im.At(min(pw-1, x*pw/w), min(ph-1, y*ph/pixelRows)), bg)
	}
	out := make([][]imagecell.Cell, (pixelRows+1)/2)
	for y := range out {
		row := make([]imagecell.Cell, w)
		for x := range row {
			bottom := bg
			if 2*y+1 < pixelRows {
				bottom = at(x, 2*y+1)
			}
			row[x] = imagecell.Cell{Text: imagecell.UpperHalf, FG: at(x, 2*y), BG: bottom, HasFG: true, HasBG: true}
		}
		out[y] = row
	}
	return out
}

func inked(cell pixels.Cell) bool { return cell.FG.Set || cell.BG.Set }

func cropToInk(cells [][]pixels.Cell) [][]pixels.Cell {
	top, bottom, left, right := len(cells), -1, -1, -1
	for y, line := range cells {
		for x, cell := range line {
			if !inked(cell) {
				continue
			}
			if left < 0 || x < left {
				left = x
			}
			right = max(right, x)
			top, bottom = min(top, y), max(bottom, y)
		}
	}
	if bottom < 0 {
		return cells
	}
	out := make([][]pixels.Cell, 0, bottom-top+1)
	for _, line := range cells[top : bottom+1] {
		out = append(out, line[left:right+1])
	}
	return out
}

func (c *composer) math(b Block, width int) []Row {
	var rows []Row
	for _, runs := range b.Code {
		gs := truncateGlyphs(c.k.runGlyphs(runs, c.k.text), width, c.k.icons.Glyph(icons.Ellipsis), c.k.muted)
		indent := 0
		if b.Align == AlignLeft {
			indent = min(2, max(0, width-glyphsWidth(gs)))
		}
		rows = append(rows, lineRow(gs, width, indent, b.Align, b.Step))
	}
	return rows
}

func (c *composer) footnotes(notes []Footnote, width, step int) []Row {
	if len(notes) == 0 {
		return nil
	}
	dim := c.k.muted
	rule := blankRow(width, step)
	for x := 0; x < min(12, width); x++ {
		rule.Cells[x] = draw.Cell{Text: c.k.g.Rule, Width: 1, Style: dim}
	}
	rows := []Row{rule}
	for _, n := range notes {
		mark := textGlyphs(c.k.footnoteMark(n.Label), dim)
		indent := glyphsWidth(mark) + 1
		for i, line := range wrapGlyphs(c.k.runGlyphs(dimRuns(n.Text), dim), width-indent) {
			row := blankRow(width, step)
			if i == 0 {
				putGlyphs(row.Cells, 0, mark)
			}
			putGlyphs(row.Cells, indent, line)
			rows = append(rows, row)
		}
	}
	return rows
}

func dimRuns(runs []Run) []Run {
	out := make([]Run, len(runs))
	for i, r := range runs {
		if r.Kind != markdown.KindCode {
			r.Kind = markdown.KindText
		}
		r.Flags &^= markdown.FlagLink
		out[i] = r
	}
	return out
}

func litGroups(marks [][]int, line int) []bool {
	lit := make([]bool, len(marks))
	for g, group := range marks {
		lit[g] = len(group) == 0
		for _, n := range group {
			if n == line {
				lit[g] = true
			}
		}
	}
	return lit
}

func widenRow(row Row, width int, align Align) Row {
	if len(row.Cells) >= width {
		return row
	}
	used := 0
	for x, cell := range row.Cells {
		if cell.Width > 0 && cell.Text != "" {
			used = x + 1
		}
	}
	out := blankRow(width, row.Step)
	x0 := alignOffset(width, used, align)
	copy(out.Cells[x0:], row.Cells[:used])
	return out
}
