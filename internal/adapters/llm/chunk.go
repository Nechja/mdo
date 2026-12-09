package llm

import (
	"strings"
	"unicode/utf8"
)

func split(text string, mask []bool, max int) []span {
	return pack(units(text, mask, max), max, nil)
}

type unit struct {
	span
	piece bool
}

func units(text string, mask []bool, max int) []unit {
	var out []unit
	for _, b := range blocks(text, mask) {
		switch {
		case !hasProse(text, mask, b):
		case b.end-b.start > max:
			for _, p := range splitLong(text, b, max) {
				out = append(out, unit{p, true})
			}
		default:
			out = append(out, unit{b, false})
		}
	}
	return out
}

func pack(units []unit, max int, skip func(span) bool) []span {
	var (
		chunks []span
		cur    = span{-1, -1}
		joined bool
	)
	flush := func() {
		if cur.start >= 0 {
			chunks = append(chunks, cur)
		}
		cur = span{-1, -1}
	}
	for _, u := range units {
		switch {
		case skip != nil && skip(u.span):
			flush()
		case cur.start >= 0 && joined && !u.piece && cur.end == u.start && u.end-cur.start <= max:
			cur.end = u.end
		default:
			flush()
			cur, joined = u.span, !u.piece
		}
	}
	flush()
	return chunks
}

func blocks(text string, mask []bool) []span {
	const (
		prose = iota
		blank
		opaque
	)
	var out []span
	start, prev := 0, prose
	for pos := 0; pos < len(text); {
		end := len(text)
		if nl := strings.IndexByte(text[pos:], '\n'); nl >= 0 {
			end = pos + nl + 1
		}
		kind := opaque
		for i := pos; i < end; i++ {
			if !mask[i] {
				kind = prose
				break
			}
		}
		if kind == prose && strings.TrimSpace(text[pos:end]) == "" {
			kind = blank
		}

		if pos > start && kind != blank && (prev == blank || (kind == opaque) != (prev == opaque)) {
			out = append(out, span{start, pos})
			start = pos
		}
		prev = kind
		pos = end
	}
	if start < len(text) {
		out = append(out, span{start, len(text)})
	}
	return out
}

func hasProse(text string, mask []bool, b span) bool {
	for i := b.start; i < b.end; i++ {
		if !mask[i] {
			if c := text[i]; c != ' ' && c != '\n' && c != '\t' && c != '\r' {
				return true
			}
		}
	}
	return false
}

func splitLong(text string, b span, max int) []span {
	var out []span
	start := b.start
	for b.end-start > max {
		window := text[start : start+max]
		cut := strings.LastIndexByte(window, '\n') + 1
		if cut <= 0 {
			if i := strings.LastIndex(window, ". "); i >= 0 {
				cut = i + 2
			}
		}
		if cut <= 0 {
			cut = strings.LastIndexByte(window, ' ') + 1
		}
		if cut <= 0 {
			cut = max
			for cut > 1 && !utf8.RuneStart(text[start+cut]) {
				cut--
			}
		}
		out = append(out, span{start, start + cut})
		start += cut
	}
	if start < b.end {
		out = append(out, span{start, b.end})
	}
	return out
}
