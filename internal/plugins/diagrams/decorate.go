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
)

const (
	maxDecoratedLines = 1200
	previewMaxRows    = 40
	previewIndent     = 2
	hoverMaxRows      = 60
	hoverMaxColumns   = 140
)

type decoratedBlock struct {
	start, end int
	hash       uint64
	lines      []plugin.LineDecorations
}

type decorCache struct {
	version  uint64
	icons    string
	theme    string
	blocks   []*decoratedBlock
	previous map[reuseKey]*decoratedBlock
}

type reuseKey struct {
	start int
	hash  uint64
}

const staleLimit = 64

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
	version, iconKind, themeID := d.Buffer().Version(), p.h.Icons().Kind(), p.h.Theme().ID
	cache := p.decor[d.ID()]
	if cache == nil || cache.version != version || cache.icons != iconKind || cache.theme != themeID {
		next := &decorCache{version: version, icons: iconKind, theme: themeID, previous: map[reuseKey]*decoratedBlock{}}
		if cache != nil && cache.icons == iconKind && cache.theme == themeID {
			for _, b := range cache.blocks {
				next.previous[reuseKey{b.start, b.hash}] = b
			}
		}
		cache = next
		p.decor[d.ID()] = cache
		if len(p.stale) > staleLimit {
			p.pruneStale(d.ID(), blockStarts(d))
		}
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
		block = p.decorateBlockAround(d, md, line, cache.previous)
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

func (p *Plugin) decorateBlockAround(d plugin.Document, md *markdown.Cache, line int, previous map[reuseKey]*decoratedBlock) *decoratedBlock {
	start, end := fenceExtent(d, md, line)
	block := &decoratedBlock{start: start, end: end}
	if end-start >= maxDecoratedLines {
		return block
	}
	lines := make([]string, end-start+1)
	for i := range lines {
		lines[i] = d.Buffer().Line(start + i)
	}
	block.hash = bodyHash(lines)
	if old, ok := previous[reuseKey{start, block.hash}]; ok && old.end == end {
		return old
	}
	blocks := diagram.FindBlocks(lines)
	if len(blocks) == 0 || blocks[0].Start != 0 {
		return block
	}
	block.lines = p.blockDecorations(d, start, lines, blocks[0])
	return block
}

func (p *Plugin) blockDecorations(d plugin.Document, start int, lines []string, b diagram.Block) []plugin.LineDecorations {
	out := make([]plugin.LineDecorations, len(lines))
	body := b.Body(lines)
	shown, current := p.previewFor(d.ID(), start, body, 0, 0)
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
	if len(found) == 0 && p.previews && b.Closed && b.End < len(out) {
		at := b.End
		out[at].Blocks = append(out[at].Blocks, p.previewBlock(d, start, body))
	}
	return out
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

func trimRow(row []render.Cell, width int) []render.Cell {
	end := min(len(row), width)
	for end > 0 && row[end-1].Ink == render.InkNone && !row[end-1].Filled {
		end--
	}
	return row[:end]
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
	shown, _ := p.previewFor(d.ID(), b.Start, b.Body(lines), 0, 0)
	pic := shown.full
	if pic == nil {
		return plugin.Hover{}, false
	}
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

func blockStarts(d plugin.Document) []int {
	var starts []int
	for _, b := range diagram.FindBlocks(documentLines(d)) {
		starts = append(starts, b.Start)
	}
	return starts
}
