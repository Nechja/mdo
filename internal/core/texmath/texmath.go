package texmath

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"mdoffice/internal/core/markup"
)

const (
	MaxSource = 16 << 10
	maxDepth  = 48
	empty     = "<mrow></mrow>"
)

type stops uint8

const (
	stopBrace stops = 1 << iota
	stopBracket
	stopCell
	stopRight
)

type parser struct {
	src     string
	pos     int
	depth   int
	envs    int
	variant string
}

var lengthPattern = regexp.MustCompile(`^-?[0-9]{0,3}(\.[0-9]{1,4})?(em|ex|pt|px|mm|cm|mu)$`)

func MathML(tex string, display bool) string {
	tex = strings.ReplaceAll(strings.ToValidUTF8(tex, "�"), "\x00", "�")
	open := "<math>"
	if display {
		open = `<math display="block">`
	}
	return open + "<semantics>" + convert(tex) + `<annotation encoding="application/x-tex">` + esc(tex) + "</annotation></semantics></math>"
}

func convert(tex string) (out string) {
	if len(tex) > MaxSource {
		return "<mrow>" + unknown(tex) + "</mrow>"
	}
	defer func() {
		if recover() != nil {
			out = "<mrow>" + unknown(tex) + "</mrow>"
		}
	}()
	p := &parser{src: tex}
	items := []string{p.layout(p.table())}
	if !p.eof() {
		items = append(items, p.bail())
	}
	return mrow(items)
}

func (p *parser) layout(rows [][]string) string {
	if len(rows) == 1 && len(rows[0]) == 1 {
		return rows[0][0]
	}
	align := ""
	for _, row := range rows {
		if len(row) > 1 {
			align = "rl"
		}
	}
	return mtable(rows, align, true)
}

func esc(s string) string { return markup.Escape(s) }

func unknown(source string) string {
	return `<mtext class="tex-unknown">` + esc(source) + "</mtext>"
}

func mrow(items []string) string {
	if len(items) == 1 && strings.HasPrefix(items[0], "<mrow>") && strings.HasSuffix(items[0], "</mrow>") {
		return items[0]
	}
	return "<mrow>" + strings.Join(items, "") + "</mrow>"
}

func mo(text string, attrs string) string {
	return "<mo" + attrs + ">" + esc(text) + "</mo>"
}

func (p *parser) eof() bool { return p.pos >= len(p.src) }

func (p *parser) peek() rune {
	if p.eof() {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(p.src[p.pos:])
	return r
}

func (p *parser) next() rune {
	r, size := utf8.DecodeRuneInString(p.src[p.pos:])
	p.pos += size
	return r
}

func (p *parser) skipSpace() {
	for !p.eof() && strings.IndexByte(" \t\r\n", p.src[p.pos]) >= 0 {
		p.pos++
	}
}

func (p *parser) peekCommand() string {
	if p.eof() || p.src[p.pos] != '\\' {
		return ""
	}
	save := p.pos
	name := p.command()
	p.pos = save
	return name
}

func (p *parser) command() string {
	p.pos++
	if p.eof() {
		return "\\"
	}
	start := p.pos
	for !p.eof() && isASCIILetter(p.src[p.pos]) {
		p.pos++
	}
	if p.pos == start {
		p.next()
		return p.src[start:p.pos]
	}
	if !p.eof() && p.src[p.pos] == '*' && (p.src[start:p.pos] == "operatorname") {
		p.pos++
	}
	return p.src[start:p.pos]
}

func isASCIILetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func (p *parser) bail() string {
	rest := p.src[p.pos:]
	p.pos = len(p.src)
	return unknown(rest)
}

func (p *parser) atStop(s stops) bool {
	if p.eof() {
		return true
	}
	switch p.src[p.pos] {
	case '}':
		return s&stopBrace != 0
	case ']':
		return s&stopBracket != 0
	case '&':
		return s&stopCell != 0
	case '\\':
		switch p.peekCommand() {
		case "\\", "cr":
			return s&stopCell != 0
		case "end":
			return p.envs > 0
		case "right":
			return s&stopRight != 0
		}
	}
	return false
}

func (p *parser) items(s stops) []string {
	var out []string
	for {
		p.skipSpace()
		if p.atStop(s) {
			return out
		}
		if p.depth > maxDepth {
			return append(out, p.bail())
		}
		switch name := p.peekCommand(); name {
		case "displaystyle", "textstyle", "scriptstyle", "scriptscriptstyle":
			p.command()
			attr := ` displaystyle="false"`
			if name == "displaystyle" {
				attr = ` displaystyle="true"`
			}
			p.depth++
			rest := p.items(s)
			p.depth--
			return append(out, "<mrow"+attr+">"+strings.Join(rest, "")+"</mrow>")
		case "bf", "it", "rm", "cal", "sf", "tt":
			p.command()
			save := p.variant
			p.variant = oldVariants[name]
			p.depth++
			rest := p.items(s)
			p.depth--
			p.variant = save
			return append(out, rest...)
		}
		base, limits, function := p.atom(s)
		item := p.scripts(base, limits)
		if function {
			p.skipSpace()
			if !p.eof() && !strings.ContainsRune("([{|", p.peek()) && p.peekCommand() != "left" {
				item += `<mspace width="0.1667em"/>`
			}
		}
		out = append(out, item)
	}
}

func (p *parser) scripts(base string, limits bool) string {
	var sub, sup, primes string
	for {
		p.skipSpace()
		switch p.peekCommand() {
		case "limits":
			p.command()
			limits = true
			continue
		case "nolimits":
			p.command()
			limits = false
			continue
		}
		if p.eof() {
			break
		}
		c := p.src[p.pos]
		if c == '^' && sup == "" {
			p.pos++
			sup = p.arg()
			continue
		}
		if c == '_' && sub == "" {
			p.pos++
			sub = p.arg()
			continue
		}
		if c == '\'' && sup == "" {
			p.pos++
			primes += "′"
			continue
		}
		break
	}
	if primes != "" {
		sup = mo(primes, "") + sup
		if sup != mo(primes, "") {
			sup = "<mrow>" + sup + "</mrow>"
		}
	}
	if sub == "" && sup == "" {
		return base
	}
	if base == "" {
		base = empty
	}
	under, over, both := "msub", "msup", "msubsup"
	if limits {
		under, over, both = "munder", "mover", "munderover"
	}
	switch {
	case sup == "":
		return "<" + under + ">" + base + sub + "</" + under + ">"
	case sub == "":
		return "<" + over + ">" + base + sup + "</" + over + ">"
	}
	return "<" + both + ">" + base + sub + sup + "</" + both + ">"
}

func (p *parser) arg() string {
	p.skipSpace()
	if p.eof() {
		return empty
	}
	switch c := p.src[p.pos]; {
	case c == '{':
		return p.group()
	case strings.IndexByte("}]^_&", c) >= 0:
		return empty
	case c >= '0' && c <= '9':
		p.pos++
		return "<mn>" + string(styled(rune(c), p.variant)) + "</mn>"
	}
	switch p.peekCommand() {
	case "\\", "cr", "end", "right":
		return empty
	}
	base, _, _ := p.atom(0)
	if base == "" {
		return empty
	}
	return base
}

func (p *parser) group() string {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxDepth {
		return p.bail()
	}
	p.pos++
	inner := p.items(stopBrace)
	if !p.eof() && p.src[p.pos] == '}' {
		p.pos++
	}
	return "<mrow>" + strings.Join(inner, "") + "</mrow>"
}

func (p *parser) atom(s stops) (out string, limits, function bool) {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxDepth {
		return p.bail(), false, false
	}
	c := p.src[p.pos]
	switch {
	case c == '{':
		return p.group(), false, false
	case c == '^' || c == '_' || c == '\'':
		return "", false, false
	case c == '\\':
		return p.control(s)
	case c >= '0' && c <= '9' || c == '.' && p.pos+1 < len(p.src) && p.src[p.pos+1] >= '0' && p.src[p.pos+1] <= '9':
		return p.number(), false, false
	case c == '}' || c == ']' || c == '&':
		p.pos++
		if c == ']' {
			return mo("]", ` stretchy="false"`), false, false
		}
		return unknown(string(c)), false, false
	}
	r := p.next()
	if unicode.IsLetter(r) {
		return p.identifier(r), false, false
	}
	return p.operator(r), false, false
}

func (p *parser) number() string {
	start := p.pos
	for !p.eof() {
		c := p.src[p.pos]
		if c >= '0' && c <= '9' || c == '.' && p.pos+1 < len(p.src) && p.src[p.pos+1] >= '0' && p.src[p.pos+1] <= '9' {
			p.pos++
			continue
		}
		break
	}
	var b strings.Builder
	for _, r := range p.src[start:p.pos] {
		b.WriteRune(styled(r, p.variant))
	}
	return "<mn>" + esc(b.String()) + "</mn>"
}

func (p *parser) identifier(r rune) string {
	if p.variant == "normal" {
		return `<mi mathvariant="normal">` + esc(string(r)) + "</mi>"
	}
	return "<mi>" + esc(string(styled(r, p.variant))) + "</mi>"
}

func (p *parser) operator(r rune) string {
	switch r {
	case '-':
		return mo("−", "")
	case '*':
		return mo("∗", "")
	case '~':
		return "<mtext> </mtext>"
	case '\'':
		return mo("′", "")
	}
	text := string(r)
	if plainDelimiters[text] {
		return mo(text, ` stretchy="false"`)
	}
	return mo(text, "")
}

func (p *parser) control(s stops) (string, bool, bool) {
	start := p.pos
	name := p.command()
	if text, ok := greek[name]; ok {
		return "<mi>" + text + "</mi>", false, false
	}
	if text, ok := upperGreek[name]; ok {
		if p.variant == "bold" || p.variant == "italic" {
			return "<mi>" + text + "</mi>", false, false
		}
		return `<mi mathvariant="normal">` + text + "</mi>", false, false
	}
	if text, ok := identifiers[name]; ok {
		return `<mi mathvariant="normal">` + esc(text) + "</mi>", false, false
	}
	if op, ok := bigOperators[name]; ok {
		attrs := ` largeop="true"`
		if op.limits {
			attrs += ` movablelimits="true"`
		}
		return mo(op.symbol, attrs), op.limits, false
	}
	if limits, ok := functions[name]; ok {
		text := name
		if long, ok := functionNames[name]; ok {
			text = long
		}
		return p.function(text, limits)
	}
	if width, ok := spaces[name]; ok {
		return `<mspace width="` + width + `"/>`, false, false
	}
	if text, ok := delimiters[name]; ok && plainDelimiters[text] {
		return mo(text, ` stretchy="false"`), false, false
	}
	if text, ok := operators[name]; ok {
		return mo(text, ""), false, false
	}
	if text, ok := delimiters[name]; ok {
		return mo(text, ""), false, false
	}
	if a, ok := accents[name]; ok {
		return p.accent(a), a.limits, false
	}
	if v, ok := variants[name]; ok {
		save := p.variant
		p.variant = v
		body := p.arg()
		p.variant = save
		return body, false, false
	}
	switch name {
	case "frac", "dfrac", "tfrac", "cfrac":
		num, den := p.arg(), p.arg()
		frac := "<mfrac>" + num + den + "</mfrac>"
		switch name {
		case "dfrac", "cfrac":
			return `<mrow displaystyle="true">` + frac + "</mrow>", false, false
		case "tfrac":
			return `<mrow displaystyle="false">` + frac + "</mrow>", false, false
		}
		return frac, false, false
	case "binom", "dbinom", "tbinom":
		top, bottom := p.arg(), p.arg()
		return "<mrow>" + mo("(", "") + `<mfrac linethickness="0">` + top + bottom + "</mfrac>" + mo(")", "") + "</mrow>", false, false
	case "sqrt":
		return p.root(), false, false
	case "left":
		return p.fenced(), false, false
	case "right":
		return p.fence(p.delimiter()), false, false
	case "middle":
		return p.fence(p.delimiter()), false, false
	case "big", "Big", "bigg", "Bigg", "bigl", "Bigl", "biggl", "Biggl", "bigr", "Bigr", "biggr", "Biggr", "bigm", "Bigm", "biggm", "Biggm":
		return p.sized(name), false, false
	case "text", "textrm", "textup", "textnormal", "mbox", "hbox", "textsf", "texttt":
		return "<mtext>" + p.text() + "</mtext>", false, false
	case "textbf":
		return `<mtext style="font-weight:bold">` + p.text() + "</mtext>", false, false
	case "textit", "emph":
		return `<mtext style="font-style:italic">` + p.text() + "</mtext>", false, false
	case "operatorname", "operatorname*":
		return p.function(p.raw(), name == "operatorname*")
	case "mod", "bmod":
		return mo("mod", ` lspace="0.2222em" rspace="0.2222em"`), false, false
	case "pmod":
		return `<mrow><mspace width="1em"/>` + mo("(", "") + mo("mod", ` rspace="0.3333em"`) + p.arg() + mo(")", "") + "</mrow>", false, false
	case "overset", "stackrel":
		over, base := p.arg(), p.arg()
		return "<mover>" + base + over + "</mover>", false, false
	case "underset":
		under, base := p.arg(), p.arg()
		return "<munder>" + base + under + "</munder>", false, false
	case "not":
		return p.not(), false, false
	case "begin":
		return p.environment(), false, false
	case "end":
		p.pos = start
		return p.strayEnd(), false, false
	case "\\", "cr":
		return unknown("\\" + name), false, false
	case "hspace", "mspace", "kern", "hskip":
		width := strings.TrimSpace(p.raw())
		if !lengthPattern.MatchString(width) {
			width = "1em"
		}
		return `<mspace width="` + strings.Replace(width, "mu", "em", 1) + `"/>`, false, false
	case "label":
		p.raw()
		return "", false, false
	case "tag":
		return `<mspace width="2em"/><mtext>(` + esc(p.raw()) + ")</mtext>", false, false
	case "nonumber", "notag", "hline", "hdashline", "limits", "nolimits", "relax", "displaylimits", "allowbreak", "nobreak", "strut":
		return "", false, false
	case "boxed", "fbox":
		return `<mrow style="border:1px solid;padding:0.2em">` + p.arg() + "</mrow>", false, false
	case "phantom":
		return `<mrow style="visibility:hidden">` + p.arg() + "</mrow>", false, false
	case "cancel":
		return `<mrow style="text-decoration:line-through">` + p.arg() + "</mrow>", false, false
	}
	return unknown(p.src[start:p.pos]), false, false
}

func (p *parser) function(text string, limits bool) (string, bool, bool) {
	if limits {
		return mo(text, ` movablelimits="true" form="prefix" lspace="0" rspace="0.1667em"`), true, false
	}
	return `<mi>` + esc(text) + "</mi>", false, true
}

func (p *parser) root() string {
	p.skipSpace()
	if !p.eof() && p.src[p.pos] == '[' {
		p.pos++
		p.depth++
		index := p.items(stopBracket | stopBrace)
		p.depth--
		if !p.eof() && p.src[p.pos] == ']' {
			p.pos++
		}
		return "<mroot>" + p.arg() + mrow(index) + "</mroot>"
	}
	return "<msqrt>" + p.arg() + "</msqrt>"
}

func (p *parser) delimiter() string {
	p.skipSpace()
	if p.eof() {
		return ""
	}
	if p.src[p.pos] == '\\' {
		start := p.pos
		name := p.command()
		if text, ok := delimiters[name]; ok {
			return text
		}
		if text, ok := operators[name]; ok {
			return text
		}
		return p.src[start:p.pos]
	}
	r := p.next()
	switch r {
	case '.':
		return ""
	case '<':
		return "⟨"
	case '>':
		return "⟩"
	}
	return string(r)
}

func (p *parser) fence(text string) string {
	if text == "" {
		return ""
	}
	return mo(text, ` fence="true" stretchy="true" symmetric="true"`)
}

func (p *parser) fenced() string {
	p.depth++
	defer func() { p.depth-- }()
	if p.depth > maxDepth {
		return p.bail()
	}
	open := p.delimiter()
	inner := p.items(stopRight | stopBrace)
	close := ""
	if p.peekCommand() == "right" {
		p.command()
		close = p.delimiter()
	}
	return "<mrow>" + p.fence(open) + strings.Join(inner, "") + p.fence(close) + "</mrow>"
}

var bigSizes = map[byte]string{'b': "1.2em", 'B': "1.8em"}

func (p *parser) sized(name string) string {
	size := bigSizes[name[0]]
	if strings.HasPrefix(name, "bigg") {
		size = "2.4em"
	} else if strings.HasPrefix(name, "Bigg") {
		size = "3em"
	}
	text := p.delimiter()
	if text == "" {
		return ""
	}
	return mo(text, ` fence="true" stretchy="true" symmetric="true" minsize="`+size+`" maxsize="`+size+`"`)
}

func (p *parser) not() string {
	p.skipSpace()
	if p.eof() {
		return mo("̸", "")
	}
	save := p.pos
	symbol := ""
	if p.src[p.pos] == '\\' {
		name := p.command()
		symbol = operators[name]
		if symbol == "" {
			symbol = delimiters[name]
		}
	} else {
		symbol = string(p.next())
	}
	if negation, ok := negated[symbol]; ok {
		return mo(negation, "")
	}
	if symbol != "" {
		return mo(symbol+"̸", "")
	}
	p.pos = save
	return mo("̸", "")
}

func (p *parser) raw() string {
	p.skipSpace()
	if p.eof() {
		return ""
	}
	if p.src[p.pos] != '{' {
		if p.src[p.pos] == '\\' {
			start := p.pos
			p.command()
			return p.src[start:p.pos]
		}
		return string(p.next())
	}
	p.pos++
	start := p.pos
	depth := 1
	for !p.eof() {
		switch p.src[p.pos] {
		case '\\':
			p.pos++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				body := p.src[start:p.pos]
				p.pos++
				return body
			}
		}
		p.pos++
	}
	p.pos = len(p.src)
	return p.src[start:]
}

var textEscapes = strings.NewReplacer(`\%`, "%", `\&`, "&", `\_`, "_", `\#`, "#", `\$`, "$", `\{`, "{", `\}`, "}", `\ `, " ", "~", " ", `\,`, " ", `\;`, " ", `\quad`, "  ")

func (p *parser) text() string {
	body := textEscapes.Replace(p.raw())
	return esc(strings.ReplaceAll(body, " ", " "))
}

func (p *parser) accent(a accent) string {
	base := p.arg()
	stretchy := ` stretchy="false"`
	if a.stretchy {
		stretchy = ` stretchy="true"`
	}
	mark := mo(a.mark, stretchy)
	switch {
	case a.under && a.limits:
		return "<munder>" + base + mark + "</munder>"
	case a.under:
		return `<munder accentunder="true">` + base + mark + "</munder>"
	case a.limits:
		return "<mover>" + base + mark + "</mover>"
	}
	return `<mover accent="true">` + base + mark + "</mover>"
}

func (p *parser) strayEnd() string {
	start := p.pos
	p.command()
	p.raw()
	return unknown(p.src[start:p.pos])
}

func (p *parser) environment() string {
	name := strings.TrimSpace(p.raw())
	env, known := environments[name]
	marker := ""
	if !known {
		marker = unknown(`\begin{` + name + "}")
	}
	align := env.align
	if env.spec {
		spec := p.raw()
		if name == "array" || name == "subarray" {
			align = columnSpec(spec)
		}
	}
	p.depth++
	p.envs++
	defer func() {
		p.depth--
		p.envs--
	}()
	if p.depth > maxDepth {
		return marker + p.bail()
	}
	rows := p.table()
	if p.peekCommand() == "end" {
		p.command()
		p.raw()
	}
	table := mtable(rows, align, env.display)
	if env.open == "" && env.close == "" {
		return marker + table
	}
	return marker + "<mrow>" + p.fence(env.open) + table + p.fence(env.close) + "</mrow>"
}

func columnSpec(spec string) string {
	var b strings.Builder
	for _, r := range spec {
		if r == 'l' || r == 'c' || r == 'r' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (p *parser) table() [][]string {
	var rows [][]string
	var row []string
	for {
		row = append(row, mrow(p.items(stopCell)))
		p.skipSpace()
		if p.eof() {
			break
		}
		if p.src[p.pos] == '&' {
			p.pos++
			continue
		}
		if name := p.peekCommand(); name == "\\" || name == "cr" {
			p.command()
			p.skipSpace()
			if !p.eof() && p.src[p.pos] == '[' {
				for !p.eof() && p.src[p.pos] != ']' {
					p.pos++
				}
				if !p.eof() {
					p.pos++
				}
			}
			rows = append(rows, row)
			row = nil
			continue
		}
		break
	}
	rows = append(rows, row)
	if n := len(rows); n > 1 && len(rows[n-1]) == 1 && rows[n-1][0] == empty {
		rows = rows[:n-1]
	}
	return rows
}

var alignStyles = map[byte]string{
	'l': ` style="text-align:left"`,
	'r': ` style="text-align:right"`,
	'c': "",
}

var pairStyles = map[byte]string{
	'l': ` style="text-align:left;padding-left:0"`,
	'r': ` style="text-align:right;padding-right:0"`,
}

func mtable(rows [][]string, align string, display bool) string {
	var b strings.Builder
	b.WriteString("<mtable")
	if display {
		b.WriteString(` displaystyle="true"`)
	}
	b.WriteString(">")
	pairs := align == "rl" || align == "rcl"
	for _, row := range rows {
		b.WriteString("<mtr>")
		for i, cell := range row {
			style := ""
			if align != "" {
				col := align[i%len(align)]
				style = alignStyles[col]
				if pairs {
					style = pairStyles[col]
				}
			}
			b.WriteString("<mtd" + style + ">" + cell + "</mtd>")
		}
		b.WriteString("</mtr>")
	}
	b.WriteString("</mtable>")
	return b.String()
}
