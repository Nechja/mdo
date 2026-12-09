package mdedit

import (
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

type inlineStyle struct {
	id      string
	title   string
	open    string
	closing string
	kind    markdown.Kind
	flag    markdown.Flags
	markers []string
	keys    []string
}

var inlineStyles = []inlineStyle{
	{id: "mdedit.bold", title: "Bold", open: "**", closing: "**", kind: markdown.KindEmphasisMarker, flag: markdown.FlagBold, markers: []string{"**", "__"}, keys: []string{"ctrl+b"}},
	{id: "mdedit.italic", title: "Italic", open: "*", closing: "*", kind: markdown.KindEmphasisMarker, flag: markdown.FlagItalic, markers: []string{"*", "_"}, keys: []string{"alt+y", "ctrl+i"}},
	{id: "mdedit.strikethrough", title: "Strikethrough", open: "~~", closing: "~~", kind: markdown.KindEmphasisMarker, flag: markdown.FlagStrike, markers: []string{"~~"}, keys: []string{"alt+x"}},
	{id: "mdedit.code", title: "Inline Code", open: "`", closing: "`", kind: markdown.KindCodeMarker, markers: []string{"`"}, keys: []string{"alt+c"}},
	{id: "mdedit.highlight", title: "Highlight", open: "==", closing: "==", kind: markdown.KindEmphasisMarker, flag: markdown.FlagHighlight, markers: []string{"=="}},
	{id: "mdedit.wikilink", title: "Wikilink", open: "[[", closing: "]]", kind: markdown.KindWikiMarker, markers: []string{"[[", "]]"}},
}

func (p *Plugin) registerFormatCommands() {
	for _, style := range inlineStyles {
		p.command(style.id, style.title, "Format", func(d plugin.Document) { p.toggleInline(d, style) }, style.keys...)
	}
	p.command("mdedit.link", "Link", "Format", p.toggleLink, "alt+l")
}

type markerPair struct {
	open, closing markdown.Span
}

func (s inlineStyle) matches(line string, span markdown.Span) bool {
	if span.Kind != s.kind || s.flag != 0 && !span.Flags.Has(s.flag) {
		return false
	}
	text := line[span.Start:span.End]
	for _, m := range s.markers {
		if text == m {
			return true
		}
	}
	return false
}

func (s inlineStyle) closes(line string, open, closing markdown.Span) bool {
	if s.kind == markdown.KindWikiMarker {
		return line[open.Start:open.End] == "[[" && line[closing.Start:closing.End] == "]]"
	}
	return line[open.Start:open.End] == line[closing.Start:closing.End]
}

func enclosingMarkers(line string, spans []markdown.Span, lo, hi int, style inlineStyle) (markerPair, bool) {
	var stack []markdown.Span
	for _, span := range spans {
		if !style.matches(line, span) {
			continue
		}
		if n := len(stack); n > 0 && style.closes(line, stack[n-1], span) {
			open := stack[n-1]
			stack = stack[:n-1]
			if pair := (markerPair{open: open, closing: span}); pair.covers(lo, hi) {
				return pair, true
			}
			continue
		}
		stack = append(stack, span)
	}
	return markerPair{}, false
}

func (m markerPair) covers(lo, hi int) bool {
	if lo == hi {
		return lo > m.open.Start && lo < m.closing.End
	}
	return m.open.Start <= lo && hi <= m.closing.End
}

func (m markerPair) without(col int) int {
	width := m.open.End - m.open.Start
	switch {
	case col >= m.closing.End:
		return col - width - (m.closing.End - m.closing.Start)
	case col >= m.closing.Start:
		return m.closing.Start - width
	case col >= m.open.End:
		return col - width
	case col >= m.open.Start:
		return m.open.Start
	}
	return col
}

func trimmedSelection(b *buffer.Buffer) buffer.Selection {
	sel := b.Selection()
	if sel.Empty() {
		return sel
	}
	r := sel.Range()
	startLine, endLine := b.Line(r.Start.Line), b.Line(r.End.Line)
	if r.End.Col == 0 && r.End.Line > r.Start.Line {
		r.End.Line--
		endLine = b.Line(r.End.Line)
		r.End.Col = len(endLine)
	}
	for r.Start.Col < len(startLine) && isBlank(startLine[r.Start.Col]) && r.Start.Before(r.End) {
		r.Start.Col++
	}
	for r.End.Col > 0 && isBlank(endLine[r.End.Col-1]) && r.Start.Before(r.End) {
		r.End.Col--
	}
	if r.Empty() {
		return sel
	}
	if sel.Head.Before(sel.Anchor) {
		return buffer.Selection{Anchor: r.End, Head: r.Start}
	}
	return buffer.Selection{Anchor: r.Start, Head: r.End}
}

func (p *Plugin) toggleInline(d plugin.Document, style inlineStyle) {
	b := d.Buffer()
	sel := trimmedSelection(b)
	r := sel.Range()
	if r.Start.Line == r.End.Line {
		line := b.Line(r.Start.Line)
		if pair, ok := enclosingMarkers(line, d.Markdown().Line(r.Start.Line), r.Start.Col, r.End.Col, style); ok && !exactlyWrapped(pair, r) {
			p.unwrap(d, sel, pair)
			return
		}
	}
	b.SetSelection(sel)
	b.BreakUndo()
	b.ToggleSurround(style.open, style.closing)
	b.BreakUndo()
	p.reveal(d)
}

func exactlyWrapped(pair markerPair, r buffer.Range) bool {
	return !r.Empty() && pair.open.End == r.Start.Col && pair.closing.Start == r.End.Col
}

func (p *Plugin) unwrap(d plugin.Document, sel buffer.Selection, pair markerPair) {
	line := sel.Head.Line
	at := func(start, end int) buffer.Range {
		return buffer.Range{Start: buffer.Pos{Line: line, Col: start}, End: buffer.Pos{Line: line, Col: end}}
	}
	sel.Anchor.Col = pair.without(sel.Anchor.Col)
	sel.Head.Col = pair.without(sel.Head.Col)
	p.apply(d, []buffer.Edit{
		{Range: at(pair.open.Start, pair.open.End)},
		{Range: at(pair.closing.Start, pair.closing.End)},
	}, sel)
}

var inlineLink = regexp.MustCompile(`\[([^\]\n]*)\]\(([^)\n]*)\)`)

func isURL(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || strings.ContainsAny(text, " \t\n") {
		return false
	}
	u, err := url.Parse(text)
	if err != nil {
		return false
	}
	switch u.Scheme {
	case "http", "https", "ftp", "file":
		return u.Host != "" || u.Scheme == "file"
	case "mailto":
		return u.Opaque != ""
	}
	return false
}

type linkMatch struct {
	start, end         int
	textStart, textEnd int
}

func linkAround(line string, lo, hi int) (linkMatch, bool) {
	for _, m := range inlineLink.FindAllStringSubmatchIndex(line, -1) {
		if m[0] > 0 && line[m[0]-1] == '!' {
			continue
		}
		if lo >= m[0] && hi <= m[1] {
			return linkMatch{start: m[0], end: m[1], textStart: m[2], textEnd: m[3]}, true
		}
	}
	return linkMatch{}, false
}

func (p *Plugin) clipboardURL() string {
	if text := strings.TrimSpace(p.h.ClipboardText()); isURL(text) {
		return text
	}
	return ""
}

func (p *Plugin) toggleLink(d plugin.Document) {
	b := d.Buffer()
	sel := trimmedSelection(b)
	r := sel.Range()
	if r.Start.Line != r.End.Line {
		p.h.Toast(plugin.ToastWarn, "A link cannot span several lines")
		return
	}
	line := b.Line(r.Start.Line)
	if m, ok := linkAround(line, r.Start.Col, r.End.Col); ok {
		p.unlink(d, r.Start.Line, line, m)
		return
	}
	if r.Empty() {
		if lo, hi := tokenAround(line, r.Start.Col); isURL(line[lo:hi]) {
			r.Start.Col, r.End.Col = lo, hi
		} else if word := b.WordRangeAt(r.Start); !word.Empty() && wordish(line[word.Start.Col:word.End.Col]) {
			r = word
		}
	}
	p.makeLink(d, r, p.clipboardURL())
}

func tokenAround(line string, col int) (lo, hi int) {
	lo, hi = col, col
	for lo > 0 && !isBlank(line[lo-1]) {
		lo--
	}
	for hi < len(line) && !isBlank(line[hi]) {
		hi++
	}
	return lo, hi
}

func wordish(s string) bool {
	r, _ := utf8.DecodeRuneInString(s)
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func (p *Plugin) unlink(d plugin.Document, lineIndex int, line string, m linkMatch) {
	text := line[m.textStart:m.textEnd]
	at := buffer.Range{Start: buffer.Pos{Line: lineIndex, Col: m.start}, End: buffer.Pos{Line: lineIndex, Col: m.end}}
	p.apply(d, []buffer.Edit{{Range: at, Text: text}}, buffer.Selection{
		Anchor: at.Start, Head: buffer.Pos{Line: lineIndex, Col: m.start + len(text)},
	})
}

func (p *Plugin) makeLink(d plugin.Document, r buffer.Range, target string) {
	b := d.Buffer()
	text := b.TextRange(r)
	if target == "" && isURL(text) {
		target, text = text, ""
	}
	link := "[" + text + "](" + target + ")"
	col := r.Start.Col + len(link)
	switch {
	case text == "":
		col = r.Start.Col + 1
	case target == "":
		col = r.Start.Col + len(link) - 1
	}
	p.apply(d, []buffer.Edit{{Range: r, Text: link}}, caret(buffer.Pos{Line: r.Start.Line, Col: col}))
}

func (p *Plugin) pasteLink(d plugin.Document, text string) bool {
	if !prose(d) || p.h.ActiveViewID(d) != "" {
		return false
	}
	b := d.Buffer()
	r := trimmedSelection(b).Range()
	target := strings.TrimSpace(text)
	if r.Empty() || r.Start.Line != r.End.Line || !isURL(target) || structural(d, r.Start.Line) {
		return false
	}
	selected := b.TextRange(r)
	line := b.Line(r.Start.Line)
	if isURL(selected) || strings.TrimSpace(selected) == "" || insideLinkTarget(line, r.Start.Col, r.End.Col) {
		return false
	}
	link := "[" + selected + "](" + target + ")"
	return p.apply(d, []buffer.Edit{{Range: r, Text: link}}, caret(buffer.Pos{Line: r.Start.Line, Col: r.Start.Col + len(link)}))
}

func insideLinkTarget(line string, lo, hi int) bool {
	m, ok := linkAround(line, lo, hi)
	return ok && lo > m.textEnd
}
