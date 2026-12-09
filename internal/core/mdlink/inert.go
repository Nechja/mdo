package mdlink

import "strings"

func InertAt(line string, pos int) bool {
	for i := 0; i <= pos && i < len(line); {
		switch {
		case line[i] == '\\':
			i += 2
		case line[i] == '`':
			e := skipCodeSpan(line, i, len(line))
			if e > pos && e-i > runLen(line[i:], '`') {
				return true
			}
			i = e
		case strings.HasPrefix(line[i:], "<!--"):
			i = closingAfter(line, i+4, "-->")
			if i > pos {
				return true
			}
		case strings.HasPrefix(line[i:], "%%"):
			i = closingAfter(line, i+2, "%%")
			if i > pos {
				return true
			}
		case line[i] == '$':
			if e, ok := mathEnd(line, i); ok {
				if e > pos {
					return true
				}
				i = e
			} else {
				i++
			}
		default:
			i++
		}
	}
	return false
}

func closingAfter(line string, from int, marker string) int {
	if j := strings.Index(line[from:], marker); j >= 0 {
		return from + j + len(marker)
	}
	return len(line) + 1
}

func mathEnd(line string, i int) (int, bool) {
	delim := "$"
	if strings.HasPrefix(line[i:], "$$") {
		delim = "$$"
	}
	open := i + len(delim)
	if open >= len(line) || delim == "$" && (line[open] == ' ' || line[open] == '\t') {
		return 0, false
	}
	for j := open; j < len(line); j++ {
		switch {
		case line[j] == '\\':
			j++
		case strings.HasPrefix(line[j:], delim):
			if j == open || delim == "$" && (line[j-1] == ' ' || line[j-1] == '\t' || j+1 < len(line) && line[j+1] >= '0' && line[j+1] <= '9') {
				return 0, false
			}
			return j + len(delim), true
		}
	}
	return 0, false
}

func InertLines(text string) map[int]bool {
	inert := map[int]bool{}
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
		if before.InFence() || st.InFence() || before.InComment() {
			inert[ln] = true
		}
	}
	return inert
}
