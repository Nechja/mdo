package testplugin

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	misspelledWord    = "teh"
	misspelledFix     = "the"
	highlightedWord   = "TODO"
	annotatedWord     = "FIXME"
	annotationText    = "needs fixing"
	inlineHintAnchor  = "sum("
	inlineHintText    = "values: "
	wholeLineMarker   = "%%"
	gutterGlyph       = "!"
	repeatedWordPair  = "very very"
	grammarAnnotation = "repeated word"
)

type misspelling struct {
	line, start, end int
	suggestion       string
}

func (p *Plugin) registerDecorations() {
	p.h.AddDecorator(spellingSquiggles)
	p.h.AddDecorator(todoHighlights)
	p.h.AddDecorator(inlineHints)
	p.h.AddDecorator(fixmeAnnotations)
	p.h.AddDecorator(wholeLineHighlights)
	p.h.AddDecorator(p.grammarSquiggles)
}

func wordStarts(line, word string) []int {
	var starts []int
	for from := 0; ; {
		i := strings.Index(line[from:], word)
		if i < 0 {
			return starts
		}
		starts = append(starts, from+i)
		from += i + len(word)
	}
}

func misspellingsOn(d plugin.Document, line int) []misspelling {
	var found []misspelling
	for _, start := range wordStarts(d.Buffer().Line(line), misspelledWord) {
		found = append(found, misspelling{line: line, start: start, end: start + len(misspelledWord), suggestion: misspelledFix})
	}
	return found
}

func misspellingAt(d plugin.Document, pos buffer.Pos) (misspelling, bool) {
	for _, m := range misspellingsOn(d, pos.Line) {
		if pos.Col >= m.start && pos.Col < m.end {
			return m, true
		}
	}
	return misspelling{}, false
}

func (m misspelling) textRange() buffer.Range {
	return buffer.Range{Start: buffer.Pos{Line: m.line, Col: m.start}, End: buffer.Pos{Line: m.line, Col: m.end}}
}

func (p *Plugin) fixMisspelling(d plugin.Document, m misspelling) {
	p.report("Fix spelling", d.Apply([]buffer.Edit{{Range: m.textRange(), Text: m.suggestion}}))
}

func spellingSquiggles(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	for _, m := range misspellingsOn(d, line) {
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: m.start, End: m.end, Role: theme.DiagSpelling, Tag: m})
	}
	return out
}

var todoStyle = draw.Style{FG: draw.RGB(0, 0, 0), BG: draw.RGB(255, 200, 0), Attr: draw.Bold}

func todoHighlights(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	for _, start := range wordStarts(d.Buffer().Line(line), highlightedWord) {
		out.Spans = append(out.Spans, plugin.SpanDecoration{Start: start, End: start + len(highlightedWord), Style: &todoStyle, Priority: 10})
	}
	return out
}

func inlineHints(d plugin.Document, line int) plugin.LineDecorations {
	var out plugin.LineDecorations
	for _, start := range wordStarts(d.Buffer().Line(line), inlineHintAnchor) {
		out.Inline = append(out.Inline, plugin.InlineText{Col: start + len(inlineHintAnchor), Text: inlineHintText, Role: theme.TextMuted})
	}
	return out
}

func fixmeAnnotations(d plugin.Document, line int) plugin.LineDecorations {
	if !strings.Contains(d.Buffer().Line(line), annotatedWord) {
		return plugin.LineDecorations{}
	}
	return plugin.LineDecorations{
		EndOfLine: []plugin.Annotation{{Text: annotationText, Role: theme.DiagWarning}},
		Gutter:    []plugin.GutterMark{{Glyph: gutterGlyph, Role: theme.GutterWarning}},
	}
}

var wholeLineStyle = draw.Style{BG: draw.RGB(40, 60, 120)}

func wholeLineHighlights(d plugin.Document, line int) plugin.LineDecorations {
	text := d.Buffer().Line(line)
	if !strings.HasPrefix(text, wholeLineMarker) {
		return plugin.LineDecorations{}
	}
	return plugin.LineDecorations{Spans: []plugin.SpanDecoration{{Start: 0, End: len(text), Style: &wholeLineStyle, Priority: -10}}}
}
