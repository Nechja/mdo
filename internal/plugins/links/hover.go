package links

import (
	"strings"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/plugin"
	"mdoffice/internal/ui/draw"
)

const (
	hoverPreviewLines = 8
	tokenizeLookBack  = 4000
)

func (p *Plugin) registerHover() {
	p.h.AddHoverProvider(p.hover)
}

func (p *Plugin) hover(d plugin.Document, pos buffer.Pos) (plugin.Hover, bool) {
	if p.h.CompletionVisible() {
		return plugin.Hover{}, false
	}
	if tag, ok := p.linkAt(d, pos); ok {
		return p.linkHover(d, tag), true
	}
	if tag, ok := tagAt(d, pos); ok {
		count := len(p.h.Vault().NotesWithTag(tag.Name))
		return plugin.Hover{
			Range: buffer.Range{Start: buffer.Pos{Line: tag.Line, Col: tag.Start}, End: buffer.Pos{Line: tag.Line, Col: tag.End}},
			Title: "#" + tag.Name,
			Lines: []string{plural(count, "note") + " with this tag"},
		}, true
	}
	return plugin.Hover{}, false
}

func (p *Plugin) linkHover(d plugin.Document, tag linkTag) plugin.Hover {
	link := tag.link
	hover := plugin.Hover{Range: linkRange(link)}
	switch {
	case link.External:
		hover.Title, hover.Lines = "External link", []string{link.Target}
	case link.Target == "":
		hover.Title, hover.Lines = "#"+link.Heading, []string{"A heading in this note"}
	case tag.target.Resolved:
		p.notePreview(&hover, tag)
	case tag.target.Asset:
		hover.Title, hover.Lines = link.Target, []string{"Attachment"}
	default:
		hover.Title = link.Target
		hover.Lines = []string{"Note not found. Follow the link to create it."}
		if ref, ok := p.existingFile(d, link.Target); ok {
			hover.Lines = []string{p.h.RelPath(ref.file), "Follow the link to open the file."}
		}
	}
	return hover
}

func (p *Plugin) notePreview(hover *plugin.Hover, tag linkTag) {
	file := tag.target.Path
	title := p.noteTitle(file)
	hover.Title = title
	hover.Rich = append(hover.Rich, plugin.HoverLine{{Text: p.h.RelPath(file), Attr: draw.Faint}})
	text, _ := p.h.Vault().Text(file)
	lines := strings.Split(text, "\n")
	first := bodyStart(text)
	anchored := tag.link.Heading != "" || tag.link.BlockID != ""
	switch {
	case anchored && tag.target.AnchorMissing:
		hover.Rich = append(hover.Rich, plugin.HoverLine{{Text: anchorName(tag.link) + " not found", Role: theme.DiagWarning, HasRole: true}})
	case anchored:
		first = tag.target.Line
		if tag.link.Heading != "" {
			hover.Title = title + " " + p.h.Icons().Glyph(chevron) + " " + lastHeading(tag.link.Heading)
			first++
		}
	}
	hover.Rich = append(hover.Rich, previewLines(lines, first, title, p.h.Icons().Glyph(ellipsis))...)
}

func lastHeading(heading string) string {
	if i := strings.LastIndexByte(heading, '#'); i >= 0 {
		return strings.TrimSpace(heading[i+1:])
	}
	return heading
}

func bodyStart(text string) int {
	if fm, ok := mdlink.ParseFrontMatter(text); ok && fm.Present {
		return fm.EndLine + 1
	}
	return 0
}

type tokenLine struct {
	spans []markdown.Span
	info  markdown.Info
}

func tokenize(lines []string, first, last int) []tokenLine {
	first, last = max(first, 0), min(last, len(lines)-1)
	if last < first {
		return nil
	}
	out := make([]tokenLine, 0, last-first+1)
	var state markdown.State
	for i := max(0, first-tokenizeLookBack); i <= last; i++ {
		next := ""
		if i+1 < len(lines) {
			next = lines[i+1]
		}
		spans, after, info := markdown.TokenizeLine(lines[i], next, state)
		state = after
		if i >= first {
			out = append(out, tokenLine{spans: spans, info: info})
		}
	}
	return out
}

func previewLines(lines []string, first int, title, more string) []plugin.HoverLine {
	for first < len(lines) && strings.TrimSpace(lines[first]) == "" {
		first++
	}
	last := min(len(lines)-1, first+hoverPreviewLines*3)
	tokens := tokenize(lines, first, last)
	var out []plugin.HoverLine
	blank := false
	shown := 0
	for i, token := range tokens {
		raw := strings.TrimRight(lines[first+i], "\r")
		if strings.TrimSpace(raw) == "" {
			blank = shown > 0
			continue
		}
		rich := richLine(raw, token)
		if len(rich) == 0 || (shown == 0 && token.info.Block == markdown.BlockHeading && lineText(rich) == title) {
			continue
		}
		if shown == hoverPreviewLines {
			return append(out, plugin.HoverLine{{Text: more, Attr: draw.Faint}})
		}
		if blank {
			out = append(out, plugin.HoverLine{{Text: ""}})
			blank = false
		}
		out = append(out, rich)
		shown++
	}
	if shown == 0 {
		return []plugin.HoverLine{{{Text: "This note is empty", Attr: draw.Faint}}}
	}
	return out
}

func lineText(line plugin.HoverLine) string {
	var sb strings.Builder
	for _, span := range line {
		sb.WriteString(span.Text)
	}
	return strings.TrimSpace(sb.String())
}

func hiddenInPreview(k markdown.Kind) bool {
	switch k {
	case markdown.KindHeadingMarker, markdown.KindEmphasisMarker, markdown.KindCodeMarker, markdown.KindLinkMarker,
		markdown.KindWikiMarker, markdown.KindLinkURL, markdown.KindLinkTitle, markdown.KindMathMarker,
		markdown.KindHardBreak, markdown.KindFence, markdown.KindFenceInfo, markdown.KindFrontMatterMarker:
		return true
	}
	return false
}

var previewRoles = map[markdown.Kind]theme.Role{
	markdown.KindCode:          theme.MDInlineCode,
	markdown.KindWikiTarget:    theme.MDWikilink,
	markdown.KindWikiHeading:   theme.MDWikilink,
	markdown.KindWikiAlias:     theme.MDWikilink,
	markdown.KindAutolink:      theme.MDLinkText,
	markdown.KindTag:           theme.MDTag,
	markdown.KindListMarker:    theme.MDListMarker,
	markdown.KindTaskChecked:   theme.MDTaskChecked,
	markdown.KindTaskUnchecked: theme.MDTaskUnchecked,
	markdown.KindQuoteMarker:   theme.MDBlockquoteMarker,
}

func wikiAliasAhead(raw string, spans []markdown.Span, from int) bool {
	for _, span := range spans[from:] {
		switch span.Kind {
		case markdown.KindWikiAlias:
			return true
		case markdown.KindWikiMarker:
			if raw[span.Start:span.End] == wikiClose {
				return false
			}
		}
	}
	return false
}

func richLine(raw string, token tokenLine) plugin.HoverLine {
	var out plugin.HoverLine
	cell := 0
	add := func(text string, span markdown.Span) {
		if text == "" {
			return
		}
		var expanded string
		expanded, cell = expandTabs(text, cell, previewTabWidth)
		piece := plugin.HoverSpan{Text: expanded}
		if role, ok := previewRoles[span.Kind]; ok {
			piece.Role, piece.HasRole = role, true
		}
		if span.Flags.Has(markdown.FlagLink) && span.Kind == markdown.KindText {
			piece.Role, piece.HasRole = theme.MDLinkText, true
		}
		if span.Flags.Has(markdown.FlagBold) || span.Flags.HeadingLevel() > 0 || span.Flags.Has(markdown.FlagTableHeader) {
			piece.Attr |= draw.Bold
		}
		if span.Flags.Has(markdown.FlagItalic) || span.Flags.Has(markdown.FlagQuote) {
			piece.Attr |= draw.Italic
		}
		if span.Flags.Has(markdown.FlagStrike) || span.Flags.Has(markdown.FlagDone) {
			piece.Attr |= draw.Strike
		}
		out = append(out, piece)
	}
	at := 0
	for i, span := range token.spans {
		if span.Start > at {
			add(raw[at:span.Start], markdown.Span{})
		}
		at = max(at, span.End)
		if span.End > len(raw) || span.Start >= span.End || hiddenInPreview(span.Kind) {
			continue
		}
		if (span.Kind == markdown.KindWikiTarget || span.Kind == markdown.KindWikiHeading) && wikiAliasAhead(raw, token.spans, i+1) {
			continue
		}
		add(raw[span.Start:span.End], span)
	}
	if at < len(raw) {
		add(raw[at:], markdown.Span{})
	}
	if len(out) > 0 && token.info.Block == markdown.BlockHeading {
		out[0].Text = strings.TrimLeft(out[0].Text, " ")
	}
	return out
}

const previewTabWidth = 4

func expandTabs(text string, cell, tab int) (string, int) {
	var out strings.Builder
	buffer.EachCluster(text, func(start, end, w int) bool {
		if text[start] == '\t' {
			w = buffer.TabWidthAt(cell, tab)
			out.WriteString(strings.Repeat(" ", w))
		} else {
			out.WriteString(text[start:end])
		}
		cell += w
		return true
	})
	return out.String(), cell
}
