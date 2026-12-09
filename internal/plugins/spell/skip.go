package spell

import (
	"mdoffice/internal/core/markdown"
	corespell "mdoffice/internal/core/spell"
)

func skipped(k markdown.Kind) bool {
	if k.IsCode() {
		return true
	}
	switch k {
	case markdown.KindCode, markdown.KindCodeMarker, markdown.KindFence, markdown.KindFenceInfo, markdown.KindCodeBlock,
		markdown.KindLinkURL, markdown.KindLinkRef, markdown.KindAutolink,
		markdown.KindWikiTarget, markdown.KindWikiHeading, markdown.KindTag, markdown.KindFootnote,
		markdown.KindHTMLTag, markdown.KindHTMLComment, markdown.KindEntity,
		markdown.KindFrontMatterMarker, markdown.KindYAMLKey, markdown.KindYAMLValue, markdown.KindYAMLPunct, markdown.KindYAMLComment,
		markdown.KindMath, markdown.KindMathMarker, markdown.KindEscape:
		return true
	}
	return false
}

func skipRanges(spans []markdown.Span) []corespell.Range {
	var out []corespell.Range
	for _, s := range spans {
		if !skipped(s.Kind) {
			continue
		}
		if n := len(out); n > 0 && out[n-1].End >= s.Start {
			out[n-1].End = max(out[n-1].End, s.End)
			continue
		}
		out = append(out, corespell.Range{Start: s.Start, End: s.End})
	}
	return out
}

func documentSkipRanges(lang, line string, spans []markdown.Span) []corespell.Range {
	switch lang {
	case markdown.LanguageMarkdown:
		return skipRanges(spans)
	case markdown.LanguageText:
		return nil
	}
	var out []corespell.Range
	at := 0
	for _, s := range spans {
		if s.Kind != markdown.KindCodeComment {
			continue
		}
		if s.Start > at {
			out = append(out, corespell.Range{Start: at, End: s.Start})
		}
		at = s.End
	}
	if at < len(line) {
		out = append(out, corespell.Range{Start: at, End: len(line)})
	}
	return out
}
