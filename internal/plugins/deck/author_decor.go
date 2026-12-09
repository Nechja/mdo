package deck

import (
	"strings"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
)

func (st *docState) isDeck() bool { return st.count() >= 2 || st.meta.Deck }

func (st *docState) clearlyDeck() bool {
	if st.meta.Deck || st.marp() {
		return true
	}
	if st.count() < 3 {
		return false
	}
	for _, s := range st.slides {
		if s.Title == "" {
			return false
		}
	}
	return true
}

func (st *docState) marp() bool {
	if len(st.slides) == 0 {
		return false
	}
	for _, line := range st.lines[:min(st.slides[0].First, len(st.lines))] {
		if key, _, ok := strings.Cut(line, ":"); ok && strings.EqualFold(strings.TrimSpace(key), "marp") {
			return true
		}
	}
	return false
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
	if !st.isDeck() || !st.onSlide(line) || line >= d.Buffer().LineCount() || inFence(d, line) {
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
	switch strings.TrimPrefix(key, "_") {
	case "notes", "note", "speaker":
		return true
	}
	return false
}
