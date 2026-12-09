package code

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"mdoffice/internal/core/buffer"
)

type goExtractor struct {
	fset  *token.FileSet
	src   string
	lines []string
	out   []Symbol
}

func goSymbols(lines []string) []Symbol {
	src := strings.Join(lines, "\n")
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil || f == nil {
		return goFallback(lines)
	}
	x := &goExtractor{fset: fset, src: src, lines: lines}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			x.function(d)
		case *ast.GenDecl:
			x.general(d)
		}
	}
	return x.out
}

func (x *goExtractor) pos(p token.Pos) buffer.Pos {
	at := x.fset.Position(p)
	return buffer.Pos{Line: at.Line - 1, Col: at.Column - 1}
}

func (x *goExtractor) offset(p token.Pos) int { return x.fset.Position(p).Offset }

func (x *goExtractor) ident(id *ast.Ident) buffer.Range {
	start := x.pos(id.Pos())
	return buffer.Range{Start: start, End: buffer.Pos{Line: start.Line, Col: start.Col + len(id.Name)}}
}

func (x *goExtractor) span(from, to token.Pos) buffer.Range {
	return buffer.Range{Start: x.pos(from), End: x.pos(to)}
}

func (x *goExtractor) lineDetail(p token.Pos) string {
	line := x.pos(p).Line
	if line < 0 || line >= len(x.lines) {
		return ""
	}
	return symbolDetail(x.lines[line])
}

func (x *goExtractor) add(s Symbol) { x.out = append(x.out, s) }

func (x *goExtractor) function(d *ast.FuncDecl) {
	kind, container := SymbolFunction, ""
	if d.Recv != nil && len(d.Recv.List) > 0 {
		kind, container = SymbolMethod, receiverName(d.Recv.List[0].Type)
	}
	end := d.Type.End()
	if d.Body != nil {
		end = d.Body.Lbrace
	}
	detail := x.src[x.offset(d.Type.Pos()):x.offset(end)]
	if nl := strings.IndexByte(detail, '\n'); nl >= 0 {
		detail = detail[:nl]
	}
	x.add(Symbol{
		Name: d.Name.Name, Kind: kind, Container: container,
		Range: x.span(d.Pos(), d.End()), Select: x.ident(d.Name), Detail: symbolDetail(detail),
	})
}

func receiverName(e ast.Expr) string {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.ParenExpr:
			e = t.X
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t.Name
		default:
			return ""
		}
	}
}

func (x *goExtractor) general(d *ast.GenDecl) {
	grouped := d.Lparen.IsValid()
	for _, spec := range d.Specs {
		from, to := d.Pos(), d.End()
		if grouped {
			from, to = spec.Pos(), spec.End()
		}
		switch s := spec.(type) {
		case *ast.TypeSpec:
			x.typeSpec(s, x.span(from, to))
		case *ast.ValueSpec:
			kind := SymbolVariable
			if d.Tok == token.CONST {
				kind = SymbolConstant
			}
			for _, n := range s.Names {
				if n.Name == "_" {
					continue
				}
				x.add(Symbol{Name: n.Name, Kind: kind, Range: x.span(from, to), Select: x.ident(n), Detail: x.lineDetail(n.Pos())})
			}
		}
	}
}

func (x *goExtractor) typeSpec(s *ast.TypeSpec, r buffer.Range) {
	kind := SymbolType
	switch s.Type.(type) {
	case *ast.StructType:
		kind = SymbolStruct
	case *ast.InterfaceType:
		kind = SymbolInterface
	}
	x.add(Symbol{Name: s.Name.Name, Kind: kind, Range: r, Select: x.ident(s.Name), Detail: x.lineDetail(s.Name.Pos())})
	switch t := s.Type.(type) {
	case *ast.StructType:
		x.members(s.Name.Name, t.Fields, SymbolField)
	case *ast.InterfaceType:
		x.members(s.Name.Name, t.Methods, SymbolMethod)
	}
}

func (x *goExtractor) members(owner string, fields *ast.FieldList, named SymbolKind) {
	if fields == nil {
		return
	}
	for _, f := range fields.List {
		kind := named
		if _, isFunc := f.Type.(*ast.FuncType); !isFunc && named == SymbolMethod {
			kind = SymbolField
		}
		r := x.span(f.Pos(), f.End())
		if len(f.Names) == 0 {
			if id := embeddedIdent(f.Type); id != nil {
				x.add(Symbol{Name: id.Name, Kind: SymbolField, Container: owner, Depth: 1, Range: r, Select: x.ident(id), Detail: x.lineDetail(id.Pos())})
			}
			continue
		}
		for _, n := range f.Names {
			x.add(Symbol{Name: n.Name, Kind: kind, Container: owner, Depth: 1, Range: r, Select: x.ident(n), Detail: x.lineDetail(n.Pos())})
		}
	}
}

func embeddedIdent(e ast.Expr) *ast.Ident {
	for {
		switch t := e.(type) {
		case *ast.StarExpr:
			e = t.X
		case *ast.SelectorExpr:
			return t.Sel
		case *ast.IndexExpr:
			e = t.X
		case *ast.IndexListExpr:
			e = t.X
		case *ast.Ident:
			return t
		default:
			return nil
		}
	}
}

func goFallback(lines []string) []Symbol {
	code := stripSource(lines, goComments)
	var out []Symbol
	group := SymbolUnknown
	for ln, c := range code {
		if blankLine(c) {
			continue
		}
		t := symTokens(c, maxTokensOnLine)
		if group != SymbolUnknown {
			if firstNonBlank(c) == 0 && t[0].s == ")" {
				group = SymbolUnknown
				continue
			}
			if firstNonBlank(c) > 0 && t[0].ident() && t[0].s != "_" && indentWidth(c) <= 8 {
				kind := group
				if group == SymbolType {
					kind = goTypeKind(t)
				}
				out = append(out, goLineSymbol(lines, ln, t[0], kind, ""))
			}
			continue
		}
		if firstNonBlank(c) != 0 {
			continue
		}
		switch t[0].s {
		case "func":
			if s, ok := goFallbackFunc(lines, code, ln, t); ok {
				out = append(out, s)
			}
		case "type", "const", "var":
			kind := map[string]SymbolKind{"type": SymbolType, "const": SymbolConstant, "var": SymbolVariable}[t[0].s]
			if tokAt(t, 1) == "(" {
				group = kind
				continue
			}
			if len(t) > 1 && t[1].ident() && t[1].s != "_" {
				if kind == SymbolType {
					kind = goTypeKind(t[1:])
				}
				s := goLineSymbol(lines, ln, t[1], kind, "")
				s.Range.End = goBlockEnd(lines, code, ln)
				out = append(out, s)
			}
		}
	}
	return out
}

func goTypeKind(t []symTok) SymbolKind {
	for _, k := range t[1:] {
		switch k.s {
		case "struct":
			return SymbolStruct
		case "interface":
			return SymbolInterface
		case "=":
			return SymbolType
		}
	}
	return SymbolType
}

func goLineSymbol(lines []string, ln int, name symTok, kind SymbolKind, container string) Symbol {
	raw := lines[ln]
	return Symbol{
		Name: name.s, Kind: kind, Container: container,
		Range:  buffer.Range{Start: buffer.Pos{Line: ln, Col: firstNonBlank(raw)}, End: buffer.Pos{Line: ln, Col: len(raw)}},
		Select: lineSpan(ln, name.at, name.at+len(name.s)), Detail: symbolDetail(raw),
	}
}

func goFallbackFunc(lines, code []string, ln int, t []symTok) (Symbol, bool) {
	i := 1
	container := ""
	kind := SymbolFunction
	if tokAt(t, 1) == "(" {
		end := skipParens(t, 1)
		var idents []string
		for _, k := range t[2:max(end-1, 2)] {
			if k.s == "[" {
				break
			}
			if k.ident() {
				idents = append(idents, k.s)
			}
		}
		if len(idents) > 0 {
			container = idents[len(idents)-1]
		}
		kind, i = SymbolMethod, end
	}
	if i >= len(t) || !t[i].ident() {
		return Symbol{}, false
	}
	s := goLineSymbol(lines, ln, t[i], kind, container)
	s.Range.End = goBlockEnd(lines, code, ln)
	return s, true
}

func goBlockEnd(lines, code []string, ln int) buffer.Pos {
	if !strings.HasSuffix(strings.TrimRight(code[ln], " \t"), "{") {
		return buffer.Pos{Line: ln, Col: len(lines[ln])}
	}
	for j := ln + 1; j < len(code); j++ {
		if strings.HasPrefix(code[j], "}") {
			return buffer.Pos{Line: j, Col: 1}
		}
		if j > ln && firstNonBlank(code[j]) == 0 && !blankLine(code[j]) {
			if f := symTokens(code[j], 1); len(f) > 0 && (f[0].s == "func" || f[0].s == "type") {
				return buffer.Pos{Line: j - 1, Col: len(lines[j-1])}
			}
		}
	}
	last := len(lines) - 1
	return buffer.Pos{Line: last, Col: len(lines[last])}
}
