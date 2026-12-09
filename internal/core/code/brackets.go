package code

import "mdoffice/internal/core/buffer"

const bracketScanLines = 5000

var bracketPartner = map[byte]byte{'(': ')', '[': ']', '{': '}', ')': '(', ']': '[', '}': '{'}

func opening(b byte) bool { return b == '(' || b == '[' || b == '{' }

func BracketAt(line string, col int) (int, bool) {
	if col < len(line) && bracketPartner[line[col]] != 0 && !inQuotes(line, col) {
		return col, true
	}
	if col > 0 && col <= len(line) && bracketPartner[line[col-1]] != 0 && !inQuotes(line, col-1) {
		return col - 1, true
	}
	return 0, false
}

func MatchBracket(lines []string, at buffer.Pos) (buffer.Pos, bool) {
	if at.Line < 0 || at.Line >= len(lines) || at.Col < 0 || at.Col >= len(lines[at.Line]) {
		return buffer.Pos{}, false
	}
	open := lines[at.Line][at.Col]
	close := bracketPartner[open]
	if close == 0 {
		return buffer.Pos{}, false
	}
	step := 1
	if !opening(open) {
		step = -1
	}
	depth := 0
	for l, scanned := at.Line, 0; l >= 0 && l < len(lines) && scanned < bracketScanLines; l, scanned = l+step, scanned+1 {
		line := lines[l]
		mask := quoteMask(line)
		start, end := 0, len(line)
		if step < 0 {
			start, end = len(line)-1, -1
		}
		if l == at.Line {
			start = at.Col
		}
		for c := start; c != end; c += step {
			if mask[c] {
				continue
			}
			switch line[c] {
			case open:
				depth++
			case close:
				depth--
				if depth == 0 {
					return buffer.Pos{Line: l, Col: c}, true
				}
			}
		}
	}
	return buffer.Pos{}, false
}

func inQuotes(line string, col int) bool { return quoteMask(line)[col] }

func quoteMask(line string) []bool {
	mask := make([]bool, len(line))
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			mask[i] = true
			if c == '\\' && i+1 < len(line) {
				i++
				mask[i] = true
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			if c == '\'' && i > 0 && IsIdentRune(rune(line[i-1])) {
				continue
			}
			quote = c
			mask[i] = true
		case c == '/' && i+1 < len(line) && line[i+1] == '/', c == '#' && (i+1 == len(line) || line[i+1] == ' ') && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t'):
			for ; i < len(line); i++ {
				mask[i] = true
			}
		}
	}
	return mask
}
