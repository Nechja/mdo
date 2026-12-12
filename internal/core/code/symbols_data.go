package code

import (
	"strconv"
	"strings"

	"mdoffice/internal/core/buffer"
)

const maxKeyDepth = 4

type keyFrame struct {
	indent int
	name   string
	sym    int
}

func dotted(frames []keyFrame) string {
	if len(frames) == 0 {
		return ""
	}
	parts := make([]string, len(frames))
	for i, f := range frames {
		parts[i] = f.name
	}
	return strings.Join(parts, ".")
}

func yamlSymbols(lines []string) []Symbol {
	var syms []Symbol
	var stack []keyFrame
	last := -1
	block := -1
	closeTo := func(indent int) {
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			if f := stack[len(stack)-1]; f.sym >= 0 && last >= 0 {
				syms[f.sym].Range.End = buffer.Pos{Line: last, Col: len(lines[last])}
			}
			stack = stack[:len(stack)-1]
		}
	}
	for ln, raw := range lines {
		if len(raw) > maxSymbolLine || blankLine(raw) {
			continue
		}
		indent := firstNonBlank(raw)
		if block >= 0 {
			if indent > block {
				last = ln
				continue
			}
			block = -1
		}
		rest := raw[indent:]
		if strings.HasPrefix(rest, "#") {
			continue
		}
		if rest == "---" || rest == "..." || strings.HasPrefix(rest, "--- ") {
			closeTo(-1)
			continue
		}
		at := indent
		for strings.HasPrefix(rest, "- ") || rest == "-" {
			if rest == "-" {
				rest = ""
				break
			}
			skip := 1 + firstNonBlank(rest[1:])
			at += skip
			rest = rest[skip:]
		}
		keyStart, keyEnd, valueAt, ok := yamlKey(raw, at)
		if !ok {
			last = ln
			continue
		}
		closeTo(at)
		value := strings.TrimSpace(raw[valueAt:])
		if i := strings.Index(value, " #"); i >= 0 {
			value = strings.TrimSpace(value[:i])
		}
		sym := -1
		if len(stack) < maxKeyDepth {
			syms = append(syms, Symbol{
				Name: raw[keyStart:keyEnd], Kind: SymbolKey, Container: dotted(stack), Depth: len(stack),
				Range:  buffer.Range{Start: buffer.Pos{Line: ln, Col: at}, End: buffer.Pos{Line: ln, Col: len(raw)}},
				Select: lineSpan(ln, keyStart, keyEnd), Detail: symbolDetail(value),
			})
			sym = len(syms) - 1
		}
		stack = append(stack, keyFrame{indent: at, name: raw[keyStart:keyEnd], sym: sym})
		if strings.HasPrefix(value, "|") || strings.HasPrefix(value, ">") {
			block = at
		}
		last = ln
	}
	closeTo(-1)
	return syms
}

func yamlKey(raw string, at int) (start, end, valueAt int, ok bool) {
	if at >= len(raw) {
		return 0, 0, 0, false
	}
	switch c := raw[at]; c {
	case '"', '\'':
		close := strings.IndexByte(raw[at+1:], c)
		if close < 0 {
			return 0, 0, 0, false
		}
		end = at + 1 + close
		after := end + 1
		if after < len(raw) && raw[after] == ':' && (after+1 == len(raw) || raw[after+1] == ' ' || raw[after+1] == '\t') {
			return at + 1, end, after + 1, end > at+1
		}
		return 0, 0, 0, false
	case '{', '[', '&', '*', '!', '|', '>', '%', '@', '`', '#', '?':
		return 0, 0, 0, false
	}
	for i := at; i < len(raw); i++ {
		switch raw[i] {
		case ':':
			if i+1 == len(raw) || raw[i+1] == ' ' || raw[i+1] == '\t' {
				key := strings.TrimRight(raw[at:i], " \t")
				if key == "" {
					return 0, 0, 0, false
				}
				return at, at + len(key), i + 1, true
			}
		case '#':
			if i > at && (raw[i-1] == ' ' || raw[i-1] == '\t') {
				return 0, 0, 0, false
			}
		}
	}
	return 0, 0, 0, false
}

func tomlSymbols(lines []string) []Symbol {
	var syms []Symbol
	table, tableSym := "", -1
	last := -1
	quote := ""
	depth := 0
	for ln, raw := range lines {
		if len(raw) > maxSymbolLine {
			continue
		}
		if quote != "" {
			if strings.Contains(raw, quote) {
				quote = ""
			}
			last = ln
			continue
		}
		if depth > 0 {
			depth = max(depth+tomlBrackets(raw), 0)
			last = ln
			continue
		}
		start := firstNonBlank(raw)
		rest := raw[start:]
		if rest == "" || rest[0] == '#' {
			continue
		}
		if rest[0] == '[' {
			open := 1
			if strings.HasPrefix(rest, "[[") {
				open = 2
			}
			close := strings.Index(rest, strings.Repeat("]", open))
			if close < 0 {
				continue
			}
			if tableSym >= 0 && last >= 0 {
				syms[tableSym].Range.End = buffer.Pos{Line: last, Col: len(lines[last])}
			}
			inner := rest[open:close]
			nameAt := start + open + firstNonBlank(inner)
			table = strings.TrimSpace(inner)
			syms = append(syms, Symbol{
				Name: table, Kind: SymbolModule,
				Range:  buffer.Range{Start: buffer.Pos{Line: ln, Col: start}, End: buffer.Pos{Line: ln, Col: len(raw)}},
				Select: lineSpan(ln, nameAt, nameAt+len(table)), Detail: symbolDetail(rest),
			})
			tableSym = len(syms) - 1
			last = ln
			continue
		}
		eq := tomlAssignment(rest)
		if eq < 0 {
			last = ln
			continue
		}
		key := strings.TrimSpace(rest[:eq])
		keyAt := start
		if len(key) >= 2 && (key[0] == '"' || key[0] == '\'') && key[len(key)-1] == key[0] {
			key, keyAt = key[1:len(key)-1], start+1
		}
		value := strings.TrimSpace(rest[eq+1:])
		depthOf := 0
		if table != "" {
			depthOf = 1
		}
		syms = append(syms, Symbol{
			Name: key, Kind: SymbolKey, Container: table, Depth: depthOf,
			Range:  buffer.Range{Start: buffer.Pos{Line: ln, Col: start}, End: buffer.Pos{Line: ln, Col: len(raw)}},
			Select: lineSpan(ln, keyAt, keyAt+len(key)), Detail: symbolDetail(value),
		})
		for _, q := range []string{`"""`, `'''`} {
			if strings.HasPrefix(value, q) && !strings.Contains(value[3:], q) {
				quote = q
			}
		}
		if quote == "" {
			depth = max(tomlBrackets(value), 0)
		}
		last = ln
	}
	if tableSym >= 0 && last >= 0 {
		syms[tableSym].Range.End = buffer.Pos{Line: last, Col: len(lines[last])}
	}
	return syms
}

func tomlAssignment(rest string) int {
	quote := byte(0)
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '=':
			return i
		case c == ' ' || c == '\t' || c == '.' || c == '-' || c == '_' || isIdentByte(c):
		default:
			return -1
		}
	}
	return -1
}

func tomlBrackets(s string) int {
	n := 0
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '#':
			return n
		case c == '[' || c == '{':
			n++
		case c == ']' || c == '}':
			n--
		}
	}
	return n
}

type jsonFrame struct {
	object    bool
	path      string
	index     int
	sym       int
	expectKey bool
}

func jsonChildPath(f jsonFrame, key string) string {
	if !f.object {
		return f.path + "[" + strconv.Itoa(f.index) + "]"
	}
	if f.path == "" {
		return key
	}
	return f.path + "." + key
}

type jsonScanner struct {
	syms    []Symbol
	stack   []jsonFrame
	keySym  int
	keyName string
}

func (s *jsonScanner) onString(ln, i int, l string) int {
	end := closingQuote(l, i+1, `"`)
	if end < 0 {
		end = len(l)
	}
	closeEnd := min(end+1, len(l))
	if n := len(s.stack); n > 0 && s.stack[n-1].object && s.stack[n-1].expectKey {
		s.stack[n-1].expectKey = false
		s.keyName, s.keySym = l[i+1:end], -1
		if n <= maxKeyDepth {
			s.syms = append(s.syms, Symbol{
				Name: s.keyName, Kind: SymbolKey, Container: s.stack[n-1].path, Depth: n - 1,
				Range:  buffer.Range{Start: buffer.Pos{Line: ln, Col: i}, End: buffer.Pos{Line: ln, Col: closeEnd}},
				Select: lineSpan(ln, i+1, end),
			})
			s.keySym = len(s.syms) - 1
		}
		return end
	}
	if s.keySym >= 0 {
		s.syms[s.keySym].Range.End = buffer.Pos{Line: ln, Col: closeEnd}
		s.syms[s.keySym].Detail = symbolDetail(l[i:closeEnd])
	}
	return end
}

func (s *jsonScanner) onOpen(c byte) {
	path := ""
	if n := len(s.stack); n > 0 {
		path = jsonChildPath(s.stack[n-1], s.keyName)
	}
	s.stack = append(s.stack, jsonFrame{object: c == '{', path: path, sym: s.keySym, expectKey: c == '{'})
	s.keySym = -1
}

func (s *jsonScanner) onClose(ln, i int) {
	s.keySym = -1
	n := len(s.stack)
	if n == 0 {
		return
	}
	f := s.stack[n-1]
	s.stack = s.stack[:n-1]
	if f.sym >= 0 {
		s.syms[f.sym].Range.End = buffer.Pos{Line: ln, Col: i + 1}
	}
}

func (s *jsonScanner) onComma() {
	s.keySym = -1
	n := len(s.stack)
	if n == 0 {
		return
	}
	if s.stack[n-1].object {
		s.stack[n-1].expectKey = true
	} else {
		s.stack[n-1].index++
	}
}

func (s *jsonScanner) onScalar(ln, i int, l string) int {
	if s.keySym < 0 {
		return i
	}
	end := i
	for end < len(l) && l[end] != ',' && l[end] != '}' && l[end] != ']' {
		end++
	}
	for end > i+1 && (l[end-1] == ' ' || l[end-1] == '\t') {
		end--
	}
	s.syms[s.keySym].Detail = symbolDetail(l[i:end])
	s.syms[s.keySym].Range.End = buffer.Pos{Line: ln, Col: end}
	return end - 1
}

func jsonSymbols(lines []string) []Symbol {
	sc := jsonScanner{keySym: -1}
	for ln, l := range lines {
		if len(l) > maxSymbolLine {
			continue
		}
		for i := 0; i < len(l); i++ {
			c := l[i]
			switch {
			case c == '/' && i+1 < len(l) && l[i+1] == '/':
				i = len(l)
			case c == '"':
				i = sc.onString(ln, i, l)
			case c == '{' || c == '[':
				sc.onOpen(c)
			case c == '}' || c == ']':
				sc.onClose(ln, i)
			case c == ',':
				sc.onComma()
			case c == ':' || c == ' ' || c == '\t' || c == '\r':
			default:
				i = sc.onScalar(ln, i, l)
			}
		}
	}
	return sc.syms
}
