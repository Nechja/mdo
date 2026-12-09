package diagrams

import (
	"strings"

	"mdoffice/internal/core/theme"
)

type token struct {
	start, end int
	role       theme.Role
}

var keywords = map[string]bool{
	"flowchart": true, "graph": true, "sequenceDiagram": true, "classDiagram": true, "stateDiagram": true,
	"stateDiagram-v2": true, "erDiagram": true, "mindmap": true, "pie": true, "gantt": true, "timeline": true,
	"journey": true, "gitGraph": true, "subgraph": true, "end": true, "direction": true, "classDef": true,
	"class": true, "style": true, "linkStyle": true, "click": true, "participant": true, "actor": true,
	"as": true, "Note": true, "note": true, "over": true, "left": true, "right": true, "of": true,
	"loop": true, "alt": true, "else": true, "opt": true, "par": true, "and": true, "critical": true,
	"option": true, "break": true, "rect": true, "activate": true, "deactivate": true, "autonumber": true,
	"title": true, "state": true, "section": true, "showData": true, "dateFormat": true, "accTitle": true,
	"accDescr": true, "namespace": true,
}

var midKeywords = map[string]bool{"as": true, "of": true, "over": true, "left": true, "right": true, "end": true}

var directions = map[string]bool{"TD": true, "TB": true, "LR": true, "BT": true, "RL": true}

func isWordByte(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

func isArrowByte(c byte) bool { return strings.IndexByte("-=.<>|{}*ox+)", c) >= 0 }

func arrowAt(line string, i int) int {
	if i > 0 && isWordByte(line[i-1]) && (line[i] == 'o' || line[i] == 'x') {
		return 0
	}
	if line[i] == 'o' || line[i] == 'x' {
		if i+1 >= len(line) || (line[i+1] != '-' && line[i+1] != '=' && line[i+1] != '.') {
			return 0
		}
	}
	if !isArrowByte(line[i]) || line[i] == ')' || line[i] == '+' {
		return 0
	}
	j, strokes := i, 0
	for j < len(line) && isArrowByte(line[j]) {
		c := line[j]
		if (c == 'o' || c == 'x') && j > i && j+1 < len(line) && isWordByte(line[j+1]) {
			break
		}
		if c == '|' && !pipeContinues(line, j) {
			break
		}
		if c == '-' || c == '=' || c == '.' {
			strokes++
		}
		j++
	}
	if strokes < 2 && !(strokes == 1 && j-i >= 2 && strings.ContainsAny(line[i:j], ">x)")) {
		return 0
	}
	if strings.Trim(line[i:j], ".") == "" {
		return 0
	}
	return j - i
}

func closing(open byte) byte {
	switch open {
	case '[':
		return ']'
	case '(':
		return ')'
	case '{':
		return '}'
	case '>':
		return ']'
	}
	return 0
}

func highlightLine(line string) []token {
	var out []token
	trimmed := strings.TrimLeft(line, " \t")
	lead := len(line) - len(trimmed)
	if strings.HasPrefix(trimmed, "%%") {
		return []token{{lead, len(line), theme.CodeComment}}
	}
	text := line
	if comment := strings.Index(line, "%%"); comment >= 0 && !strings.Contains(line[:comment], "\"") {
		out = append(out, token{comment, len(line), theme.CodeComment})
		text = line[:comment]
	}
	if fields := strings.Fields(text); len(fields) > 0 && (fields[0] == "classDef" || fields[0] == "style" || fields[0] == "linkStyle") {
		return append(out, styleTokens(text, lead, len(fields[0]))...)
	}
	first := true
	afterID := false
	keyword := false
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == ' ' || c == '\t' || c == ';' || c == ',' || c == '&':
			i++
			afterID = false
		case c == '"':
			end := strings.IndexByte(text[i+1:], '"')
			stop := len(text)
			if end >= 0 {
				stop = i + 2 + end
			}
			out = append(out, token{i, stop, theme.CodeString})
			i = stop
		case c == ':' && strings.HasPrefix(text[i:], ":::"):
			j := i + 3
			for j < len(text) && isWordByte(text[j]) {
				j++
			}
			out = append(out, token{i, j, theme.CodeType})
			i = j
		case c == ':':
			out = append(out, token{i, i + 1, theme.CodePunctuation})
			rest := strings.TrimRight(text[i+1:], " ")
			if strings.TrimSpace(rest) != "" {
				out = append(out, token{i + 1, i + 1 + len(rest), theme.CodeString})
			}
			i = len(text)
		case c == '|' && arrowAt(text, i) > 0:
			n := arrowAt(text, i)
			out = append(out, token{i, i + n, theme.CodeOperator})
			i += n
		case c == '|':
			end := strings.IndexByte(text[i+1:], '|')
			if end < 0 {
				out = append(out, token{i, i + 1, theme.CodeOperator})
				i++
				continue
			}
			out = append(out, token{i, i + 1, theme.CodeOperator}, token{i + 1, i + 1 + end, theme.CodeString}, token{i + 1 + end, i + 2 + end, theme.CodeOperator})
			i += end + 2
		case afterID && (c == '[' || c == '(' || c == '{' || c == '>'):
			j := i
			for j < len(text) && strings.IndexByte("[({/\\>", text[j]) >= 0 && j-i < 3 {
				j++
			}
			inner, end := closingAt(text, i, j)
			if end < 0 {
				out = append(out, token{i, j, theme.CodePunctuation})
				i = j
				continue
			}
			out = append(out, token{i, j, theme.CodePunctuation}, token{j, inner, theme.CodeString}, token{inner, end, theme.CodePunctuation})
			i = end
			afterID = false
		default:
			if n := arrowAt(text, i); n > 0 {
				out = append(out, token{i, i + n, theme.CodeOperator})
				i += n
				afterID = false
				continue
			}
			if !isWordByte(c) {
				i++
				continue
			}
			j := i
			for j < len(text) && (isWordByte(text[j]) || text[j] == '-' && j+1 < len(text) && isWordByte(text[j+1]) && arrowAt(text, j) == 0) {
				j++
			}
			word := text[i:j]
			switch {
			case keywords[word] && (first || midKeywords[word] && !afterID):
				out = append(out, token{i, j, theme.CodeKeyword})
				keyword = true
				first = false
				i = j
				continue
			case directions[word] && keyword:
				out = append(out, token{i, j, theme.CodeKeyword})
			case word[0] >= '0' && word[0] <= '9':
				out = append(out, token{i, j, theme.CodeNumber})
			default:
				afterID = true
				first = false
				i = j
				continue
			}
			keyword = false
			first = false
			i = j
		}
	}
	return out
}

func styleTokens(text string, lead, keyword int) []token {
	out := []token{{lead, lead + keyword, theme.CodeKeyword}}
	i := lead + keyword
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	j := i
	for j < len(text) && text[j] != ' ' && text[j] != '\t' {
		j++
	}
	if j > i {
		out = append(out, token{i, j, theme.CodeType})
	}
	for _, part := range splitKeeping(text, j) {
		colon := strings.IndexByte(text[part[0]:part[1]], ':')
		if colon < 0 {
			continue
		}
		out = append(out, token{part[0], part[0] + colon, theme.CodeProperty}, token{part[0] + colon + 1, part[1], theme.CodeConstant})
	}
	return out
}

func splitKeeping(text string, from int) [][2]int {
	var parts [][2]int
	start := -1
	for i := from; i <= len(text); i++ {
		if i == len(text) || text[i] == ',' || text[i] == ' ' || text[i] == '\t' || text[i] == ';' {
			if start >= 0 {
				parts = append(parts, [2]int{start, i})
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	return parts
}

func pipeContinues(line string, at int) bool {
	if at+1 >= len(line) {
		return at > 0 && strings.IndexByte("-=.", line[at-1]) >= 0
	}
	next := line[at+1]
	if strings.IndexByte("-=.|>{}", next) >= 0 {
		return true
	}
	return next == 'o' && (at+2 >= len(line) || !isWordByte(line[at+2]))
}

func closingAt(text string, open, body int) (inner, end int) {
	closer := make([]byte, 0, body-open)
	for k := body - 1; k >= open; k-- {
		switch text[k] {
		case '[':
			closer = append(closer, ']')
		case '(':
			closer = append(closer, ')')
		case '{':
			closer = append(closer, '}')
		case '>':
			closer = append(closer, ']')
		default:
			closer = append(closer, text[k])
		}
	}
	quoted := false
	for k := body; k < len(text); k++ {
		if text[k] == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		if strings.HasPrefix(text[k:], string(closer)) {
			return k, k + len(closer)
		}
	}
	want := closer[len(closer)-1]
	for k := body; k < len(text); k++ {
		if text[k] == want {
			return k, k + 1
		}
	}
	return 0, -1
}
