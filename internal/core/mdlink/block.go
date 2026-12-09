package mdlink

import "strings"

type Block struct {
	ID   string
	Line int
	Text string
}

func isBlockIDByte(c byte) bool {
	return isAlpha(c) || isDigit(c) || c == '-'
}

func BlockID(line string) (id string, start int, ok bool) {
	s := strings.TrimRight(line, " \t\r")
	i := len(s)
	for i > 0 && isBlockIDByte(s[i-1]) {
		i--
	}
	if i == len(s) || i == 0 || s[i-1] != '^' {
		return "", 0, false
	}
	caret := i - 1
	if caret > 0 && s[caret-1] != ' ' && s[caret-1] != '\t' {
		return "", 0, false
	}
	return s[i:], caret, true
}

func Blocks(text string) []Block {
	var out []Block
	var st State
	var scratch Doc
	ln := 0
	for off := 0; off <= len(text); ln++ {
		var line string
		if nl := strings.IndexByte(text[off:], '\n'); nl < 0 {
			line = text[off:]
			off = len(text) + 1
		} else {
			line = text[off : off+nl]
			off += nl + 1
		}
		fenced := st.InFence()
		if line != "" {
			scratch.Links, scratch.Tags, scratch.Headings = scratch.Links[:0], scratch.Tags[:0], scratch.Headings[:0]
			st = ParseLine(&scratch, strings.TrimSuffix(line, "\r"), ln, st)
		}
		if fenced || st.InFence() {
			continue
		}
		if id, start, ok := BlockID(line); ok {
			out = append(out, Block{ID: id, Line: ln, Text: strings.TrimSpace(line[:start])})
		}
	}
	return out
}
