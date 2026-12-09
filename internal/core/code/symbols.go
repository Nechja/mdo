package code

import (
	"strings"
	"unicode/utf8"

	"mdoffice/internal/core/buffer"
)

const (
	maxSymbolLine   = 4000
	maxDetailBytes  = 80
	maxTokensOnLine = 24
)

var symbolKindLabels = map[SymbolKind]string{
	SymbolFunction:  "function",
	SymbolMethod:    "method",
	SymbolType:      "type",
	SymbolStruct:    "struct",
	SymbolInterface: "interface",
	SymbolClass:     "class",
	SymbolEnum:      "enum",
	SymbolConstant:  "constant",
	SymbolVariable:  "variable",
	SymbolField:     "field",
	SymbolModule:    "module",
	SymbolKey:       "key",
	SymbolMacro:     "macro",
}

func (k SymbolKind) Label() string {
	if l, ok := symbolKindLabels[k]; ok {
		return l
	}
	return "symbol"
}

type symbolFamily int

const (
	familyNone symbolFamily = iota
	familyGo
	familyPython
	familyScript
	familyRust
	familyC
	familyJVM
	familyShell
	familyRuby
	familyLua
	familyYAML
	familyTOML
	familyJSON
)

var familyByLanguage = map[string]symbolFamily{
	"go": familyGo, "golang": familyGo,
	"python": familyPython, "python 3": familyPython, "python3": familyPython, "py": familyPython, "cython": familyPython, "starlark": familyPython,
	"javascript": familyScript, "js": familyScript, "jsx": familyScript, "react": familyScript, "typescript": familyScript, "ts": familyScript,
	"tsx": familyScript, "typescript react": familyScript, "javascript react": familyScript, "mjs": familyScript, "cjs": familyScript,
	"rust": familyRust, "rs": familyRust,
	"c": familyC, "c++": familyC, "cpp": familyC, "cxx": familyC, "objective-c": familyC, "objective-c++": familyC, "cuda": familyC, "h": familyC, "hpp": familyC, "arduino": familyC,
	"java": familyJVM, "kotlin": familyJVM, "kt": familyJVM, "c#": familyJVM, "csharp": familyJVM, "cs": familyJVM, "scala": familyJVM,
	"swift": familyJVM, "dart": familyJVM, "groovy": familyJVM, "php": familyJVM, "php3": familyJVM, "php4": familyJVM, "php5": familyJVM,
	"bash": familyShell, "sh": familyShell, "zsh": familyShell, "shell": familyShell, "ksh": familyShell, "bash session": familyShell, "posix shell": familyShell,
	"ruby": familyRuby, "rb": familyRuby, "crystal": familyRuby,
	"lua":  familyLua,
	"yaml": familyYAML, "yml": familyYAML,
	"toml": familyTOML,
	"json": familyJSON, "jsonc": familyJSON, "json5": familyJSON,
}

func familyOf(language string) symbolFamily {
	return familyByLanguage[strings.ToLower(strings.TrimSpace(language))]
}

func Symbols(language string, lines []string) []Symbol {
	switch familyOf(language) {
	case familyGo:
		return goSymbols(lines)
	case familyPython:
		return pythonSymbols(lines)
	case familyRuby:
		return endSymbols(lines, rubyDecl, stripSource(lines, hashComments))
	case familyLua:
		return endSymbols(lines, luaDecl, stripSource(lines, luaComments))
	case familyScript:
		return braceSymbols(lines, stripSource(lines, scriptComments), scriptDecl)
	case familyRust:
		return braceSymbols(lines, stripSource(lines, rustComments), rustDecl)
	case familyC:
		return braceSymbols(lines, blankPreprocessor(lines, stripSource(lines, cComments)), cDecl)
	case familyJVM:
		return braceSymbols(lines, stripSource(lines, jvmComments), jvmDecl)
	case familyShell:
		return braceSymbols(lines, stripSource(lines, shellComments), shellDecl)
	case familyYAML:
		return yamlSymbols(lines)
	case familyTOML:
		return tomlSymbols(lines)
	case familyJSON:
		return jsonSymbols(lines)
	}
	return nil
}

func lineSpan(line, start, end int) buffer.Range {
	return buffer.Range{Start: buffer.Pos{Line: line, Col: start}, End: buffer.Pos{Line: line, Col: end}}
}

func firstNonBlank(s string) int {
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' {
			return i
		}
	}
	return len(s)
}

func indentWidth(s string) int {
	w := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ':
			w++
		case '\t':
			w += 8 - w%8
		default:
			return w
		}
	}
	return w
}

func blankLine(s string) bool { return firstNonBlank(s) == len(s) }

func symbolDetail(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimSpace(strings.TrimSuffix(s, "{"))
	if strings.ContainsAny(s, "\t  ") {
		s = strings.Join(strings.Fields(s), " ")
	}
	if len(s) <= maxDetailBytes {
		return s
	}
	cut := maxDetailBytes - len("…")
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "…"
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= 0x80 || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}

func isIdentStart(c byte) bool {
	return isIdentByte(c) && !('0' <= c && c <= '9')
}

type symTok struct {
	s  string
	at int
}

func (t symTok) ident() bool { return t.s != "" && isIdentStart(t.s[0]) }

func symTokens(code string, limit int) []symTok {
	var out []symTok
	for i := 0; i < len(code) && len(out) < limit; {
		c := code[i]
		switch {
		case c == ' ' || c == '\t':
			i++
		case isIdentStart(c):
			j := i + 1
			for j < len(code) && isIdentByte(code[j]) {
				j++
			}
			out = append(out, symTok{code[i:j], i})
			i = j
		case '0' <= c && c <= '9':
			j := i + 1
			for j < len(code) && isIdentByte(code[j]) {
				j++
			}
			out = append(out, symTok{code[i:j], i})
			i = j
		default:
			n := 1
			if i+1 < len(code) {
				switch code[i : i+2] {
				case "::", "=>", ":=", "->", "==", "!=", "<=", ">=":
					n = 2
				}
			}
			out = append(out, symTok{code[i : i+n], i})
			i += n
		}
	}
	return out
}

func tokAt(t []symTok, i int) string {
	if i < 0 || i >= len(t) {
		return ""
	}
	return t[i].s
}

func skipAngles(t []symTok, i int) int {
	if tokAt(t, i) != "<" {
		return i
	}
	depth := 0
	for ; i < len(t); i++ {
		switch t[i].s {
		case "<":
			depth++
		case ">":
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return i
}

func skipParens(t []symTok, i int) int {
	if tokAt(t, i) != "(" {
		return i
	}
	depth := 0
	for ; i < len(t); i++ {
		switch t[i].s {
		case "(":
			depth++
		case ")":
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return i
}

type commentStyle struct {
	line       []string
	hashWord   bool
	blockOpen  string
	blockClose string
	quotes     string
	multiQuote byte
	triple     bool
	lifetimes  bool
}

var (
	scriptComments = commentStyle{line: []string{"//"}, blockOpen: "/*", blockClose: "*/", quotes: `"'`, multiQuote: '`'}
	rustComments   = commentStyle{line: []string{"//"}, blockOpen: "/*", blockClose: "*/", quotes: `"'`, lifetimes: true}
	cComments      = commentStyle{line: []string{"//"}, blockOpen: "/*", blockClose: "*/", quotes: `"'`}
	jvmComments    = commentStyle{line: []string{"//"}, blockOpen: "/*", blockClose: "*/", quotes: `"'`, multiQuote: '`', triple: true}
	goComments     = commentStyle{line: []string{"//"}, blockOpen: "/*", blockClose: "*/", quotes: `"'`, multiQuote: '`'}
	shellComments  = commentStyle{line: []string{"#"}, hashWord: true, quotes: `"'`}
	hashComments   = commentStyle{line: []string{"#"}, quotes: `"'`}
	pythonComments = commentStyle{line: []string{"#"}, quotes: `"'`, triple: true}
	luaComments    = commentStyle{line: []string{"--"}, blockOpen: "--[[", blockClose: "]]", quotes: `"'`}
)

type stripState struct {
	block bool
	quote string
}

func stripSource(lines []string, st commentStyle) []string {
	out := make([]string, len(lines))
	var state stripState
	for i, l := range lines {
		if len(l) > maxSymbolLine {
			out[i] = ""
			continue
		}
		out[i] = stripLine(l, st, &state)
	}
	return out
}

func blankBytes(b []byte, from, to int) {
	for k := from; k < to && k < len(b); k++ {
		b[k] = ' '
	}
}

func stripLine(l string, st commentStyle, state *stripState) string {
	if !state.block && state.quote == "" && !strings.ContainsAny(l, "\"'`#/-") {
		return l
	}
	b := []byte(l)
	i := 0
	for i < len(b) {
		if state.block {
			end := strings.Index(l[i:], st.blockClose)
			if end < 0 {
				blankBytes(b, i, len(b))
				return string(b)
			}
			blankBytes(b, i, i+end+len(st.blockClose))
			i += end + len(st.blockClose)
			state.block = false
			continue
		}
		if state.quote != "" {
			end := closingQuote(l, i, state.quote)
			if end < 0 {
				blankBytes(b, i, len(b))
				return string(b)
			}
			blankBytes(b, i, end)
			i = end + len(state.quote)
			state.quote = ""
			continue
		}
		c := b[i]
		if st.blockOpen != "" && strings.HasPrefix(l[i:], st.blockOpen) {
			blankBytes(b, i, i+len(st.blockOpen))
			i += len(st.blockOpen)
			state.block = true
			continue
		}
		if lineCommentAt(l, i, st) {
			blankBytes(b, i, len(b))
			return string(b)
		}
		if st.triple && (c == '"' || c == '\'') && strings.HasPrefix(l[i:], strings.Repeat(string(c), 3)) {
			state.quote = strings.Repeat(string(c), 3)
			i += 3
			continue
		}
		if st.multiQuote != 0 && c == st.multiQuote {
			state.quote = string(c)
			i++
			continue
		}
		if strings.IndexByte(st.quotes, c) >= 0 {
			if c == '\'' && st.lifetimes && !rustCharLiteral(l, i) {
				i++
				continue
			}
			end := closingQuote(l, i+1, string(c))
			if end < 0 {
				blankBytes(b, i+1, len(b))
				return string(b)
			}
			blankBytes(b, i+1, end)
			i = end + 1
			continue
		}
		i++
	}
	return string(b)
}

func lineCommentAt(l string, i int, st commentStyle) bool {
	for _, p := range st.line {
		if !strings.HasPrefix(l[i:], p) {
			continue
		}
		if st.hashWord && p == "#" && i > 0 && l[i-1] != ' ' && l[i-1] != '\t' {
			continue
		}
		return true
	}
	return false
}

func closingQuote(l string, from int, quote string) int {
	for i := from; i < len(l); i++ {
		if l[i] == '\\' && len(quote) == 1 && quote != "`" {
			i++
			continue
		}
		if strings.HasPrefix(l[i:], quote) {
			return i
		}
	}
	return -1
}

func rustCharLiteral(l string, i int) bool {
	if i+1 >= len(l) {
		return false
	}
	if l[i+1] == '\\' {
		return true
	}
	_, size := utf8.DecodeRuneInString(l[i+1:])
	return i+1+size < len(l) && l[i+1+size] == '\''
}

func blankPreprocessor(lines, code []string) []string {
	continued := false
	for i, c := range code {
		raw := strings.TrimRight(lines[i], " \t")
		if continued {
			code[i] = ""
			continued = strings.HasSuffix(raw, "\\")
			continue
		}
		at := firstNonBlank(c)
		if at >= len(c) || c[at] != '#' {
			continue
		}
		t := symTokens(c, 3)
		keep := len(c)
		if len(t) > 2 {
			keep = t[2].at + len(t[2].s)
		} else if len(t) > 1 {
			keep = t[1].at + len(t[1].s)
		}
		code[i] = c[:keep]
		continued = strings.HasSuffix(raw, "\\")
	}
	return code
}
