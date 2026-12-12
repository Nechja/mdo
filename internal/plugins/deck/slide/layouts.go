package slide

import (
	"strings"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

func (c *composer) arranged(s *Slide, blocks []Block, width int) ([]Row, bool) {
	wide := width >= 40 && !c.opts.Thumbnail
	switch s.Layout {
	case LayoutSplit, LayoutColumns3:
		if !wide {
			return nil, false
		}
		n := ColumnCount(s)
		if (width-splitGap*(n-1))/n < 16 {
			return nil, false
		}
		head, cols := Columns(blocks, n)
		return c.columns(head, cols, width, true), true
	case LayoutImageLeft, LayoutImageRight:
		picture, rest, ok := ImageSplit(blocks)
		if !ok || !wide {
			return nil, false
		}
		picture.Align = AlignCenter
		cols := [][]Block{{picture}, rest}
		if s.Layout == LayoutImageRight {
			cols = [][]Block{rest, {picture}}
		}
		return c.columns(nil, cols, width, false), true
	case LayoutSection:
		return c.section(blocks, width), true
	case LayoutStatement, LayoutNumber:
		return c.statement(blocks, width, s.Layout == LayoutNumber), true
	case LayoutQuote:
		return c.quoteSlide(blocks, width)
	case LayoutBleed:
		return c.bleed(blocks, width)
	case LayoutGrid:
		if c.opts.Thumbnail && width < 24 {
			return nil, false
		}
		return c.grid(blocks, width)
	}
	return nil, false
}

func (c *composer) columns(head []Block, cols [][]Block, width int, center bool) []Row {
	rows := c.stack(head, width)
	n := len(cols)
	if n == 0 {
		return rows
	}
	gap := splitGap
	if n > 2 {
		gap = 3
	}
	colWidth := (width - gap*(n-1)) / n
	parts := make([][]Row, n)
	height := 0
	airy := c.airy
	c.airy = false
	for i, col := range cols {
		parts[i] = fillRules(c.stack(col, colWidth), c.k)
		height = max(height, len(parts[i]))
	}
	c.airy = airy
	if height == 0 {
		return rows
	}
	if len(rows) > 0 {
		rows = append(rows, blankRow(width, 0))
		if c.airy {
			rows = append(rows, blankRow(width, 0))
		}
	}
	for y := 0; y < height; y++ {
		row := blankRow(width, 0)
		for i, part := range parts {
			x := i * (colWidth + gap)
			top := 0
			if center || len(part) < height {
				top = (height - len(part)) / 2
			}
			step := 0
			if j := y - top; j >= 0 && j < len(part) {
				copy(row.Cells[x:x+colWidth], part[j].Cells)
				step = part[j].Step
			} else if len(part) > 0 {
				step = part[0].Step
			}
			switch i {
			case 0:
				row.Step = step
			case 1:
				row.Split, row.Step2 = x, step
			default:
				row.Splits = append(row.Splits, ColumnStep{X: x, Step: step})
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (c *composer) flagBar(width, length, step int) Row {
	row := blankRow(width, step)
	colors := c.k.th.StripeBar(length)
	if len(c.k.pal.BandColors) > 0 && c.k.pal.bandPicked {
		colors = nil
		for i := 0; i < length; i++ {
			colors = append(colors, c.k.pal.BandColor(i*len(c.k.pal.BandColors)/max(length, 1)))
		}
	}
	for x := 0; x < length && x < width && x < len(colors); x++ {
		row.Cells[x] = c.bandCell(colors[x])
	}
	return row
}

func (c *composer) section(blocks []Block, width int) []Row {
	blocks = withAlign(dropBreaks(blocks), AlignLeft)
	var rows []Row
	headed := false
	for _, b := range blocks {
		var part []Row
		if b.Kind == BlockHeading && !headed {
			headed = true
			b.Level = 1
			part = append(part, c.flagBar(width, min(width, 18), b.Step), blankRow(width, b.Step))
			saved := c.titleMode
			c.titleMode = true
			part = append(part, c.heading(b, width)...)
			c.titleMode = saved
		} else {
			saved := c.k.text
			c.k.text = c.k.muted
			c.plainHeading = true
			part = c.block(b, width)
			c.plainHeading = false
			c.k.text = saved
		}
		if len(part) == 0 {
			continue
		}
		if len(rows) > 0 {
			rows = append(rows, blankRow(width, part[0].Step))
		}
		rows = append(rows, part...)
	}
	return rows
}

func (c *composer) bigText(text string, width int, scales []int, color func(x, w int) draw.Color, align Align, step int) ([]Row, bool) {
	if !c.k.g.Blocks || c.opts.Thumbnail || !c.big {
		return nil, false
	}
	plain := strings.TrimSpace(text)
	for _, scale := range scales {
		for _, font := range []*bigFont{largeFont, smallFont} {
			if !font.supports(plain) {
				continue
			}
			lines, ok := font.wrap(plain, width/max(scale, 1))
			if !ok || len(lines) > 2 {
				continue
			}
			height := len(lines) * ((font.height*scale + 1) / 2)
			if height > c.opts.Height*3/5 {
				continue
			}
			return c.renderBigLines(font, lines, scale, width, align, step, color), true
		}
	}
	return nil, false
}

func (c *composer) renderBigLines(font *bigFont, lines []string, scale, width int, align Align, step int, color func(x, w int) draw.Color) []Row {
	var rows []Row
	for i, line := range lines {
		if i > 0 {
			rows = append(rows, blankRow(width, step))
		}
		art := font.renderScaled(line, scale)
		w := len(art[0])
		x0 := alignOffset(width, w, align)
		for _, bits := range art {
			rows = append(rows, c.renderBigRow(bits, x0, w, width, step, color))
		}
	}
	return rows
}

func (c *composer) renderBigRow(bits []uint8, x0, w, width, step int, color func(x, w int) draw.Color) Row {
	row := blankRow(width, step)
	for x, half := range bits {
		if half == halfNone || x0+x >= width {
			continue
		}
		row.Cells[x0+x] = draw.Cell{Text: halfBlocks[half], Width: 1, Style: draw.Style{FG: color(x, w), BG: c.k.bg}}
	}
	return row
}

func (c *composer) statement(blocks []Block, width int, number bool) []Row {
	lead, rest, ok := Statement(blocks)
	if !ok {
		return c.stack(withAlign(blocks, AlignCenter), width)
	}
	plain := plainRuns(lead.Text)
	solid := c.k.on(theme.MDHeading1).FG
	if !number {
		solid = c.k.text.FG
		if lead.Kind == BlockHeading {
			solid = c.k.on(theme.HeadingRole(lead.Level)).FG
		}
	}
	colors := c.k.th.StripeGradient(width)
	color := func(x, w int) draw.Color {
		if number && !c.k.pal.Mono && w > 0 && len(colors) > 0 {
			return c.readable(colors[min(x*len(colors)/w, len(colors)-1)])
		}
		return solid
	}
	scales := []int{2, 1}
	if number {
		scales = []int{3, 2, 1}
	}
	rows, big := c.bigText(plain, width, scales, color, AlignCenter, lead.Step)
	if !big {
		st := draw.Style{FG: solid, BG: c.k.bg}.With(draw.Bold)
		rows = c.wrapped(c.k.runGlyphs(lead.Text, st), width, 0, AlignCenter, lead.Step)
	}
	for _, b := range withAlign(rest, AlignCenter) {
		saved := c.k.text
		c.k.text = c.k.muted
		part := c.block(b, width)
		c.k.text = saved
		if len(part) == 0 {
			continue
		}
		rows = append(rows, blankRow(width, part[0].Step))
		if big {
			rows = append(rows, blankRow(width, part[0].Step))
		}
		rows = append(rows, part...)
	}
	return rows
}

var quoteMark = []string{
	".##...##.",
	"##...##..",
	"###..###.",
	"###..###.",
}

func (c *composer) quoteMarkRows(color draw.Color, step int) []Row {
	if !c.k.g.Blocks || c.opts.Thumbnail {
		return []Row{lineRow(textGlyphs("“", draw.Style{FG: color, BG: c.k.bg}.With(draw.Bold)), len(quoteMark[0]), 0, AlignLeft, step)}
	}
	var rows []Row
	for y := 0; y < len(quoteMark); y += 2 {
		row := blankRow(len(quoteMark[0]), step)
		for x := range quoteMark[y] {
			half := uint8(halfNone)
			if quoteMark[y][x] == '#' {
				half |= halfTop
			}
			if y+1 < len(quoteMark) && quoteMark[y+1][x] == '#' {
				half |= halfBottom
			}
			if half != halfNone {
				row.Cells[x] = draw.Cell{Text: halfBlocks[half], Width: 1, Style: draw.Style{FG: color, BG: c.k.bg}}
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func (c *composer) quoteSlide(blocks []Block, width int) ([]Row, bool) {
	quote, attribution, rest, ok := QuoteParts(blocks)
	if !ok {
		return nil, false
	}
	limit := min(width, max(30, width*3/4))
	base := c.k.text.With(draw.Italic)
	if c.big && !c.opts.Thumbnail {
		base = base.With(draw.Bold)
	}
	var lines [][]glyph
	for i, para := range quote.Paras {
		if i > 0 {
			lines = append(lines, nil)
		}
		lines = append(lines, wrapGlyphs(c.k.runGlyphs(clearQuote(para), base), limit)...)
	}
	by := wrapGlyphs(c.k.runGlyphs(attribution, c.k.muted), limit)
	inner := 0
	for _, line := range append(append([][]glyph(nil), lines...), by...) {
		inner = max(inner, glyphsWidth(line))
	}
	inner = max(inner, len(quoteMark[0]))
	x0 := (width - inner) / 2
	accent := c.k.on(theme.MDBlockquoteMarker).FG
	rows := shiftRight(c.quoteMarkRows(accent, quote.Step), width, x0)
	rows = append(rows, blankRow(width, quote.Step))
	for _, line := range lines {
		rows = append(rows, shiftRight([]Row{lineRow(line, inner, 0, AlignLeft, quote.Step)}, width, x0)...)
	}
	if len(by) > 0 {
		rows = append(rows, blankRow(width, quote.Step))
		for _, line := range by {
			rows = append(rows, shiftRight([]Row{lineRow(line, inner, 0, AlignRight, quote.Step)}, width, x0)...)
		}
	}
	for _, b := range rest {
		part := c.block(b, width)
		if len(part) == 0 {
			continue
		}
		rows = append(rows, blankRow(width, part[0].Step))
		rows = append(rows, part...)
	}
	return rows, true
}

func shiftRight(rows []Row, width, x0 int) []Row {
	out := make([]Row, len(rows))
	for i, r := range rows {
		cells := make([]draw.Cell, width)
		copy(cells[min(x0, width):], r.Cells)
		out[i] = r
		out[i].Cells = cells
	}
	return out
}

func (c *composer) bleed(blocks []Block, width int) ([]Row, bool) {
	picture, rest, ok := ImageSplit(blocks)
	if !ok {
		return nil, false
	}
	pad := 2
	if c.opts.Thumbnail {
		pad = 0
	}
	text := c.stack(rest, max(1, width-2*pad))
	band := c.k.bg
	if len(text) > 0 {
		c.artRows = max(minArtRows, c.opts.Height-len(text)-2*min(pad, 1))
	} else {
		c.artRows = c.opts.Height
	}
	picture.Align = AlignCenter
	c.bare = true
	rows := c.block(picture, width)
	c.bare = false
	if len(text) == 0 {
		return rows, true
	}
	var caption []Row
	if pad > 0 {
		caption = append(caption, blankRow(width, text[0].Step))
	}
	caption = append(caption, shiftRight(text, width, pad)...)
	if pad > 0 {
		caption = append(caption, blankRow(width, text[len(text)-1].Step))
	}
	for i := range caption {
		caption[i].Fill = band
	}
	return append(rows, caption...), true
}

func (c *composer) grid(blocks []Block, width int) ([]Row, bool) {
	head, cards := Cards(blocks)
	if len(cards) == 0 {
		return nil, false
	}
	rows := c.stack(head, width)
	if len(rows) > 0 {
		rows = append(rows, blankRow(width, 0))
	}
	n := GridColumns(len(cards), width)
	gap := 2
	for n > 1 && (width-gap*(n-1))/n < 18 {
		n--
	}
	cardWidth := (width - gap*(n-1)) / n
	tint := mixTheme(c.k.bg, c.k.text.FG, 0.07)
	border := c.k.fg(theme.MDTablePipe)
	border.BG = c.k.bg
	for first := 0; first < len(cards); first += n {
		line := cards[first:min(first+n, len(cards))]
		boxes := make([][]Row, len(line))
		height := 0
		for i, card := range line {
			boxes[i] = c.card(card, cardWidth, tint)
			height = max(height, len(boxes[i]))
		}
		if first > 0 {
			rows = append(rows, blankRow(width, 0))
		}
		x0 := alignOffset(width, len(line)*cardWidth+gap*(len(line)-1), AlignCenter)
		for y := 0; y < height+2; y++ {
			row := blankRow(width, 0)
			for i, box := range boxes {
				x := x0 + i*(cardWidth+gap)
				step := 0
				if len(line[i]) > 0 {
					step = line[i][0].Step
				}
				c.cardRow(row.Cells[x:x+cardWidth], y, height, box, tint, border)
				switch i {
				case 0:
					row.Step = step
				case 1:
					row.Split, row.Step2 = x, step
				default:
					row.Splits = append(row.Splits, ColumnStep{X: x, Step: step})
				}
			}
			rows = append(rows, row)
		}
	}
	return rows, true
}

func (c *composer) card(blocks []Block, width int, tint draw.Color) []Row {
	saved := c.big
	c.big = false
	var rows []Row
	for i, b := range blocks {
		b.Align = AlignLeft
		if b.Kind == BlockList {
			for j := range b.Items {
				b.Items[j].Step = b.Step
			}
		}
		part := c.block(b, width-4)
		if len(part) == 0 {
			continue
		}
		if i > 0 {
			rows = append(rows, blankRow(width-4, b.Step))
		}
		rows = append(rows, part...)
	}
	c.big = saved
	for i := range rows {
		for x := range rows[i].Cells {
			cell := &rows[i].Cells[x]
			if cell.Width > 0 && cell.Style.BG == c.k.bg {
				cell.Style.BG = tint
			}
		}
	}
	return rows
}

func (c *composer) cardRow(cells []draw.Cell, y, height int, box []Row, tint draw.Color, border draw.Style) {
	w := len(cells)
	g := c.k.g
	inside := draw.Style{FG: c.k.text.FG, BG: tint}
	edge := border
	edge.BG = c.k.bg
	switch {
	case y == 0 || y == height+1:
		left, right := g.RoundTopLeft, g.RoundTopRight
		if y > 0 {
			left, right = g.RoundBottomLeft, g.RoundBottomRight
		}
		cells[0] = draw.Cell{Text: left, Width: 1, Style: edge}
		for x := 1; x < w-1; x++ {
			cells[x] = draw.Cell{Text: g.Horizontal, Width: 1, Style: edge}
		}
		cells[w-1] = draw.Cell{Text: right, Width: 1, Style: edge}
		return
	}
	cells[0] = draw.Cell{Text: g.Vertical, Width: 1, Style: edge}
	cells[w-1] = draw.Cell{Text: g.Vertical, Width: 1, Style: edge}
	for x := 1; x < w-1; x++ {
		cells[x] = draw.Cell{Text: " ", Width: 1, Style: inside}
	}
	if i := y - 1; i < len(box) {
		for x, cell := range box[i].Cells {
			if cell.Width > 0 && x+2 < w-1 {
				cells[x+2] = cell
				if cell.Width == 2 && x+3 < w-1 {
					cells[x+3] = draw.Cell{}
				}
			}
		}
	}
}
