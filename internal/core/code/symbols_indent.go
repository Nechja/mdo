package code

import (
	"strings"

	"mdoffice/internal/core/buffer"
)

type indentFrame struct {
	indent int
	sym    int
	name   string
	kind   SymbolKind
}

type indentWalk struct {
	lines []string
	syms  []Symbol
	stack []indentFrame
	last  int
}

func (w *indentWalk) closeTo(indent int, inclusive bool) {
	for n := len(w.stack); n > 0; n = len(w.stack) {
		top := w.stack[n-1]
		if top.indent < indent || (!inclusive && top.indent == indent) {
			return
		}
		if top.sym >= 0 && w.last >= 0 {
			w.syms[top.sym].Range.End = buffer.Pos{Line: w.last, Col: len(w.lines[w.last])}
		}
		w.stack = w.stack[:n-1]
	}
}

func (w *indentWalk) container() (string, SymbolKind) {
	if n := len(w.stack); n > 0 {
		return w.stack[n-1].name, w.stack[n-1].kind
	}
	return "", SymbolUnknown
}

func (w *indentWalk) add(ln, indent int, name symTok, kind SymbolKind, container string, open bool) {
	raw := w.lines[ln]
	if container == "" {
		container, _ = w.container()
	}
	w.syms = append(w.syms, Symbol{
		Name: name.s, Kind: kind, Container: container, Depth: len(w.stack),
		Range:  buffer.Range{Start: buffer.Pos{Line: ln, Col: firstNonBlank(raw)}, End: buffer.Pos{Line: ln, Col: len(raw)}},
		Select: lineSpan(ln, name.at, name.at+len(name.s)),
		Detail: symbolDetail(strings.TrimSuffix(strings.TrimSpace(raw), ":")),
	})
	if open {
		w.stack = append(w.stack, indentFrame{indent: indent, sym: len(w.syms) - 1, name: name.s, kind: kind})
	}
}

func pythonSymbols(lines []string) []Symbol {
	code := stripSource(lines, pythonComments)
	w := &indentWalk{lines: lines, last: -1}
	paren := 0
	for ln, c := range code {
		if blankLine(c) {
			continue
		}
		if paren == 0 {
			indent := indentWidth(c)
			w.closeTo(indent, true)
			t := symTokens(c, 6)
			i := 0
			if tokAt(t, 0) == "async" {
				i++
			}
			switch tokAt(t, i) {
			case "def":
				if i+1 < len(t) && t[i+1].ident() {
					kind := SymbolFunction
					if _, k := w.container(); k == SymbolClass {
						kind = SymbolMethod
					}
					w.add(ln, indent, t[i+1], kind, "", true)
				}
			case "class":
				if i+1 < len(t) && t[i+1].ident() {
					w.add(ln, indent, t[i+1], SymbolClass, "", true)
				}
			default:
				if indent == 0 && len(t) > 1 && pythonConstant(t[0].s) && (t[1].s == "=" || t[1].s == ":") {
					w.add(ln, indent, t[0], SymbolConstant, "", false)
				}
			}
		}
		for i := 0; i < len(c); i++ {
			switch c[i] {
			case '(', '[', '{':
				paren++
			case ')', ']', '}':
				paren = max(paren-1, 0)
			}
		}
		w.last = ln
	}
	w.closeTo(-1, true)
	return w.syms
}

func pythonConstant(name string) bool {
	letter := false
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case 'a' <= c && c <= 'z':
			return false
		case 'A' <= c && c <= 'Z':
			letter = true
		case c == '_' || ('0' <= c && c <= '9'):
		default:
			return false
		}
	}
	return letter
}

type endDecl struct {
	name      symTok
	kind      SymbolKind
	container string
	open      bool
}

func endSymbols(lines []string, decl func(t []symTok, scope SymbolKind) (endDecl, bool), code []string) []Symbol {
	w := &indentWalk{lines: lines, last: -1}
	for ln, c := range code {
		if blankLine(c) {
			continue
		}
		indent := indentWidth(c)
		t := symTokens(c, maxTokensOnLine)
		if tokAt(t, 0) == "end" && (len(t) == 1 || !t[1].ident()) {
			if n := len(w.stack); n > 0 && w.stack[n-1].indent == indent {
				w.last = ln
				w.closeTo(indent, true)
				continue
			}
		}
		w.closeTo(indent, true)
		_, scope := w.container()
		if d, ok := decl(t, scope); ok {
			oneLine := d.open && endsOnSameLine(t)
			w.add(ln, indent, d.name, d.kind, d.container, d.open && !oneLine)
		}
		w.last = ln
	}
	w.closeTo(-1, true)
	return w.syms
}

func endsOnSameLine(t []symTok) bool {
	return len(t) > 1 && t[len(t)-1].s == "end"
}

func rubyDecl(t []symTok, scope SymbolKind) (endDecl, bool) {
	switch tokAt(t, 0) {
	case "def":
		j := 1
		container := ""
		if tokAt(t, 2) == "." && len(t) > 3 {
			container, j = t[1].s, 3
		}
		if j >= len(t) || !t[j].ident() {
			return endDecl{}, false
		}
		kind := SymbolFunction
		if scope == SymbolClass || scope == SymbolModule {
			kind = SymbolMethod
		}
		if container == "self" {
			container = ""
		}
		name := t[j]
		if k := tokAt(t, j+1); (k == "?" || k == "!" || k == "=") && t[j+1].at == name.at+len(name.s) {
			name.s += k
		}
		return endDecl{name: name, kind: kind, container: container, open: true}, true
	case "class", "module":
		if tokAt(t, 1) == "<" {
			return endDecl{}, false
		}
		j := 1
		for tokAt(t, j+1) == "::" && j+2 < len(t) {
			j += 2
		}
		if j >= len(t) || !t[j].ident() {
			return endDecl{}, false
		}
		kind := SymbolClass
		if t[0].s == "module" {
			kind = SymbolModule
		}
		return endDecl{name: t[j], kind: kind, open: true}, true
	}
	return endDecl{}, false
}

func luaDecl(t []symTok, scope SymbolKind) (endDecl, bool) {
	i := 0
	if tokAt(t, 0) == "local" {
		i++
	}
	if tokAt(t, i) != "function" {
		return endDecl{}, false
	}
	j := i + 1
	container := ""
	for (tokAt(t, j+1) == "." || tokAt(t, j+1) == ":") && j+2 < len(t) {
		container = t[j].s
		j += 2
	}
	if j >= len(t) || !t[j].ident() {
		return endDecl{}, false
	}
	kind := SymbolFunction
	if container != "" {
		kind = SymbolMethod
	}
	return endDecl{name: t[j], kind: kind, container: container, open: true}, true
}
