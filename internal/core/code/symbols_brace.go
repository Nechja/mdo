package code

import (
	"strings"

	"mdoffice/internal/core/buffer"
)

type braceScope int

const (
	scopeTop braceScope = iota
	scopeType
	scopeFields
	scopeFunc
	scopeBlock
)

type declContext struct {
	scope     braceScope
	container string
	kind      SymbolKind
}

type braceDecl struct {
	name         string
	col          int
	kind         SymbolKind
	container    string
	hasContainer bool
	frameName    string
	scope        braceScope
	hidden       bool
	drop         bool
	wait         int
}

type declFunc func(code, raw string, t []symTok, ctx declContext) (braceDecl, bool)

type braceFrame struct {
	sym   int
	scope braceScope
	name  string
	kind  SymbolKind
}

type pendingDecl struct {
	sym      int
	scope    braceScope
	name     string
	kind     SymbolKind
	line     int
	col      int
	depth    int
	drop     bool
	deadline int
}

const (
	maxContinuation = 5000
	maxLanguageWait = 8
)

type braceWalk struct {
	lines   []string
	syms    []Symbol
	dropped []bool
	stack   []braceFrame
	pend    *pendingDecl
	paren   int
}

func braceSymbols(lines, code []string, decl declFunc) []Symbol {
	w := &braceWalk{lines: lines}
	for ln, c := range code {
		if blankLine(c) {
			continue
		}
		t := symTokens(c, maxTokensOnLine)
		if d, ok := decl(c, lines[ln], t, w.context()); ok {
			w.begin(ln, d)
		}
		w.scan(ln, c)
		if p := w.pend; p != nil && ln >= p.deadline && w.paren == 0 && !continues(c) {
			w.settle(ln)
		}
		if p := w.pend; p != nil && ln-p.line > maxContinuation {
			w.settle(ln)
		}
	}
	last := len(lines) - 1
	if w.pend != nil && last >= 0 {
		w.settle(last)
	}
	for _, f := range w.stack {
		if f.sym >= 0 && last >= 0 {
			w.syms[f.sym].Range.End = buffer.Pos{Line: last, Col: len(lines[last])}
		}
	}
	out := w.syms[:0]
	for i, s := range w.syms {
		if !w.dropped[i] {
			out = append(out, s)
		}
	}
	return out
}

func (w *braceWalk) context() declContext {
	ctx := declContext{scope: scopeTop}
	if n := len(w.stack); n > 0 {
		ctx.scope = w.stack[n-1].scope
	}
	for i := len(w.stack) - 1; i >= 0; i-- {
		if w.stack[i].name != "" {
			ctx.container, ctx.kind = w.stack[i].name, w.stack[i].kind
			break
		}
	}
	return ctx
}

func (w *braceWalk) named() int {
	n := 0
	for _, f := range w.stack {
		if f.name != "" {
			n++
		}
	}
	return n
}

func (w *braceWalk) begin(ln int, d braceDecl) {
	if w.pend != nil {
		w.settle(w.pend.line)
	}
	w.paren = 0
	ctx := w.context()
	idx := -1
	if !d.hidden {
		container := ctx.container
		if d.hasContainer {
			container = d.container
		}
		raw := w.lines[ln]
		start := firstNonBlank(raw)
		w.syms = append(w.syms, Symbol{
			Name: d.name, Kind: d.kind, Container: container, Depth: w.named(),
			Range:  buffer.Range{Start: buffer.Pos{Line: ln, Col: start}, End: buffer.Pos{Line: ln, Col: len(raw)}},
			Select: lineSpan(ln, d.col, d.col+len(d.name)),
			Detail: symbolDetail(raw),
		})
		w.dropped = append(w.dropped, false)
		idx = len(w.syms) - 1
	}
	frame := d.frameName
	if frame == "" && !d.hidden {
		frame = d.name
	}
	w.pend = &pendingDecl{
		sym: idx, scope: d.scope, name: frame, kind: d.kind, line: ln, col: d.col,
		depth: len(w.stack), drop: d.drop, deadline: ln + min(d.wait, maxLanguageWait),
	}
}

func (w *braceWalk) settle(ln int) {
	p := w.pend
	w.pend = nil
	if p.sym < 0 {
		return
	}
	if p.drop {
		w.dropped[p.sym] = true
		return
	}
	w.syms[p.sym].Range.End = buffer.Pos{Line: ln, Col: len(w.lines[ln])}
}

func (w *braceWalk) claimable(ln, i int) bool {
	p := w.pend
	return p != nil && w.paren == 0 && len(w.stack) == p.depth && (ln > p.line || i >= p.col)
}

func (w *braceWalk) scan(ln int, c string) {
	for i := 0; i < len(c); i++ {
		switch c[i] {
		case '(', '[':
			w.paren++
		case ')', ']':
			w.paren = max(w.paren-1, 0)
		case '{':
			if w.claimable(ln, i) {
				p := w.pend
				w.pend = nil
				w.stack = append(w.stack, braceFrame{sym: p.sym, scope: p.scope, name: p.name, kind: p.kind})
				continue
			}
			w.stack = append(w.stack, braceFrame{sym: -1, scope: anonymousScope(c, w.context().scope)})
		case '}':
			if p := w.pend; p != nil && len(w.stack) <= p.depth {
				w.settle(max(ln-1, p.line))
			}
			if n := len(w.stack); n > 0 {
				f := w.stack[n-1]
				w.stack = w.stack[:n-1]
				if f.sym >= 0 {
					w.syms[f.sym].Range.End = buffer.Pos{Line: ln, Col: i + 1}
				}
			}
		case ';':
			if w.claimable(ln, i) {
				p := w.pend
				w.pend = nil
				if p.sym >= 0 {
					if p.drop {
						w.dropped[p.sym] = true
					} else {
						w.syms[p.sym].Range.End = buffer.Pos{Line: ln, Col: i + 1}
					}
				}
			}
		}
	}
}

func anonymousScope(code string, outer braceScope) braceScope {
	trim := strings.TrimSpace(code)
	if outer == scopeTop && (strings.HasPrefix(trim, "extern") || strings.HasPrefix(trim, "namespace")) {
		return scopeTop
	}
	return scopeBlock
}

func continues(code string) bool {
	trim := strings.TrimRight(code, " \t")
	for _, suffix := range []string{"=", "=>", ",", "(", ":", "->", "|", "&", "+", "?", "\\", "<"} {
		if strings.HasSuffix(trim, suffix) {
			return true
		}
	}
	return false
}

var controlKeywords = map[string]bool{
	"if": true, "for": true, "while": true, "switch": true, "return": true, "sizeof": true, "catch": true,
	"else": true, "do": true, "case": true, "new": true, "delete": true, "throw": true, "goto": true,
	"foreach": true, "using": true, "lock": true, "synchronized": true, "try": true, "finally": true,
	"typeof": true, "await": true, "yield": true, "with": true, "when": true, "match": true, "loop": true,
	"defer": true, "go": true, "select": true, "elif": true, "unless": true, "until": true, "alignof": true,
	"decltype": true, "static_assert": true, "assert": true, "super": true, "this": true, "in": true,
}

func typeishPrefix(t []symTok) bool {
	for _, k := range t {
		switch k.s {
		case "*", "&", "&&", "<", ">", "::", ",", "[", "]", "?", ".", "~":
			continue
		}
		if !k.ident() || controlKeywords[k.s] {
			return false
		}
	}
	return true
}

func firstOf(t []symTok, from int, s string) int {
	for i := from; i < len(t); i++ {
		if t[i].s == s {
			return i
		}
	}
	return -1
}

func identBefore(t []symTok, k int) int {
	j := k - 1
	if tokAt(t, j) == ">" {
		depth := 0
		for ; j >= 0; j-- {
			switch t[j].s {
			case ">":
				depth++
			case "<":
				depth--
			}
			if depth == 0 {
				break
			}
		}
		j--
	}
	if j >= 0 && t[j].ident() {
		return j
	}
	return -1
}

var scriptModifiers = map[string]bool{
	"export": true, "default": true, "declare": true, "abstract": true, "async": true, "public": true,
	"private": true, "protected": true, "static": true, "readonly": true, "override": true, "accessor": true,
}

func scriptDecl(code, raw string, t []symTok, ctx declContext) (braceDecl, bool) {
	i := 0
	for i+1 < len(t) && scriptModifiers[t[i].s] && t[i+1].s != "(" && t[i+1].s != "=" && t[i+1].s != ":" && t[i+1].s != "?" {
		i++
	}
	if ctx.scope == scopeType && (tokAt(t, i) == "get" || tokAt(t, i) == "set") && i+1 < len(t) && t[i+1].ident() {
		i++
	}
	if i >= len(t) {
		return braceDecl{}, false
	}
	named := func(j int, kind SymbolKind, scope braceScope, wait int) (braceDecl, bool) {
		if j >= len(t) || !t[j].ident() || controlKeywords[t[j].s] {
			return braceDecl{}, false
		}
		return braceDecl{name: t[j].s, col: t[j].at, kind: kind, scope: scope, wait: wait}, true
	}
	switch t[i].s {
	case "function":
		j := i + 1
		if tokAt(t, j) == "*" {
			j++
		}
		return named(j, SymbolFunction, scopeFunc, 2)
	case "class":
		if ctx.scope == scopeType || ctx.scope == scopeFields {
			break
		}
		if tokAt(t, i+1) == "extends" || tokAt(t, i+1) == "implements" {
			return braceDecl{}, false
		}
		return named(i+1, SymbolClass, scopeType, 2)
	case "interface":
		return named(i+1, SymbolInterface, scopeFields, 2)
	case "enum":
		return named(i+1, SymbolEnum, scopeBlock, 2)
	case "namespace", "module":
		if ctx.scope == scopeTop && tokAt(t, i+2) != "." && tokAt(t, i+2) != "=" {
			return named(i+1, SymbolModule, scopeTop, 2)
		}
	case "type":
		if ctx.scope == scopeTop {
			if next := tokAt(t, i+2); next == "=" || next == "<" {
				return named(i+1, SymbolType, scopeFields, 0)
			}
		}
	case "const", "let", "var":
		if t[i].s == "const" && tokAt(t, i+1) == "enum" {
			return named(i+2, SymbolEnum, scopeBlock, 2)
		}
		if ctx.scope != scopeTop || i+1 >= len(t) || !t[i+1].ident() {
			break
		}
		rest := code[t[i+1].at:]
		kind := SymbolVariable
		scope := scopeBlock
		switch {
		case strings.Contains(rest, "=>") || strings.Contains(rest, "function"):
			kind, scope = SymbolFunction, scopeFunc
		case t[i].s == "const":
			kind = SymbolConstant
		}
		return named(i+1, kind, scope, 0)
	}
	switch ctx.scope {
	case scopeType:
		j := i
		name, col := t[j].s, t[j].at
		if name == "*" && j+1 < len(t) {
			j++
			name, col = t[j].s, t[j].at
		}
		if name == "#" && j+1 < len(t) && t[j+1].ident() {
			j++
			name, col = "#"+t[j].s, t[j-1].at
		}
		if !t[j].ident() || controlKeywords[t[j].s] {
			return braceDecl{}, false
		}
		k := j + 1
		if s := tokAt(t, k); s == "?" || s == "!" {
			k++
		}
		switch tokAt(t, k) {
		case "(", "<":
			return braceDecl{name: name, col: col, kind: SymbolMethod, scope: scopeFunc, wait: 2}, true
		case "=", ":", ";", "":
			if strings.Contains(code[t[j].at:], "=>") {
				return braceDecl{name: name, col: col, kind: SymbolMethod, scope: scopeFunc, wait: 0}, true
			}
			return braceDecl{name: name, col: col, kind: SymbolField, scope: scopeBlock, wait: 0}, true
		}
	case scopeFields:
		if !t[i].ident() {
			return braceDecl{}, false
		}
		k := i + 1
		if tokAt(t, k) == "?" {
			k++
		}
		switch tokAt(t, k) {
		case "(", "<":
			return braceDecl{name: t[i].s, col: t[i].at, kind: SymbolMethod, scope: scopeFields, wait: 0}, true
		case ":":
			return braceDecl{name: t[i].s, col: t[i].at, kind: SymbolField, scope: scopeFields, wait: 0}, true
		}
	}
	return braceDecl{}, false
}

func rustDecl(code, raw string, t []symTok, ctx declContext) (braceDecl, bool) {
	i := 0
modifiers:
	for i < len(t) {
		switch t[i].s {
		case "pub":
			i++
			if tokAt(t, i) == "(" {
				i = skipParens(t, i)
			}
		case "async", "unsafe", "default":
			i++
		case "extern":
			i++
			for tokAt(t, i) == "\"" {
				i++
			}
		case "const":
			switch tokAt(t, i+1) {
			case "fn", "unsafe", "async", "extern":
				i++
			default:
				break modifiers
			}
		case "#":
			return braceDecl{}, false
		default:
			break modifiers
		}
	}
	named := func(j int, kind SymbolKind, scope braceScope, wait int) (braceDecl, bool) {
		if j >= len(t) || !t[j].ident() || t[j].s == "_" {
			return braceDecl{}, false
		}
		return braceDecl{name: t[j].s, col: t[j].at, kind: kind, scope: scope, wait: wait}, true
	}
	switch tokAt(t, i) {
	case "fn":
		kind := SymbolFunction
		if ctx.scope == scopeType {
			kind = SymbolMethod
		}
		return named(i+1, kind, scopeFunc, 3)
	case "struct", "union":
		return named(i+1, SymbolStruct, scopeFields, 2)
	case "enum":
		return named(i+1, SymbolEnum, scopeBlock, 2)
	case "trait":
		return named(i+1, SymbolInterface, scopeType, 2)
	case "type":
		return named(i+1, SymbolType, scopeBlock, 0)
	case "mod":
		return named(i+1, SymbolModule, scopeTop, 0)
	case "const":
		if ctx.scope == scopeFunc || ctx.scope == scopeBlock {
			break
		}
		return named(i+1, SymbolConstant, scopeBlock, 0)
	case "static":
		if ctx.scope == scopeFunc || ctx.scope == scopeBlock {
			break
		}
		j := i + 1
		if tokAt(t, j) == "mut" {
			j++
		}
		return named(j, SymbolVariable, scopeBlock, 0)
	case "macro_rules":
		if tokAt(t, i+1) == "!" {
			return named(i+2, SymbolMacro, scopeBlock, 1)
		}
	case "impl":
		if self := implSelf(t, i+1); self != "" {
			return braceDecl{name: self, col: t[i].at, frameName: self, kind: SymbolClass, scope: scopeType, hidden: true, wait: 3}, true
		}
	}
	if ctx.scope == scopeFields && i < len(t) && t[i].ident() && tokAt(t, i+1) == ":" {
		return braceDecl{name: t[i].s, col: t[i].at, kind: SymbolField, scope: scopeBlock, wait: 0}, true
	}
	return braceDecl{}, false
}

func implSelf(t []symTok, from int) string {
	j := skipAngles(t, from)
	end := len(t)
	for k := j; k < len(t); k++ {
		if t[k].s == "{" || t[k].s == "where" {
			end = k
			break
		}
		if t[k].s == "for" {
			j = k + 1
		}
	}
	self := ""
	for k := j; k < end; k++ {
		switch s := t[k].s; {
		case s == "<" || s == "(" || s == "[":
			return self
		case s == "&" || s == "mut" || s == "dyn" || s == "::" || s == "'":
		case t[k].ident():
			self = s
		default:
			return self
		}
	}
	return self
}

var cModifiers = map[string]bool{
	"static": true, "inline": true, "extern": true, "virtual": true, "explicit": true, "constexpr": true,
	"consteval": true, "friend": true, "typename": true, "__inline": true, "__forceinline": true,
	"_Noreturn": true, "register": true, "export": true,
}

func cDecl(code, raw string, t []symTok, ctx declContext) (braceDecl, bool) {
	if len(t) == 0 {
		return braceDecl{}, false
	}
	if t[0].s == "#" {
		if tokAt(t, 1) == "define" && len(t) > 2 && t[2].ident() {
			return braceDecl{name: t[2].s, col: t[2].at, kind: SymbolMacro, scope: scopeBlock, wait: 0}, true
		}
		return braceDecl{}, false
	}
	i := 0
	for i < len(t) {
		switch {
		case t[i].s == "extern" && tokAt(t, i+1) == "\"":
			return braceDecl{}, false
		case cModifiers[t[i].s]:
			i++
		case t[i].s == "template":
			i = skipAngles(t, i+1)
		case t[i].s == "[" && tokAt(t, i+1) == "[":
			for i < len(t) && t[i].s != "]" {
				i++
			}
			i += 2
		default:
			goto body
		}
	}
body:
	if i >= len(t) {
		return braceDecl{}, false
	}
	switch t[i].s {
	case "namespace":
		if i+1 < len(t) && t[i+1].ident() {
			return braceDecl{name: t[i+1].s, col: t[i+1].at, kind: SymbolModule, scope: scopeTop, wait: 2}, true
		}
		return braceDecl{}, false
	case "struct", "class", "union", "enum":
		if d, ok := cTypeDecl(t, i); ok {
			return d, true
		}
	case "typedef":
		if strings.Contains(code, "{") || !strings.Contains(code, ";") {
			return braceDecl{}, false
		}
		semi := firstOf(t, i, ";")
		for k := i; k+2 < len(t); k++ {
			if t[k].s == "(" && t[k+1].s == "*" && t[k+2].ident() {
				return braceDecl{name: t[k+2].s, col: t[k+2].at, kind: SymbolType, scope: scopeBlock}, true
			}
		}
		if semi > 0 && t[semi-1].ident() {
			return braceDecl{name: t[semi-1].s, col: t[semi-1].at, kind: SymbolType, scope: scopeBlock}, true
		}
		return braceDecl{}, false
	case "using":
		if i+2 < len(t) && t[i+1].ident() && t[i+2].s == "=" {
			return braceDecl{name: t[i+1].s, col: t[i+1].at, kind: SymbolType, scope: scopeBlock}, true
		}
		return braceDecl{}, false
	}
	return cFunction(raw, t, i, ctx)
}

func cTypeDecl(t []symTok, i int) (braceDecl, bool) {
	kind := map[string]SymbolKind{"struct": SymbolStruct, "class": SymbolClass, "union": SymbolStruct, "enum": SymbolEnum}[t[i].s]
	j := i + 1
	if t[i].s == "enum" && (tokAt(t, j) == "class" || tokAt(t, j) == "struct") {
		j++
	}
	for tokAt(t, j) == "alignas" || tokAt(t, j) == "__attribute__" {
		j = skipParens(t, j+1)
	}
	if j+1 < len(t) && t[j].ident() && t[j+1].ident() && t[j+1].s != "final" {
		next := tokAt(t, j+2)
		if next == "" || next == "{" || next == ":" || next == "final" {
			j++
		}
	}
	if j >= len(t) || !t[j].ident() {
		return braceDecl{}, false
	}
	switch tokAt(t, j+1) {
	case "", "{", ":", "final":
	default:
		return braceDecl{}, false
	}
	scope := scopeType
	if kind == SymbolEnum {
		scope = scopeBlock
	}
	return braceDecl{name: t[j].s, col: t[j].at, kind: kind, scope: scope, drop: true, wait: 2}, true
}

func cFunction(raw string, t []symTok, i int, ctx declContext) (braceDecl, bool) {
	if ctx.scope != scopeTop && ctx.scope != scopeType {
		return braceDecl{}, false
	}
	k := firstOf(t, i, "(")
	if k <= i {
		return braceDecl{}, false
	}
	for _, x := range t[i:k] {
		if x.s == "=" || x.s == "->" || controlKeywords[x.s] {
			return braceDecl{}, false
		}
	}
	nameIdx := k - 1
	name, col := t[nameIdx].s, t[nameIdx].at
	if tokAt(t, k-2) == "operator" {
		nameIdx = k - 2
		name, col = "operator"+t[k-1].s, t[k-2].at
	} else if !t[nameIdx].ident() || controlKeywords[name] {
		return braceDecl{}, false
	}
	j := nameIdx
	container, qualified := "", false
	if tokAt(t, j-1) == "~" {
		name, col = "~"+name, t[j-1].at
		j--
	}
	if tokAt(t, j-1) == "::" && j-2 >= i && t[j-2].ident() {
		container, qualified = t[j-2].s, true
		j -= 2
		for tokAt(t, j-1) == "::" && j-2 >= i && t[j-2].ident() {
			j -= 2
		}
	}
	prefix := t[i:j]
	switch {
	case len(prefix) > 0:
		if !typeishPrefix(prefix) {
			return braceDecl{}, false
		}
	case qualified:
	case ctx.scope == scopeType && strings.TrimPrefix(name, "~") == ctx.container:
	case ctx.scope == scopeTop && firstNonBlank(raw) == 0:
	default:
		return braceDecl{}, false
	}
	kind := SymbolFunction
	if qualified || ctx.scope == scopeType {
		kind = SymbolMethod
	}
	return braceDecl{name: name, col: col, kind: kind, container: container, hasContainer: qualified, scope: scopeFunc, drop: true, wait: 3}, true
}

var jvmModifiers = map[string]bool{
	"public": true, "private": true, "protected": true, "internal": true, "static": true, "final": true,
	"abstract": true, "sealed": true, "open": true, "override": true, "virtual": true, "async": true,
	"partial": true, "readonly": true, "data": true, "inline": true, "suspend": true, "synchronized": true,
	"native": true, "unsafe": true, "extern": true, "annotation": true, "inner": true, "value": true,
	"lateinit": true, "operator": true, "infix": true, "tailrec": true, "external": true, "actual": true,
	"expect": true, "fileprivate": true, "mutating": true, "required": true, "convenience": true,
	"strictfp": true, "transient": true, "volatile": true, "default": true, "implicit": true, "lazy": true,
	"case": true, "non-sealed": true, "@objc": true, "dynamic": true, "nonisolated": true, "factory": true,
	"companion": true, "covariant": true, "late": true,
}

var jvmTypeKinds = map[string]SymbolKind{
	"class": SymbolClass, "interface": SymbolInterface, "enum": SymbolEnum, "record": SymbolClass,
	"object": SymbolClass, "struct": SymbolStruct, "trait": SymbolInterface, "protocol": SymbolInterface,
	"extension": SymbolClass, "actor": SymbolClass, "mixin": SymbolClass,
}

func jvmDecl(code, raw string, t []symTok, ctx declContext) (braceDecl, bool) {
	i := 0
	for i < len(t) {
		switch {
		case t[i].s == "@" && i+1 < len(t) && t[i+1].ident():
			i += 2
			for tokAt(t, i) == "." && i+1 < len(t) && t[i+1].ident() {
				i += 2
			}
			if tokAt(t, i) == "(" {
				i = skipParens(t, i)
			}
		case t[i].s == "default" && tokAt(t, i+1) == ":":
			return braceDecl{}, false
		case jvmModifiers[t[i].s] && i+1 < len(t) && t[i+1].s != "(" && t[i+1].s != "=" && t[i+1].s != ":" && t[i+1].s != ".":
			i++
		default:
			goto body
		}
	}
body:
	if i >= len(t) {
		return braceDecl{}, false
	}
	s := t[i].s
	if kind, ok := jvmTypeKinds[s]; ok && tokAt(t, i-1) != "." {
		j := i + 1
		if s == "enum" && (tokAt(t, j) == "class" || tokAt(t, j) == "struct") {
			j++
		}
		if j < len(t) && t[j].ident() && !controlKeywords[t[j].s] {
			return braceDecl{name: t[j].s, col: t[j].at, kind: kind, scope: scopeType, wait: 2}, true
		}
		if s == "object" && tokAt(t, i-1) == "companion" {
			return braceDecl{name: "Companion", col: t[i].at, kind: kind, scope: scopeType, wait: 2}, true
		}
		return braceDecl{}, false
	}
	switch s {
	case "namespace":
		if i+1 < len(t) && t[i+1].ident() {
			return braceDecl{name: t[i+1].s, col: t[i+1].at, kind: SymbolModule, scope: scopeTop, wait: 2}, true
		}
		return braceDecl{}, false
	case "fun", "func", "function", "def":
		k := firstOf(t, i+1, "(")
		if k < 0 {
			return braceDecl{}, false
		}
		j := identBefore(t, k)
		if j <= i {
			return braceDecl{}, false
		}
		kind := SymbolFunction
		if ctx.scope == scopeType {
			kind = SymbolMethod
		}
		return braceDecl{name: t[j].s, col: t[j].at, kind: kind, scope: scopeFunc, wait: 2}, true
	case "const", "val", "var", "let":
		if ctx.scope != scopeTop && ctx.scope != scopeType {
			return braceDecl{}, false
		}
		j := i + 1
		if s == "const" && (tokAt(t, j) == "val" || tokAt(t, j) == "var") {
			j++
		}
		if j+1 < len(t) && t[j].ident() && t[j+1].ident() && s == "const" {
			j++
		}
		if j >= len(t) || !t[j].ident() {
			return braceDecl{}, false
		}
		kind := SymbolVariable
		switch {
		case ctx.scope == scopeType:
			kind = SymbolField
		case s != "var":
			kind = SymbolConstant
		}
		if s == "const" {
			kind = SymbolConstant
		}
		return braceDecl{name: t[j].s, col: t[j].at, kind: kind, scope: scopeBlock, wait: 0}, true
	}
	if ctx.scope != scopeType && !(ctx.scope == scopeTop && firstNonBlank(raw) == 0) {
		return braceDecl{}, false
	}
	k := firstOf(t, i, "(")
	if k < 0 {
		return braceDecl{}, false
	}
	for _, x := range t[i:k] {
		if x.s == "=" || x.s == "->" || x.s == "=>" || controlKeywords[x.s] {
			return braceDecl{}, false
		}
	}
	j := identBefore(t, k)
	if j < i || controlKeywords[t[j].s] {
		return braceDecl{}, false
	}
	prefix := t[i:j]
	switch {
	case len(prefix) > 0 && typeishPrefix(prefix):
	case len(prefix) == 0 && ctx.scope == scopeType && t[j].s == ctx.container:
	default:
		return braceDecl{}, false
	}
	kind := SymbolMethod
	drop := false
	if ctx.scope == scopeTop {
		kind, drop = SymbolFunction, true
	}
	return braceDecl{name: t[j].s, col: t[j].at, kind: kind, scope: scopeFunc, drop: drop, wait: 2}, true
}

func shellDecl(code, raw string, t []symTok, ctx declContext) (braceDecl, bool) {
	if len(t) >= 2 && t[0].s == "function" && t[1].ident() {
		return braceDecl{name: shellName(code, t[1].at), col: t[1].at, kind: SymbolFunction, scope: scopeFunc, wait: 2}, true
	}
	if len(t) >= 3 && t[0].ident() && t[1].s == "(" && t[2].s == ")" {
		return braceDecl{name: t[0].s, col: t[0].at, kind: SymbolFunction, scope: scopeFunc, wait: 2}, true
	}
	return braceDecl{}, false
}

func shellName(code string, at int) string {
	end := at
	for end < len(code) && (isIdentByte(code[end]) || code[end] == '-' || code[end] == ':' || code[end] == '.') {
		end++
	}
	return code[at:end]
}
