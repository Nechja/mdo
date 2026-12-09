package sheet

import (
	"strings"
)

type node interface{}

type numberNode struct{ value float64 }

type stringNode struct{ value string }

type boolNode struct{ value bool }

type blankNode struct{}

type errorNode struct{ code ErrorCode }

type nameNode struct{ name string }

type areaKind uint8

const (
	areaCell areaKind = iota
	areaCells
	areaColumns
	areaRows
)

type refNode struct {
	sheet     string
	nameStart int
	nameEnd   int
	kind      areaKind
	from      address
	to        address
	start     int
	end       int
}

type unaryNode struct {
	negate  bool
	operand node
}

type percentNode struct{ operand node }

type binaryNode struct {
	op    string
	left  node
	right node
}

type callNode struct {
	name string
	args []node
}

const maxFormulaDepth = 256

type parser struct {
	tokens  []token
	next    int
	depth   int
	failure *FormulaError
}

func parseFormula(source string, start int, decimalComma bool) (node, *FormulaError) {
	tokens, failure := tokenize(source, start, decimalComma)
	if failure != nil {
		return nil, failure
	}
	p := &parser{tokens: tokens}
	if p.peek().kind == tokenEnd {
		return nil, &FormulaError{"empty formula", p.peek().pos}
	}
	root := p.comparison()
	if p.failure == nil && p.peek().kind != tokenEnd {
		p.fail(p.peek(), "unexpected "+describe(p.peek()))
	}
	if p.failure != nil {
		return nil, p.failure
	}
	return root, nil
}

func describe(t token) string {
	switch t.kind {
	case tokenEnd:
		return "end of formula"
	case tokenString:
		return "text"
	}
	return "'" + t.text + "'"
}

func (p *parser) peek() token { return p.tokens[p.next] }

func (p *parser) peekAt(offset int) token {
	if p.next+offset >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[p.next+offset]
}

func (p *parser) advance() token {
	t := p.tokens[p.next]
	if t.kind != tokenEnd {
		p.next++
	}
	return t
}

func (p *parser) fail(at token, message string) node {
	if p.failure == nil {
		p.failure = &FormulaError{message, at.pos}
	}
	return blankNode{}
}

func (p *parser) operator(candidates ...string) (string, bool) {
	t := p.peek()
	if p.failure != nil || t.kind != tokenOperator {
		return "", false
	}
	for _, candidate := range candidates {
		if t.text == candidate {
			p.advance()
			return candidate, true
		}
	}
	return "", false
}

func (p *parser) enter() bool {
	p.depth++
	if p.depth > maxFormulaDepth {
		p.fail(p.peek(), "formula is nested too deeply")
		return false
	}
	return true
}

func (p *parser) binaryLevel(operand func() node, operators ...string) node {
	left := operand()
	for {
		op, ok := p.operator(operators...)
		if !ok {
			return left
		}
		left = binaryNode{op: op, left: left, right: operand()}
	}
}

func (p *parser) comparison() node {
	if !p.enter() {
		return blankNode{}
	}
	defer func() { p.depth-- }()
	return p.binaryLevel(p.concatenation, "=", "<>", "<=", ">=", "<", ">")
}

func (p *parser) concatenation() node { return p.binaryLevel(p.additive, "&") }

func (p *parser) additive() node { return p.binaryLevel(p.multiplicative, "+", "-") }

func (p *parser) multiplicative() node { return p.binaryLevel(p.unary, "*", "/") }

func (p *parser) unary() node {
	if !p.enter() {
		return blankNode{}
	}
	defer func() { p.depth-- }()
	if op, ok := p.operator("-", "+"); ok {
		return unaryNode{negate: op == "-", operand: p.unary()}
	}
	base := p.postfix()
	if _, ok := p.operator("^"); ok {
		return binaryNode{op: "^", left: base, right: p.unary()}
	}
	return base
}

func (p *parser) postfix() node {
	operand := p.primary()
	for {
		if _, ok := p.operator("%"); !ok {
			return operand
		}
		operand = percentNode{operand}
	}
}

func (p *parser) primary() node {
	if p.failure != nil {
		return blankNode{}
	}
	t := p.peek()
	switch t.kind {
	case tokenNumber:
		if allDigits(t.text) && p.peekAt(1).kind == tokenColon {
			return p.reference("")
		}
		p.advance()
		return numberNode{t.number}
	case tokenString:
		p.advance()
		return stringNode{t.text}
	case tokenErrorLiteral:
		p.advance()
		return errorNode{ErrorCode(t.text)}
	case tokenOpen:
		p.advance()
		inner := p.comparison()
		if p.failure == nil && p.peek().kind != tokenClose {
			return p.fail(p.peek(), "expected ')' but found "+describe(p.peek()))
		}
		p.advance()
		return inner
	case tokenWord:
		return p.word()
	}
	return p.fail(t, "unexpected "+describe(t))
}

func (p *parser) word() node {
	t := p.peek()
	following := p.peekAt(1).kind
	name, quoted := strings.CutPrefix(t.text, "'")
	if quoted && following != tokenBang {
		return p.fail(t, "a quoted sheet name needs ! and a cell after it, like 'costs'!B2")
	}
	if following == tokenBang {
		p.advance()
		p.advance()
		qualified := p.reference(strings.TrimSuffix(name, "'"))
		if ref, ok := qualified.(refNode); ok {
			ref.nameStart, ref.nameEnd = t.pos, t.end()
			return ref
		}
		return qualified
	}
	if following == tokenOpen {
		p.advance()
		p.advance()
		return p.call(t)
	}
	if parsed, ok := parseAddress(t.text); ok && (parsed.hasRow || following == tokenColon) {
		return p.reference("")
	}
	p.advance()
	switch strings.ToUpper(t.text) {
	case "TRUE":
		return boolNode{true}
	case "FALSE":
		return boolNode{false}
	}
	return nameNode{t.text}
}

func (p *parser) call(name token) node {
	call := callNode{name: strings.ToUpper(name.text)}
	if p.peek().kind == tokenClose {
		p.advance()
		return call
	}
	for p.failure == nil {
		if kind := p.peek().kind; kind == tokenSeparator || kind == tokenClose {
			call.args = append(call.args, blankNode{})
		} else {
			call.args = append(call.args, p.comparison())
		}
		if p.failure != nil {
			break
		}
		t := p.advance()
		if t.kind == tokenClose {
			return call
		}
		if t.kind != tokenSeparator {
			return p.fail(t, "expected ',' or ')' but found "+describe(t))
		}
	}
	return call
}

func (p *parser) endpoint() (parsedAddress, token, bool) {
	t := p.peek()
	if t.kind != tokenWord && !(t.kind == tokenNumber && allDigits(t.text)) {
		return parsedAddress{}, t, false
	}
	parsed, ok := parseAddress(t.text)
	if !ok {
		return parsedAddress{}, t, false
	}
	p.advance()
	return parsed, t, true
}

func (p *parser) reference(sheet string) node {
	first, firstToken, ok := p.endpoint()
	if !ok {
		return p.fail(firstToken, "expected a cell reference but found "+describe(firstToken))
	}
	ref := refNode{sheet: sheet, from: first.address, to: first.address, start: firstToken.pos, end: firstToken.end()}
	if p.peek().kind != tokenColon {
		if !first.hasCol || !first.hasRow {
			return p.fail(firstToken, "incomplete cell reference '"+firstToken.text+"'")
		}
		return ref
	}
	p.advance()
	second, secondToken, ok := p.endpoint()
	if !ok || second.hasCol != first.hasCol || second.hasRow != first.hasRow {
		return p.fail(secondToken, "range must end with the same kind of reference it starts with")
	}
	ref.to = second.address
	ref.end = secondToken.end()
	switch {
	case first.hasCol && first.hasRow:
		ref.kind = areaCells
	case first.hasCol:
		ref.kind = areaColumns
	default:
		ref.kind = areaRows
	}
	return ref
}
