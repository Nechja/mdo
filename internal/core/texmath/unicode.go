package texmath

import "strings"

var superscriptRunes = map[rune]rune{
	'0': '⁰', '1': '¹', '2': '²', '3': '³', '4': '⁴', '5': '⁵', '6': '⁶', '7': '⁷', '8': '⁸', '9': '⁹',
	'+': '⁺', '-': '⁻', '=': '⁼', '(': '⁽', ')': '⁾', 'n': 'ⁿ', 'i': 'ⁱ', 'T': 'ᵀ', '′': '′',
}

var subscriptRunes = map[rune]rune{
	'0': '₀', '1': '₁', '2': '₂', '3': '₃', '4': '₄', '5': '₅', '6': '₆', '7': '₇', '8': '₈', '9': '₉',
	'+': '₊', '-': '₋', '=': '₌', '(': '₍', ')': '₎', 'a': 'ₐ', 'e': 'ₑ', 'o': 'ₒ', 'x': 'ₓ', 'h': 'ₕ',
	'k': 'ₖ', 'l': 'ₗ', 'm': 'ₘ', 'n': 'ₙ', 'p': 'ₚ', 's': 'ₛ', 't': 'ₜ', 'i': 'ᵢ', 'j': 'ⱼ', 'r': 'ᵣ',
	'u': 'ᵤ', 'v': 'ᵥ',
}

var vulgarFractions = map[string]string{
	"1/2": "½", "1/3": "⅓", "2/3": "⅔", "1/4": "¼", "3/4": "¾", "1/5": "⅕", "2/5": "⅖", "3/5": "⅗",
	"4/5": "⅘", "1/6": "⅙", "5/6": "⅚", "1/8": "⅛", "3/8": "⅜", "5/8": "⅝", "7/8": "⅞",
}

type plainParser struct {
	src string
	pos int
}

func Unicode(tex string) string {
	p := &plainParser{src: tex}
	return strings.Join(strings.Fields(p.until(0)), " ")
}

func (p *plainParser) until(closing byte) string {
	var b strings.Builder
	for p.pos < len(p.src) {
		c := p.src[p.pos]
		switch {
		case closing != 0 && c == closing:
			p.pos++
			return b.String()
		case c == '{':
			p.pos++
			b.WriteString(p.until('}'))
		case c == '^':
			p.pos++
			b.WriteString(scripted(p.operand(), superscriptRunes, "^"))
		case c == '_':
			p.pos++
			b.WriteString(scripted(p.operand(), subscriptRunes, "_"))
		case c == '\\':
			b.WriteString(p.command())
		case c == '~':
			p.pos++
			b.WriteByte(' ')
		default:
			p.pos++
			b.WriteByte(c)
		}
	}
	return b.String()
}

func (p *plainParser) operand() string {
	for p.pos < len(p.src) && p.src[p.pos] == ' ' {
		p.pos++
	}
	if p.pos >= len(p.src) {
		return ""
	}
	switch c := p.src[p.pos]; c {
	case '{':
		p.pos++
		return p.until('}')
	case '\\':
		return p.command()
	default:
		end := p.pos + 1
		for end < len(p.src) && p.src[end] >= 0x80 && p.src[end] < 0xC0 {
			end++
		}
		text := p.src[p.pos:end]
		p.pos = end
		return text
	}
}

func (p *plainParser) name() string {
	start := p.pos
	for p.pos < len(p.src) && isASCIILetter(p.src[p.pos]) {
		p.pos++
	}
	if p.pos == start && p.pos < len(p.src) {
		p.pos++
	}
	return p.src[start:p.pos]
}

func (p *plainParser) command() string {
	start := p.pos
	p.pos++
	name := p.name()
	if text, ok := symbolText(name); ok {
		return text
	}
	switch name {
	case "frac", "dfrac", "tfrac", "cfrac":
		return fraction(p.operand(), p.operand())
	case "sqrt":
		index := ""
		if p.pos < len(p.src) && p.src[p.pos] == '[' {
			end := strings.IndexByte(p.src[p.pos:], ']')
			if end > 0 {
				index = p.src[p.pos+1 : p.pos+end]
				p.pos += end + 1
			}
		}
		return root(index, p.operand())
	case "left", "right", "middle", "big", "Big", "bigg", "Bigg", "bigl", "bigr", "Bigl", "Bigr":
		if p.pos < len(p.src) && p.src[p.pos] == '.' {
			p.pos++
		}
		return ""
	case "text", "textrm", "textup", "textnormal", "mbox", "hbox", "textsf", "texttt", "textbf", "textit", "emph",
		"mathrm", "mathbf", "mathit", "mathsf", "mathtt", "mathcal", "mathbb", "boldsymbol", "operatorname", "bm":
		return p.operand()
	case "label":
		p.operand()
		return ""
	}
	return p.src[start:p.pos]
}

func symbolText(name string) (string, bool) {
	for _, table := range []map[string]string{greek, upperGreek, identifiers, operators} {
		if text, ok := table[name]; ok {
			return text, true
		}
	}
	if op, ok := bigOperators[name]; ok {
		return op.symbol, true
	}
	if _, ok := functions[name]; ok {
		if long, ok := functionNames[name]; ok {
			return long, true
		}
		return name, true
	}
	if _, ok := spaces[name]; ok {
		return " ", true
	}
	if text, ok := delimiters[name]; ok {
		return text, true
	}
	switch name {
	case "\\", "cr":
		return " ", true
	case "{", "}", "$", "%", "&", "#", "_":
		return name, true
	}
	return "", false
}

func scripted(text string, table map[rune]rune, mark string) string {
	var b strings.Builder
	for _, r := range text {
		mapped, ok := table[r]
		if !ok {
			return mark + grouped(text)
		}
		b.WriteRune(mapped)
	}
	return b.String()
}

func grouped(text string) string {
	if len([]rune(text)) <= 1 || simple(text) {
		return text
	}
	return "(" + text + ")"
}

func simple(text string) bool {
	for _, r := range text {
		if !(r >= '0' && r <= '9' || r == '.') {
			return false
		}
	}
	return true
}

func fraction(num, den string) string {
	if text, ok := vulgarFractions[num+"/"+den]; ok {
		return text
	}
	return grouped(num) + "/" + grouped(den)
}

func root(index, body string) string {
	sign := "√"
	switch index {
	case "":
	case "3":
		sign = "∛"
	case "4":
		sign = "∜"
	default:
		sign = scripted(index, superscriptRunes, "") + "√"
	}
	return sign + grouped(body)
}
