package editor

import (
	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

func SpanStyle(th *theme.Theme, span markdown.Span, info markdown.Info, base draw.Style) draw.Style {
	p := palette{th}
	st := p.block(info, base)
	if standalone(span.Kind) {
		return p.kind(span, st)
	}
	return p.kind(span, p.flags(span.Flags, st))
}

type palette struct{ th *theme.Theme }

func (p palette) role(r theme.Role) draw.Style { return draw.FromTheme(p.th.Style(r)) }

func (p palette) over(r theme.Role, st draw.Style) draw.Style { return p.role(r).Over(st) }

func (p palette) attributes(r theme.Role, st draw.Style) draw.Style {
	s := p.role(r)
	s.FG, s.BG = draw.Color{}, draw.Color{}
	return s.Over(st)
}

func (p palette) block(info markdown.Info, st draw.Style) draw.Style {
	if inCodeBlock(info) {
		return p.over(theme.MDCodeBlock, st)
	}
	return st
}

func inCodeBlock(info markdown.Info) bool {
	return info.Block == markdown.BlockCode || info.Block == markdown.BlockFence
}

func standalone(k markdown.Kind) bool {
	switch k {
	case markdown.KindCalloutMarker, markdown.KindTaskUnchecked, markdown.KindTaskChecked, markdown.KindRule,
		markdown.KindLinkURL, markdown.KindLinkTitle, markdown.KindLinkRef, markdown.KindHTMLComment:
		return true
	}
	return k.IsMarker()
}

func (p palette) flags(f markdown.Flags, st draw.Style) draw.Style {
	level := f.HeadingLevel()
	tinted := level > 0 || f.Has(markdown.FlagLink) || f.Has(markdown.FlagTableHeader)
	if f.Has(markdown.FlagQuote) {
		st = p.over(theme.MDBlockquote, st)
	}
	if f.Has(markdown.FlagTableHeader) {
		st = p.over(theme.MDTableHeader, st)
	}
	if f.Has(markdown.FlagCalloutTitle) {
		st = p.over(theme.MDCallout, st)
	}
	if level > 0 {
		st = p.over(theme.HeadingRole(level), st)
	}
	if role, ok := emphasisRole(f); ok {
		st = p.emphasis(role, tinted, st)
	}
	if f.Has(markdown.FlagLink) {
		st = p.over(theme.MDLinkText, st)
	}
	if f.Has(markdown.FlagStrike) {
		st = p.emphasis(theme.MDStrikethrough, tinted, st)
	}
	if f.Has(markdown.FlagDone) {
		st = p.over(theme.MDTaskCheckedText, st)
	}
	if f.Has(markdown.FlagHighlight) {
		st = p.over(theme.MDHighlight, st)
	}
	return st
}

func (p palette) emphasis(r theme.Role, attributesOnly bool, st draw.Style) draw.Style {
	if attributesOnly {
		return p.attributes(r, st)
	}
	return p.over(r, st)
}

func emphasisRole(f markdown.Flags) (theme.Role, bool) {
	switch {
	case f.Has(markdown.FlagBold | markdown.FlagItalic):
		return theme.MDBoldItalic, true
	case f.Has(markdown.FlagBold):
		return theme.MDBold, true
	case f.Has(markdown.FlagItalic):
		return theme.MDItalic, true
	}
	return 0, false
}

func (p palette) kind(span markdown.Span, st draw.Style) draw.Style {
	switch span.Kind {
	case markdown.KindText:
		return st
	case markdown.KindCodeMarker:
		return p.over(theme.MDSyntaxMarker, p.over(theme.MDInlineCode, st))
	case markdown.KindListMarker:
		return p.over(listMarkerRole(span), st)
	}
	if role, ok := markdown.CodeRole(span.Kind); ok {
		return p.over(role, st)
	}
	if role, ok := kindRoles[span.Kind]; ok {
		return p.over(role, st)
	}
	return st
}

func listMarkerRole(span markdown.Span) theme.Role {
	if span.End-span.Start > 1 {
		return theme.MDOrderedMarker
	}
	return theme.MDListMarker
}

var kindRoles = map[markdown.Kind]theme.Role{
	markdown.KindHeadingMarker:     theme.MDHeadingMarker,
	markdown.KindEmphasisMarker:    theme.MDSyntaxMarker,
	markdown.KindCode:              theme.MDInlineCode,
	markdown.KindFence:             theme.MDCodeFence,
	markdown.KindFenceInfo:         theme.MDCodeInfo,
	markdown.KindQuoteMarker:       theme.MDBlockquoteMarker,
	markdown.KindCalloutMarker:     theme.MDCallout,
	markdown.KindTaskUnchecked:     theme.MDTaskUnchecked,
	markdown.KindTaskChecked:       theme.MDTaskChecked,
	markdown.KindTablePipe:         theme.MDTablePipe,
	markdown.KindTableDelim:        theme.MDTableDelimiter,
	markdown.KindRule:              theme.MDHorizontalRule,
	markdown.KindLinkMarker:        theme.MDSyntaxMarker,
	markdown.KindLinkURL:           theme.MDLinkURL,
	markdown.KindLinkTitle:         theme.MDLinkURL,
	markdown.KindLinkRef:           theme.MDLinkURL,
	markdown.KindAutolink:          theme.MDLinkText,
	markdown.KindImageAlt:          theme.MDEmbed,
	markdown.KindWikiMarker:        theme.MDSyntaxMarker,
	markdown.KindWikiTarget:        theme.MDWikilink,
	markdown.KindWikiHeading:       theme.MDWikilink,
	markdown.KindWikiAlias:         theme.MDWikilink,
	markdown.KindTag:               theme.MDTag,
	markdown.KindFootnote:          theme.MDFootnote,
	markdown.KindHTMLTag:           theme.MDHTML,
	markdown.KindHTMLComment:       theme.CodeComment,
	markdown.KindEntity:            theme.MDEscape,
	markdown.KindFrontMatterMarker: theme.MDFrontMatterFence,
	markdown.KindYAMLKey:           theme.MDFrontMatterKey,
	markdown.KindYAMLValue:         theme.MDFrontMatterValue,
	markdown.KindYAMLPunct:         theme.MDSyntaxMarker,
	markdown.KindYAMLComment:       theme.CodeComment,
	markdown.KindMath:              theme.MDMath,
	markdown.KindMathMarker:        theme.MDSyntaxMarker,
	markdown.KindEscape:            theme.MDEscape,
	markdown.KindHardBreak:         theme.MDSyntaxMarker,
}
