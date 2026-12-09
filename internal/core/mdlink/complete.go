package mdlink

import "strings"

type CompletionKind uint8

const (
	CompleteNote CompletionKind = iota

	CompleteHeading

	CompleteBlock
)

type Completion struct {
	Kind CompletionKind

	Note string

	Query string

	Start, End int

	Embed bool

	Closed bool
}

func CompletionAt(line string, col int) (Completion, bool) {
	var c Completion
	if col < 2 || col > len(line) {
		return c, false
	}
	open := strings.LastIndex(line[:col], "[[")
	if open < 0 || (open > 0 && line[open-1] == '\\') {
		return c, false
	}
	typed := line[open+2 : col]
	if strings.ContainsAny(typed, "]|") || inCodeSpan(line, open) {
		return c, false
	}
	c.Embed = open > 0 && line[open-1] == '!'

	rest := line[col:]
	closeAt := strings.Index(rest, "]]")
	if next := strings.Index(rest, "[["); next >= 0 && next < closeAt {
		closeAt = -1
	}
	c.Closed = closeAt >= 0

	c.Start, c.End = open+2, col
	stops := "|#"
	if hash := strings.IndexByte(typed, '#'); hash >= 0 {
		c.Kind = CompleteHeading
		c.Note = strings.TrimSpace(typed[:hash])
		c.Start += hash + 1
		stops = "|"
		if strings.HasPrefix(line[c.Start:col], "^") {
			c.Kind = CompleteBlock
			c.Start++
		}
	}
	c.Query = line[c.Start:col]
	if c.Closed {
		c.End = col + closeAt
		if stop := strings.IndexAny(rest[:closeAt], stops); stop >= 0 {
			c.End = col + stop
		}
	}
	return c, true
}

func inCodeSpan(line string, pos int) bool {
	for i := 0; i < pos; {
		switch line[i] {
		case '\\':
			i += 2
		case '`':
			e := skipCodeSpan(line, i, len(line))
			if e > pos && e-i > runLen(line[i:], '`') {
				return true
			}
			i = e
		default:
			i++
		}
	}
	return false
}

func InCodeSpan(line string, pos int) bool { return inCodeSpan(line, pos) }

func FencedLines(text string) map[int]bool {
	fenced := map[int]bool{}
	var st State
	var scratch Doc
	ln := 0
	for off := 0; off <= len(text); ln++ {
		line := text[off:]
		if nl := strings.IndexByte(line, '\n'); nl >= 0 {
			line = line[:nl]
		}
		off += len(line) + 1
		before := st
		if line != "" {
			scratch.Links, scratch.Tags, scratch.Headings = scratch.Links[:0], scratch.Tags[:0], scratch.Headings[:0]
			st = ParseLine(&scratch, strings.TrimSuffix(line, "\r"), ln, st)
		}
		if before.InFence() || st.InFence() {
			fenced[ln] = true
		}
	}
	return fenced
}
