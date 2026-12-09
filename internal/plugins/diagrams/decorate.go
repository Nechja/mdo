package diagrams

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/diagram"
	"mdoffice/internal/core/diagram/graph"
	"mdoffice/internal/core/diagram/render"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	maxDecoratedLines = 1200
	previewMaxColumns = 96
	previewGap        = 4
	previewMinColumns = 24
	gutterGuess       = 8
	hoverMaxRows      = 60
	hoverMaxColumns   = 140
)

type decoratedBlock struct {
	start, end int
	lines      []plugin.LineDecorations
}

type decorCache struct {
	version uint64
	icons   string
	theme   string
	width   int
	blocks  []*decoratedBlock
}

func (c *decorCache) find(line int) *decoratedBlock {
	for _, b := range c.blocks {
		if line >= b.start && line <= b.end {
			return b
		}
	}
	return nil
}

func isMermaidFence(s markdown.State) bool {
	return s.Mode() == markdown.ModeFence && strings.EqualFold(s.Lang(), diagram.Language)
}

func insideMermaidFence(md *markdown.Cache, line int) bool {
	if start := md.StartState(line); start.Mode() == markdown.ModeFence {
		return isMermaidFence(start)
	}
	return isMermaidFence(md.EndState(line))
}

func (p *Plugin) ascii() bool { return p.h.Icons().Kind() == icons.KindASCII }

func (p *Plugin) decorCacheFor(d plugin.Document) *decorCache {
	version, iconKind, themeID, width := d.Buffer().Version(), p.h.Icons().Kind(), p.h.Theme().ID, screenWidth(p.h)
	cache := p.decor[d.ID()]
	if cache == nil || cache.version != version || cache.icons != iconKind || cache.theme != themeID || cache.width != width {
		cache = &decorCache{version: version, icons: iconKind, theme: themeID, width: width}
		p.decor[d.ID()] = cache
	}
	return cache
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	md := d.Markdown()
	if md == nil || line < 0 || line >= d.Buffer().LineCount() || !insideMermaidFence(md, line) {
		return plugin.LineDecorations{}
	}
	cache := p.decorCacheFor(d)
	block := cache.find(line)
	if block == nil {
		block = p.decorateBlockAround(d, md, line)
		cache.blocks = append(cache.blocks, block)
	}
	if line-block.start >= len(block.lines) {
		return plugin.LineDecorations{}
	}
	return block.lines[line-block.start]
}

func fenceExtent(d plugin.Document, md *markdown.Cache, line int) (start, end int) {
	start, end = line, line
	for start > 0 && md.StartState(start).Mode() == markdown.ModeFence && line-start < maxDecoratedLines {
		start--
	}
	last := d.Buffer().LineCount() - 1
	for end < last && md.StartState(end+1).Mode() == markdown.ModeFence && end-line < maxDecoratedLines {
		end++
	}
	return start, end
}

func (p *Plugin) decorateBlockAround(d plugin.Document, md *markdown.Cache, line int) *decoratedBlock {
	start, end := fenceExtent(d, md, line)
	block := &decoratedBlock{start: start, end: end}
	if end-start >= maxDecoratedLines {
		return block
	}
	lines := make([]string, end-start+1)
	for i := range lines {
		lines[i] = d.Buffer().Line(start + i)
	}
	blocks := diagram.FindBlocks(lines)
	if len(blocks) == 0 || blocks[0].Start != 0 {
		return block
	}
	block.lines = p.blockDecorations(d.ID(), start, lines, blocks[0])
	return block
}

func (p *Plugin) previewWidth(column int) int {
	width, _ := p.h.ScreenSize()
	left := gutterGuess
	if !p.h.ZenMode() {
		left += width / 5
	}
	return max(previewMinColumns, min(previewMaxColumns, width-left-column-2))
}

func screenWidth(h plugin.Host) int {
	width, _ := h.ScreenSize()
	return width
}

func (p *Plugin) blockDecorations(doc, start int, lines []string, b diagram.Block) []plugin.LineDecorations {
	out := make([]plugin.LineDecorations, len(lines))
	body := b.Body(lines)
	rows := p.previewRows(lines, b)
	column := previewColumn(lines, rows)
	shown, current := p.previewFor(doc, start, body, p.previewWidth(column), rows)
	if shown.full == nil {
		out[0].EndOfLine = []plugin.Annotation{{Text: "drawing" + p.ellipsis(), Role: theme.TextMuted}}
	}
	for i, text := range body {
		raw := lines[i+1]
		strip := len(raw) - len(text)
		for _, t := range highlightLine(text) {
			out[i+1].Spans = append(out[i+1].Spans, plugin.SpanDecoration{
				Start: strip + t.start, End: strip + t.end, Role: t.role, Priority: plugin.LayerMarkup + 1,
			})
		}
	}
	if shown.full == nil {
		return out
	}
	found := problems(shown.full.diagram)
	out[0].EndOfLine = []plugin.Annotation{p.fenceAnnotation(shown.full, len(found))}
	if !current {
		out[0].EndOfLine = append(out[0].EndOfLine, plugin.Annotation{Text: " " + p.dot() + " drawing" + p.ellipsis(), Role: theme.TextMuted, Joined: true})
	}
	if current {
		for _, problem := range found {
			p.markProblem(out, lines, body, problem)
		}
	}
	if len(found) == 0 && p.previews {
		p.addPreview(out, lines, column, shown.fitted)
	}
	return out
}

func previewColumn(lines []string, rows int) int {
	column := 0
	for i := range min(rows, len(lines)-1) {
		column = max(column, draw.TextWidth(lines[i+1]))
	}
	return column + previewGap
}

func (p *Plugin) editHint() string {
	if keys := p.h.CommandKeys(editCommand); keys != "" {
		return " " + p.dot() + " " + keys + " to edit"
	}
	return ""
}

func (p *Plugin) dot() string {
	if p.ascii() {
		return "-"
	}
	return "·"
}

func (p *Plugin) fenceAnnotation(pic *picture, count int) plugin.Annotation {
	if count > 0 {
		return plugin.Annotation{Text: plural(count, "problem") + p.editHint(), Role: theme.GutterError}
	}
	text := strings.ReplaceAll(describe(pic), "·", p.dot()) + p.editHint()
	if notes := pic.scene.Notes; len(notes) > 0 {
		text += " " + p.dot() + " " + notes[0]
	}
	return plugin.Annotation{Text: text, Role: theme.TextMuted}
}

func (p *Plugin) markProblem(out []plugin.LineDecorations, lines, body []string, problem graph.Problem) {
	index := problem.Line + 1
	if problem.Line < 0 || index >= len(out) || problem.Line >= len(body) {
		index = 0
	}
	start, end := 0, len(lines[index])
	if index > 0 {
		strip := len(lines[index]) - len(body[index-1])
		start = strip + strings.IndexFunc(body[index-1], func(r rune) bool { return r != ' ' && r != '\t' })
		if problem.Column > 0 && strip+problem.Column-1 < end {
			start = strip + problem.Column - 1
		}
		start = max(0, min(start, end))
	}
	out[index].Spans = append(out[index].Spans, plugin.SpanDecoration{Start: start, End: end, Role: theme.DiagError, Priority: plugin.LayerError})
	if index == 0 {
		return
	}
	if len(out[index].Gutter) > 0 {
		return
	}
	out[index].EndOfLine = []plugin.Annotation{{Text: problem.Message, Role: theme.GutterError}}
	out[index].Gutter = []plugin.GutterMark{{Glyph: p.h.Icons().Glyph(icons.Error), Role: theme.GutterError}}
}

func (p *Plugin) previewRows(lines []string, b diagram.Block) int {
	rows := len(lines) - 1
	for i := 1; i < len(lines); i++ {
		if strings.ContainsRune(lines[i], '\t') {
			return i - 1
		}
	}
	return rows
}

func cellRuns(row []render.Cell, pal *palette) []plugin.Annotation {
	var runs []plugin.Annotation
	var previous draw.Style
	for i, cell := range row {
		if cell.Width == 0 && cell.Text == "" {
			continue
		}
		text := cell.Text
		if text == "" {
			text = " "
		}
		st := pal.style(cell)
		if cell.Ink == render.InkNone && !cell.Filled {
			st = draw.Style{}
		}
		if i > 0 && len(runs) > 0 && st == previous {
			runs[len(runs)-1].Text += text
			continue
		}
		style := st
		runs = append(runs, plugin.Annotation{Text: text, Style: &style, Joined: true})
		previous = st
	}
	return runs
}

func trimRow(row []render.Cell, width int) []render.Cell {
	end := min(len(row), width)
	for end > 0 && row[end-1].Ink == render.InkNone && !row[end-1].Filled {
		end--
	}
	return row[:end]
}

func (p *Plugin) addPreview(out []plugin.LineDecorations, lines []string, column int, pic *picture) {
	rows := len(lines) - 1
	for i := 1; i < len(lines); i++ {
		if strings.ContainsRune(lines[i], '\t') {
			rows = i - 1
			break
		}
	}
	if rows < 1 || pic == nil {
		return
	}
	width := p.previewWidth(column)
	cells := pic.cells
	if len(cells) == 0 {
		return
	}
	shown := cells
	more := 0
	if len(cells) > rows {
		shown, more = cells[:max(0, rows-1)], len(cells)-max(0, rows-1)
	}
	pal := newPalette(p.h.Theme(), theme.EditorBG, false)
	for i, row := range shown {
		runs := cellRuns(trimRow(row, width), pal)
		if len(runs) == 0 {
			continue
		}
		pad := strings.Repeat(" ", column-draw.TextWidth(lines[i+1]))
		out[i+1].EndOfLine = append(out[i+1].EndOfLine, plugin.Annotation{Text: pad, Style: &draw.Style{}})
		out[i+1].EndOfLine = append(out[i+1].EndOfLine, runs...)
	}
	if more > 0 {
		at := len(shown) + 1
		pad := strings.Repeat(" ", column-draw.TextWidth(lines[at]))
		note := p.morePreview(more)
		out[at].EndOfLine = append(out[at].EndOfLine, plugin.Annotation{Text: pad, Style: &draw.Style{}}, plugin.Annotation{Text: note, Role: theme.TextMuted, Joined: true})
	}
}

func (p *Plugin) morePreview(more int) string {
	text := p.ellipsis() + " +" + plural(more, "row")
	if keys := p.h.CommandKeys(editCommand); keys != "" {
		text += " " + p.dot() + " " + keys + " shows it all"
	}
	return text
}

func (p *Plugin) ellipsis() string {
	if p.ascii() {
		return "..."
	}
	return "⋯"
}

func (p *Plugin) hover(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
	md := d.Markdown()
	if md == nil || pos.Line < 0 || pos.Line >= d.Buffer().LineCount() || !insideMermaidFence(md, pos.Line) {
		return plugin.Hover{}, false
	}
	lines := documentLines(d)
	blocks := diagram.FindBlocks(lines)
	index, ok := blockContaining(blocks, pos.Line)
	if !ok {
		return plugin.Hover{}, false
	}
	b := blocks[index]
	pic := p.pictures.get(b.Body(lines), p.ascii())
	rich := make([]plugin.HoverLine, 0, min(len(pic.cells), hoverMaxRows))
	for _, row := range pic.cells[:min(len(pic.cells), hoverMaxRows)] {
		rich = append(rich, hoverLine(trimRow(row, hoverMaxColumns)))
	}
	if len(rich) == 0 {
		return plugin.Hover{}, false
	}
	return plugin.Hover{
		Range: buffer.Range{Start: buffer.Pos{Line: b.Start}, End: buffer.Pos{Line: b.End}},
		Title: describe(pic), Rich: rich,
	}, true
}

func hoverLine(row []render.Cell) plugin.HoverLine {
	var line plugin.HoverLine
	for _, cell := range row {
		if cell.Width == 0 && cell.Text == "" {
			continue
		}
		text := cell.Text
		if text == "" {
			text = " "
		}
		r, known := inkTable[cell.Ink]
		span := plugin.HoverSpan{Text: text, Role: r.role, HasRole: known && cell.Ink != render.InkNone, Attr: r.attr}
		if n := len(line); n > 0 && line[n-1].Role == span.Role && line[n-1].HasRole == span.HasRole && line[n-1].Attr == span.Attr {
			line[n-1].Text += text
			continue
		}
		line = append(line, span)
	}
	if len(line) == 0 {
		line = append(line, plugin.HoverSpan{Text: " "})
	}
	return line
}
