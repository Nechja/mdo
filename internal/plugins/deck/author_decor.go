package deck

import (
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/plugins/deck/slide"
)

func (st *docState) clearlyDeck() bool {
	return markdown.ClearlyDeck(st.lines, st.slides, st.presented)
}

func inFence(d plugin.Document, line int) bool {
	switch d.Markdown().Info(line).Block {
	case markdown.BlockCode, markdown.BlockFence:
		return true
	}
	return false
}

func (st *docState) onSlide(line int) bool {
	return len(st.slides) > 0 && line >= st.slides[0].First
}

func insideComment(d plugin.Document, line int, text string) bool {
	first := directiveSkipSpaces(text, 0)
	for _, sp := range d.Markdown().Line(line) {
		if sp.Kind == markdown.KindHTMLComment && sp.Start <= first && sp.End > first {
			return true
		}
	}
	return false
}

func (p *Plugin) directiveAt(d plugin.Document, line int) (directiveParts, bool) {
	text := d.Buffer().Line(line)
	if strings.Contains(text, directiveOpen) {
		return singleLineDirective(text)
	}
	if !insideComment(d, line, text) {
		return directiveParts{}, false
	}
	parts, ok := splitDirective(text, 0)
	return parts, ok && parts.hasValue
}

func (p *Plugin) directiveSpans(d plugin.Document, st *docState, line int) plugin.LineDecorations {
	if !st.clearlyDeck() || !st.onSlide(line) || line >= d.Buffer().LineCount() || inFence(d, line) {
		return plugin.LineDecorations{}
	}
	parts, ok := p.directiveAt(d, line)
	if !ok || !knownDirective(parts.key) {
		return plugin.LineDecorations{}
	}
	var spans []plugin.SpanDecoration
	key := parts.keyStart
	if strings.HasPrefix(parts.key, "_") {
		spans = append(spans, plugin.SpanDecoration{Start: key, End: key + 1, Role: theme.MDTag, Priority: plugin.LayerMarkup})
		key++
	}
	spans = append(spans, plugin.SpanDecoration{Start: key, End: parts.keyEnd, Role: theme.MDFrontMatterKey, Priority: plugin.LayerMarkup})
	if parts.hasValue && parts.valueEnd > parts.valueStart && !notesDirective(parts.key) {
		spans = append(spans, plugin.SpanDecoration{Start: parts.valueStart, End: parts.valueEnd, Role: theme.MDFrontMatterValue, Priority: plugin.LayerMarkup})
	}
	return plugin.LineDecorations{Spans: spans}
}

func notesDirective(key string) bool {
	return slide.NotesDirective(strings.ToLower(strings.TrimPrefix(key, "_")))
}
