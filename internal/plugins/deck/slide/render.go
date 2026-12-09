package slide

import (
	"strings"

	"mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

type Options struct {
	Width     int
	Height    int
	Theme     *theme.Theme
	Icons     icons.Set
	Meta      Meta
	Style     Style
	Thumbnail bool
	Picture   func(source string) Picture
}

type Picture struct {
	Art           *pixels.Canvas
	Width, Height int
	Problem       string
}

type Page struct {
	Width   int
	Height  int
	Rows    []Row
	Top     int
	Steps   int
	Room    int
	RoomTop int
	layer   *layer
}

const (
	maxContentWidth = 110
	splitGap        = 4
	minArtRows      = 3
)

func Render(s *Slide, o Options) *Page {
	o.Width, o.Height = max(o.Width, 1), max(o.Height, 1)
	pal := Resolve(o.Theme, o.Style)
	k := newLook(o.Theme, o.Icons, pal)
	page := &Page{Width: o.Width, Height: o.Height, Steps: max(1, s.Steps)}
	in := insetsFor(pal, k.g, o)
	inner := o
	inner.Width, inner.Height = max(1, o.Width-in.left-in.right), max(1, o.Height-in.top-in.bottom)
	if pal.Center && s.Layout == LayoutAuto {
		s = centered(s)
	}
	type attempt struct {
		margin int
		big    bool
		airy   bool
	}
	normal := max(2, inner.Width/12)
	if in.left+in.right > 0 {
		normal = max(2, inner.Width/16)
	}
	attempts := []attempt{{normal, true, true}, {normal, true, false}, {1, true, false}, {1, false, false}}
	if o.Thumbnail {
		attempts = []attempt{{1, false, false}}
	}
	var rows []Row
	for _, a := range attempts {
		c := &composer{k: k, opts: inner, big: a.big, airy: a.airy, banner: pal.Bands&BandBanner != 0}
		width := contentWidth(inner, s, a.margin)
		rows = c.slide(s, width)
		limit := inner.Height
		if a.airy {
			limit = inner.Height * 5 / 8
		}
		if !a.airy && !o.Thumbnail {
			rows = c.shrinkArt(s, width, rows, limit)
		}
		if len(rows) <= limit {
			break
		}
	}
	rows = place(rows, inner.Width)
	if s.Layout == LayoutBleed {
		rows = bleedPlace(rows, inner.Width)
	}
	page.Rows = widen(rows, in.left, o.Width)
	if o.Thumbnail && len(page.Rows) > inner.Height {
		page.Rows = page.Rows[:inner.Height]
	}
	page.Room, page.RoomTop = inner.Height, in.top
	page.Top = in.top + opticalTop(inner.Height, len(page.Rows))
	if s.Layout == LayoutBleed && len(page.Rows) >= inner.Height-1 {
		page.Top = in.top
	}
	if len(page.Rows) > inner.Height {
		page.Top = in.top
	}
	page.layer = newLayer(k, pal, o, in)
	return page
}

func bleedPlace(rows []Row, width int) []Row { return rows }

func centered(s *Slide) *Slide {
	c := *s
	c.Layout = LayoutCenter
	return &c
}

func widen(rows []Row, left, width int) []Row {
	if left == 0 && (len(rows) == 0 || len(rows[0].Cells) == width) {
		return rows
	}
	for i, r := range rows {
		cells := make([]draw.Cell, width)
		copy(cells[min(left, width):], r.Cells)
		rows[i].Cells = cells
		if r.Split > 0 {
			rows[i].Split = r.Split + left
		}
		if len(r.Splits) > 0 {
			moved := make([]ColumnStep, len(r.Splits))
			for j, sp := range r.Splits {
				moved[j] = ColumnStep{X: sp.X + left, Step: sp.Step}
			}
			rows[i].Splits = moved
		}
	}
	return rows
}

func opticalTop(height, rows int) int {
	return max(0, (height-rows)*9/20)
}

func (c *composer) shrinkArt(s *Slide, width int, rows []Row, limit int) []Row {
	target := limit - max(2, limit/8)
	for tries := 0; tries < 4 && len(rows) > target && c.artUsed > minArtRows; tries++ {
		c.artLimit = max(minArtRows, c.artUsed-(len(rows)-target))
		rows = c.slide(s, width)
	}
	return rows
}

func contentWidth(o Options, s *Slide, margin int) int {
	width := o.Width - 2*margin
	if o.Thumbnail {
		return max(width, 1)
	}
	limit := min(maxContentWidth, max(48, o.Width*3/4))
	switch s.Layout {
	case LayoutBleed:
		return max(o.Width, 1)
	case LayoutCode, LayoutSplit, LayoutColumns3, LayoutImageLeft, LayoutImageRight, LayoutGrid:
		limit = max(limit, o.Width-2*margin)
	}
	if margin == 1 {
		limit = max(limit, o.Width-2*margin)
	}
	return max(min(width, limit), 1)
}

func place(rows []Row, width int) []Row {
	left, right, ok := rowsExtent(rows)
	if !ok {
		return nil
	}
	offset := max(0, (width-(right-left))/2) - left
	out := make([]Row, len(rows))
	for i, r := range rows {
		cells := make([]draw.Cell, width)
		for x, cell := range r.Cells {
			if cell.Width == 0 {
				continue
			}
			if tx := x + offset; tx >= 0 && tx+int(cell.Width) <= width {
				cells[tx] = cell
			}
		}
		out[i] = r
		out[i].Cells = cells
		if r.Split > 0 {
			out[i].Split = r.Split + offset
		}
		if len(r.Splits) > 0 {
			out[i].Splits = make([]ColumnStep, len(r.Splits))
			for j, s := range r.Splits {
				out[i].Splits[j] = ColumnStep{X: s.X + offset, Step: s.Step}
			}
		}
	}
	return out
}

func (c *composer) slide(s *Slide, width int) []Row {
	c.bannered = false
	c.titleMode = s.Layout == LayoutTitle
	c.codeWide = s.Layout == LayoutCode
	c.artRows = max(2, c.opts.Height*3/5)
	if c.opts.Thumbnail {
		c.artRows = max(1, c.opts.Height-2)
	}
	if c.artLimit > 0 {
		c.artRows = min(c.artRows, c.artLimit)
	}
	c.artUsed = 0
	blocks := s.Blocks
	switch s.Layout {
	case LayoutTitle, LayoutCenter:
		blocks = withAlign(blocks, AlignCenter)
	}
	rows, arranged := c.arranged(s, blocks, width)
	switch {
	case s.Empty():
		rows = c.emptySlide(width)
	case arranged:
	case s.Layout == LayoutTitle:
		rows = c.titleSlide(s, blocks, width)
	default:
		rows = c.stack(blocks, width)
	}
	if notes := c.footnotes(s.Footnotes, width, 0); len(notes) > 0 {
		rows = append(append(rows, blankRow(width, 0)), notes...)
	}
	return fillRules(rows, c.k)
}

func withAlign(blocks []Block, align Align) []Block {
	out := make([]Block, len(blocks))
	for i, b := range blocks {
		b.Align = align
		out[i] = b
	}
	return out
}

func (c *composer) emptySlide(width int) []Row {
	st := c.k.muted.With(draw.Italic)
	return []Row{lineRow(textGlyphs("Empty slide", st), width, 0, AlignCenter, 0)}
}

func (c *composer) stack(blocks []Block, width int) []Row {
	var rows []Row
	afterHeading := false
	for _, b := range blocks {
		if b.Kind == BlockColumnBreak {
			continue
		}
		part := c.block(b, width)
		if len(part) == 0 {
			continue
		}
		if len(rows) > 0 {
			rows = append(rows, blankRow(width, part[0].Step))
			if c.airy && afterHeading {
				rows = append(rows, blankRow(width, part[0].Step))
			}
		}
		rows = append(rows, part...)
		afterHeading = b.Kind == BlockHeading
	}
	return rows
}

func (c *composer) titleSlide(s *Slide, blocks []Block, width int) []Row {
	var rows []Row
	banded := false
	for _, b := range blocks {
		part := c.block(b, width)
		if len(part) == 0 {
			continue
		}
		if len(rows) > 0 {
			rows = append(rows, blankRow(width, part[0].Step))
		}
		rows = append(rows, part...)
		if b.Kind == BlockHeading && b.Level == 1 && !banded {
			banded = true
			rows = append(rows, blankRow(width, b.Step))
			rows = append(rows, c.band(part, width, b.Step)...)
		}
	}
	if byline := c.byline(s); byline != "" && !c.opts.Thumbnail {
		rows = append(rows, blankRow(width, 0))
		rows = append(rows, lineRow(textGlyphs(byline, c.k.muted), width, 0, AlignCenter, 0))
	}
	return rows
}

func (c *composer) byline(s *Slide) string {
	if s.Index != 0 {
		return ""
	}
	var parts []string
	for _, p := range []string{c.opts.Meta.Author, c.opts.Meta.Date} {
		if p != "" {
			parts = append(parts, p)
		}
	}
	return strings.Join(parts, "  "+c.k.g.Separator+"  ")
}

func (c *composer) band(title []Row, width, step int) []Row {
	left, right, ok := rowsExtent(title)
	if !ok {
		return nil
	}
	bandWidth := min(width, max(right-left, min(width, 36)))
	x0 := max(0, (left+right-bandWidth)/2)
	stripes := c.k.th.Stripes()
	tall := c.k.g.Blocks && !c.opts.Thumbnail && c.opts.Height >= 26 && len(stripes) >= 2 && len(stripes) <= 8
	if !tall {
		row := blankRow(width, step)
		colors := c.k.th.StripeGradient(bandWidth)
		for x := 0; x < bandWidth && x < len(colors); x++ {
			row.Cells[x0+x] = c.bandCell(colors[x])
		}
		return []Row{row}
	}
	var rows []Row
	for i := 0; i < len(stripes); i += 2 {
		row := blankRow(width, step)
		st := draw.Style{FG: draw.FromThemeColor(stripes[i]), BG: c.k.bg}
		if i+1 < len(stripes) {
			st.BG = draw.FromThemeColor(stripes[i+1])
		}
		for x := 0; x < bandWidth; x++ {
			row.Cells[x0+x] = draw.Cell{Text: halfBlocks[halfTop], Width: 1, Style: st}
		}
		rows = append(rows, row)
	}
	return rows
}

func (c *composer) bandCell(col theme.Color) draw.Cell {
	if c.k.g.Blocks {
		return draw.Cell{Text: halfBlocks[halfTop], Width: 1, Style: draw.Style{FG: draw.FromThemeColor(col), BG: c.k.bg}}
	}
	return draw.Cell{Text: " ", Width: 1, Style: draw.Style{FG: c.k.text.FG, BG: draw.FromThemeColor(col)}}
}

func visual(b Block) bool {
	switch b.Kind {
	case BlockCode, BlockTable, BlockPixels, BlockImage:
		return true
	}
	return false
}

func splitColumns(blocks []Block) (head, left, right []Block) {
	i := 0
	for i < len(blocks) && blocks[i].Kind == BlockHeading {
		i++
	}
	head, rest := blocks[:i], blocks[i:]
	for j, b := range rest {
		if b.Kind == BlockColumnBreak {
			return head, rest[:j], rest[j+1:]
		}
	}
	for j, b := range rest {
		if visual(b) && j > 0 {
			return head, rest[:j], rest[j:]
		}
	}
	half := (len(rest) + 1) / 2
	return head, rest[:half], rest[half:]
}

func (c *composer) split(blocks []Block, width int) []Row {
	head, left, right := splitColumns(blocks)
	rows := c.stack(head, width)
	columnWidth := (width - splitGap) / 2
	l := fillRules(c.stack(left, columnWidth), c.k)
	r := fillRules(c.stack(right, columnWidth), c.k)
	height := max(len(l), len(r))
	if height == 0 {
		return rows
	}
	if len(rows) > 0 {
		rows = append(rows, blankRow(width, 0))
	}
	lTop, rTop := (height-len(l))/2, (height-len(r))/2
	for y := 0; y < height; y++ {
		row := blankRow(width, 0)
		row.Split = columnWidth + splitGap
		if i := y - lTop; i >= 0 && i < len(l) {
			copy(row.Cells, l[i].Cells)
			row.Step = l[i].Step
		}
		if i := y - rTop; i >= 0 && i < len(r) {
			copy(row.Cells[row.Split:], r[i].Cells)
			row.Step2 = r[i].Step
		}
		rows = append(rows, row)
	}
	return rows
}

func fillRules(rows []Row, k *look) []Row {
	left, right, ok := rowsExtent(rows)
	if !ok && len(rows) > 0 {
		left, right = 0, len(rows[0].Cells)
	}
	st := k.fg(theme.MDHorizontalRule)
	for i := range rows {
		if !rows[i].rule {
			continue
		}
		rows[i].rule = false
		if right-left < 8 {
			left, right = 0, len(rows[i].Cells)
		}
		for x := left; x < right && x < len(rows[i].Cells); x++ {
			rows[i].Cells[x] = draw.Cell{Text: k.g.Rule, Width: 1, Style: st}
		}
	}
	return rows
}

func (p *Page) room() int {
	if p.Room <= 0 {
		return p.Height
	}
	return p.Room
}

func (p *Page) MaxScroll() int { return max(0, len(p.Rows)-p.room()) }

func (p *Page) View() int { return p.room() }

func (p *Page) visible(row Row, x, step int) bool {
	for i := len(row.Splits) - 1; i >= 0; i-- {
		if x >= row.Splits[i].X {
			return row.Splits[i].Step <= step
		}
	}
	if row.Split > 0 && x >= row.Split {
		return row.Step2 <= step
	}
	return row.Step <= step
}

func (p *Page) content(x, y, step, scroll int) (draw.Cell, *Row, bool) {
	if y < p.RoomTop || y >= p.RoomTop+p.room() {
		return draw.Cell{}, nil, false
	}
	i := y - p.Top + min(max(scroll, 0), p.MaxScroll())
	if i < 0 || i >= len(p.Rows) || x < 0 || x >= p.Width {
		return draw.Cell{}, nil, false
	}
	row := &p.Rows[i]
	if x >= len(row.Cells) {
		return draw.Cell{}, row, false
	}
	cell := row.Cells[x]
	if cell.Width == 0 || !p.visible(*row, x, step) {
		return draw.Cell{}, row, false
	}
	if row.focus != nil {
		cell.Style = row.focus.restyle(cell.Style, step)
	}
	return cell, row, true
}

func (p *Page) Cell(x, y, step, scroll int) (draw.Cell, bool) {
	if x < 0 || x >= p.Width || y < 0 || y >= p.Height {
		return draw.Cell{}, false
	}
	cell, row, ok := p.content(x, y, step, scroll)
	if p.layer == nil {
		return cell, ok
	}
	if !ok && row != nil && x > 0 && x-1 < len(row.Cells) && row.Cells[x-1].Width == 2 && p.visible(*row, x-1, step) {
		return draw.Cell{}, true
	}
	return p.layer.compose(x, y, cell, row, ok), true
}

func (p *Page) Painted() bool { return p.layer != nil }

func (p *Page) Surface(y int) draw.Style {
	if p.layer == nil {
		return draw.Style{}
	}
	return p.layer.surface(y)
}

func (p *Page) Draw(c draw.Canvas, step, scroll int) {
	p.DrawStyled(c, step, scroll, nil)
}

func (p *Page) DrawStyled(c draw.Canvas, step, scroll int, restyle func(x int, st draw.Style) draw.Style) {
	for y := 0; y < p.Height; y++ {
		for x := 0; x < p.Width; x++ {
			cell, ok := p.Cell(x, y, step, scroll)
			if !ok || cell.Width == 0 {
				continue
			}
			st := cell.Style
			if restyle != nil {
				st = restyle(x, st)
			}
			c.Set(x, y, cell.Text, int(cell.Width), st)
		}
	}
}

func (p *Page) Text(step int) string {
	var b strings.Builder
	for i, row := range p.Rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		var line strings.Builder
		for x, cell := range row.Cells {
			switch {
			case cell.Width == 0 && x > 0 && row.Cells[x-1].Width == 2:
			case cell.Width == 0 || !p.visible(row, x, step):
				line.WriteByte(' ')
			default:
				line.WriteString(cell.Text)
			}
		}
		b.WriteString(strings.TrimRight(line.String(), " "))
	}
	return b.String()
}
