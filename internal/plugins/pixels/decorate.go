package pixels

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/markdown"
	px "mdoffice/internal/core/pixels"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	maxDecoratedLines = 1200
	thumbMaxColumns   = 64
	thumbMaxRows      = 8
	thumbMaxZoom      = 4
)

type decoratedBlock struct {
	start, end int
	lines      []plugin.LineDecorations
}

type decorCache struct {
	version uint64
	icons   string
	theme   string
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

func isPixelsFence(s markdown.State) bool {
	return s.Mode() == markdown.ModeFence && strings.EqualFold(s.Lang(), px.BlockLanguage)
}

func insidePixelsFence(md *markdown.Cache, line int) bool {
	if start := md.StartState(line); start.Mode() == markdown.ModeFence {
		return isPixelsFence(start)
	}
	return isPixelsFence(md.EndState(line))
}

func (p *Plugin) decorCacheFor(d plugin.Document) *decorCache {
	version, iconKind, themeID := d.Buffer().Version(), p.h.Icons().Kind(), p.h.Theme().ID
	cache := p.decor[d.ID()]
	if cache == nil || cache.version != version || cache.icons != iconKind || cache.theme != themeID {
		cache = &decorCache{version: version, icons: iconKind, theme: themeID}
		p.decor[d.ID()] = cache
	}
	return cache
}

func (p *Plugin) decorate(d plugin.Document, line int) plugin.LineDecorations {
	md := d.Markdown()
	if !p.decorations || md == nil || line < 0 || line >= d.Buffer().LineCount() || !insidePixelsFence(md, line) {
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
	blocks := px.FindBlocks(lines)
	if len(blocks) == 0 || blocks[0].Start != 0 {
		return block
	}
	block.lines = p.blockDecorations(d, start, lines, blocks[0])
	return block
}

func (p *Plugin) blockDecorations(d plugin.Document, start int, lines []string, b px.Block) []plugin.LineDecorations {
	out := make([]plugin.LineDecorations, len(lines))
	body := b.Body(lines)
	canvas, err := px.ParseLines(body)
	problems, _ := err.(px.ParseErrors)
	out[0].EndOfLine = []plugin.Annotation{p.fenceAnnotation(canvas, len(problems))}
	colours := map[rune]px.RGB{}
	for _, entry := range canvas.Palette() {
		if !entry.Transparent {
			colours[entry.Key] = entry.Colour
		}
	}
	minimum := p.h.Theme().MinContrast(theme.TierBody)
	inRows := false
	for i, text := range body {
		raw := lines[i+1]
		strip := len(raw) - len(text)
		switch {
		case inRows:
			out[i+1].Spans = rowSpans(text, strip, colours, minimum)
		case isSeparatorLine(text):
			inRows = true
		default:
			out[i+1].Spans = swatchSpans(text, strip, minimum)
		}
	}
	for _, problem := range problems {
		p.markProblem(out, lines, body, problem)
	}
	if len(problems) == 0 && b.Closed && b.End < len(out) {
		out[b.End].Blocks = []plugin.Block{p.thumbnailBlock(d, start, b.Indent, canvas)}
	}
	return out
}

func (p *Plugin) thumbnailBlock(d plugin.Document, start, indent int, c *px.Canvas) plugin.Block {
	asciiOnly := p.h.Icons().Kind() == icons.KindASCII
	sized := map[int][][]px.Cell{}
	cellsFor := func(width int) [][]px.Cell {
		if cells, ok := sized[width]; ok {
			return cells
		}
		cells := px.Thumbnail(c, min(thumbMaxColumns, width-indent, c.Width()*thumbMaxZoom), min(thumbMaxRows, (c.Height()*thumbMaxZoom+1)/2))
		if !anyPainted(cells) {
			cells = nil
		}
		sized[width] = cells
		return cells
	}
	return plugin.Block{
		Height: len(cellsFor(thumbMaxColumns + indent)),
		Rows:   func(width int) int { return len(cellsFor(width)) },
		Draw: func(canvas draw.Canvas, firstRow int) {
			cells := cellsFor(canvas.Width())
			for y := 0; y < canvas.Height() && firstRow+y < len(cells); y++ {
				row := cells[firstRow+y]
				if asciiOnly {
					row = blockCells(row)
				}
				drawThumbnailRow(canvas, indent, y, row)
			}
		},
		Mouse: func(e plugin.MouseEvent, row int) bool {
			if e.Action != draw.MousePress || e.Button != draw.ButtonLeft {
				return e.Action != draw.MouseWheel
			}
			if e.Clicks >= 2 {
				p.openBlockAt(d, start)
				return true
			}
			if keys := p.h.CommandKeys(editCommand); keys != "" {
				p.h.SetStatusMessage("Double-click the picture or press " + keys + " to paint it")
			} else {
				p.h.SetStatusMessage("Double-click the picture to paint it")
			}
			return true
		},
	}
}

func anyPainted(cells [][]px.Cell) bool {
	for _, row := range cells {
		for _, cell := range row {
			if cell.FG.Set || cell.BG.Set {
				return true
			}
		}
	}
	return false
}

func drawThumbnailRow(canvas draw.Canvas, x, y int, row []px.Cell) {
	for i, cell := range row {
		if !cell.FG.Set && !cell.BG.Set {
			continue
		}
		st := canvas.Get(x+i, y).Style
		if cell.FG.Set {
			st.FG = rgb(cell.FG.RGB)
		}
		if cell.BG.Set {
			st.BG = rgb(cell.BG.RGB)
		}
		canvas.Set(x+i, y, string(cell.Rune), 1, st)
	}
}

func (p *Plugin) openBlockAt(d plugin.Document, start int) {
	lines := documentLines(d)
	for _, b := range px.FindBlocks(lines) {
		if b.Start == start {
			p.openBlock(d, lines, b)
			return
		}
	}
}

func blockCells(row []px.Cell) []px.Cell {
	flat := make([]px.Cell, len(row))
	for i, cell := range row {
		upper := cell.BG
		if cell.Rune != ' ' && cell.FG.Set {
			upper = cell.FG
		}
		flat[i] = px.Cell{Rune: ' ', BG: upper}
	}
	return flat
}

func (p *Plugin) fenceAnnotation(c *px.Canvas, problems int) plugin.Annotation {
	if problems > 0 {
		text := plural(problems, "problem")
		if keys := p.h.CommandKeys(editCommand); keys != "" {
			text += " " + p.h.Icons().Glyph(icons.Separator) + " " + keys + " to fix"
		}
		return plugin.Annotation{Text: text, Role: theme.GutterError}
	}
	text := p.describeCanvas(c)
	if keys := p.h.CommandKeys(editCommand); keys != "" {
		text += " " + p.h.Icons().Glyph(icons.Separator) + " " + keys + " to paint"
	}
	return plugin.Annotation{Text: text, Role: theme.TextMuted}
}

func isSeparatorLine(text string) bool {
	trimmed := strings.TrimRight(text, " \t\r")
	return len(trimmed) >= 3 && strings.Trim(trimmed, "-") == ""
}

const softLabel = 0.72

func contrastOf(a, b px.RGB) float64 {
	return theme.Contrast(theme.RGB(a.R, a.G, a.B), theme.RGB(b.R, b.G, b.B))
}

func contrastOn(colour px.RGB, minimum float64) px.RGB {
	black, white := px.RGB{}, px.RGB{R: 0xFF, G: 0xFF, B: 0xFF}
	toward, away := white, black
	if luminance(colour) > 0.45 {
		toward, away = black, white
	}
	if contrastOf(colour, away) > contrastOf(colour, toward) {
		toward = away
	}
	for amount := softLabel; amount < 1; amount += 0.02 {
		if label := colour.Blend(toward, amount); contrastOf(colour, label) >= minimum {
			return label
		}
	}
	return toward
}

func luminance(c px.RGB) float64 {
	return (0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)) / 255
}

func rgb(c px.RGB) draw.Color { return draw.RGB(c.R, c.G, c.B) }

func swatchStyle(colour px.RGB, minimum float64) *draw.Style {
	return &draw.Style{FG: rgb(contrastOn(colour, minimum)), BG: rgb(colour)}
}

func swatchSpans(text string, strip int, minimum float64) []plugin.SpanDecoration {
	if !strings.HasPrefix(text, " ") && !strings.HasPrefix(text, "\t") {
		return nil
	}
	hash := strings.IndexByte(text, '#')
	if hash < 0 {
		return nil
	}
	end := hash
	for end < len(text) && text[end] != ' ' && text[end] != '\t' {
		end++
	}
	colour, err := px.ParseHex(text[hash:end])
	if err != nil {
		return nil
	}
	return []plugin.SpanDecoration{{Start: strip + hash, End: strip + end, Style: swatchStyle(colour, minimum), Priority: plugin.LayerSwatch}}
}

func rowSpans(text string, strip int, colours map[rune]px.RGB, minimum float64) []plugin.SpanDecoration {
	var spans []plugin.SpanDecoration
	var current px.RGB
	open := false
	for offset, key := range text {
		colour, painted := colours[key]
		if open && painted && colour == current {
			spans[len(spans)-1].End = strip + offset + utf8.RuneLen(key)
			continue
		}
		open = painted
		if painted {
			current = colour
			spans = append(spans, plugin.SpanDecoration{
				Start: strip + offset, End: strip + offset + utf8.RuneLen(key), Style: swatchStyle(colour, minimum), Priority: plugin.LayerSwatch,
			})
		}
	}
	return spans
}

func problemLine(problem px.ParseError, lineCount, bodyCount int) int {
	if problem.Line < 1 || problem.Line >= lineCount || problem.Line-1 >= bodyCount {
		return 0
	}
	return problem.Line
}

func problemSpan(raw, text string, column int) (start, end int) {
	strip := len(raw) - len(text)
	position := 0
	for offset, r := range text {
		position++
		if position == column {
			return strip + offset, strip + offset + utf8.RuneLen(r)
		}
	}
	return 0, len(raw)
}

func (p *Plugin) markProblem(out []plugin.LineDecorations, lines, body []string, problem px.ParseError) {
	index := problemLine(problem, len(out), len(body))
	start, end := 0, len(lines[index])
	if index > 0 && problem.Column > 0 {
		start, end = problemSpan(lines[index], body[index-1], problem.Column)
	}
	out[index].Spans = append(out[index].Spans, plugin.SpanDecoration{Start: start, End: end, Role: theme.DiagError, Priority: plugin.LayerError})
	if index == 0 {
		return
	}
	if len(out[index].Gutter) > 0 {
		out[index].EndOfLine[0].Text = moreProblems(out[index].EndOfLine[0].Text)
		return
	}
	out[index].EndOfLine = []plugin.Annotation{{Text: problem.Message, Role: theme.GutterError}}
	out[index].Gutter = []plugin.GutterMark{{Glyph: p.h.Icons().Glyph(icons.Error), Role: theme.GutterError}}
}

func moreProblems(text string) string {
	message, count := text, 1
	if open := strings.LastIndex(text, " (+"); open >= 0 && strings.HasSuffix(text, " more)") {
		fmt.Sscanf(text[open:], " (+%d more)", &count)
		message, count = text[:open], count+1
	}
	return fmt.Sprintf("%s (+%d more)", message, count)
}

func hexLabel(c px.RGB) string { return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B) }
