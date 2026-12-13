package sheet

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type FormulaError struct {
	Message string
	Pos     int
}

func (e *FormulaError) Error() string {
	return e.Message + " at position " + strconv.Itoa(e.Pos+1)
}

type tokenKind uint8

const (
	tokenEnd tokenKind = iota
	tokenNumber
	tokenString
	tokenWord
	tokenOperator
	tokenOpen
	tokenClose
	tokenSeparator
	tokenColon
	tokenBang
	tokenErrorLiteral
)

type token struct {
	kind   tokenKind
	text   string
	pos    int
	number float64
}

func (t token) end() int { return t.pos + len(t.text) }

func isWordStart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r)
}

func isWordPart(r rune) bool {
	return isWordStart(r) || r == '.' || unicode.IsDigit(r)
}

func tokenize(source string, start int, decimalComma bool) ([]token, *FormulaError) {
	var tokens []token
	semicolons := separatesWithSemicolons(source[start:])
	depth := 0
	i := start
	for i < len(source) {
		c := source[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case isDigit(c) || c == '.' && i+1 < len(source) && isDigit(source[i+1]):
			end := scanNumber(source, i)
			digits := source[i:end]
			if decimalComma && (semicolons || depth == 0) {
				end = scanDecimalComma(source, i, end)
				digits = strings.Replace(source[i:end], ",", ".", 1)
			}
			number, err := strconv.ParseFloat(digits, 64)
			if err != nil {
				return nil, &FormulaError{"number out of range", i}
			}
			tokens = append(tokens, token{kind: tokenNumber, text: source[i:end], pos: i, number: number})
			i = end
		case c == '"':
			text, end, ok := scanString(source, i)
			if !ok {
				return nil, &FormulaError{"unterminated string", i}
			}
			tokens = append(tokens, token{kind: tokenString, text: text, pos: i})
			i = end
		case c == '\'':
			end := strings.IndexByte(source[i+1:], '\'')
			if end < 1 {
				return nil, &FormulaError{"unterminated quoted sheet name", i}
			}
			tokens = append(tokens, token{kind: tokenWord, text: source[i : i+end+2], pos: i})
			i += end + 2
		case c == '#':
			code, ok := matchErrorLiteral(source[i:])
			if !ok {
				return nil, &FormulaError{"unexpected character '#'", i}
			}
			tokens = append(tokens, token{kind: tokenErrorLiteral, text: string(code), pos: i})
			i += len(code)
		case c == '(':
			tokens = append(tokens, token{kind: tokenOpen, text: "(", pos: i})
			depth++
			i++
		case c == ')':
			tokens = append(tokens, token{kind: tokenClose, text: ")", pos: i})
			depth--
			i++
		case c == ',' || c == ';':
			tokens = append(tokens, token{kind: tokenSeparator, text: source[i : i+1], pos: i})
			i++
		case c == ':':
			tokens = append(tokens, token{kind: tokenColon, text: ":", pos: i})
			i++
		case c == '!':
			if i+1 < len(source) && source[i+1] == '=' {
				tokens = append(tokens, token{kind: tokenOperator, text: "<>", pos: i})
				i += 2
				continue
			}
			tokens = append(tokens, token{kind: tokenBang, text: "!", pos: i})
			i++
		case c == '<' || c == '>':
			width := 1
			if i+1 < len(source) && (source[i+1] == '=' || c == '<' && source[i+1] == '>') {
				width = 2
			}
			tokens = append(tokens, token{kind: tokenOperator, text: source[i : i+width], pos: i})
			i += width
		case strings.IndexByte("+-*/^%&=", c) >= 0:
			tokens = append(tokens, token{kind: tokenOperator, text: source[i : i+1], pos: i})
			i++
		default:
			r, size := utf8.DecodeRuneInString(source[i:])
			if !isWordStart(r) || r == utf8.RuneError && size <= 1 {
				return nil, &FormulaError{"unexpected character " + strconv.QuoteRune(r), i}
			}
			end := i + size
			for end < len(source) {
				next, nextSize := utf8.DecodeRuneInString(source[end:])
				if !isWordPart(next) || next == utf8.RuneError && nextSize <= 1 {
					break
				}
				end += nextSize
			}
			tokens = append(tokens, token{kind: tokenWord, text: source[i:end], pos: i})
			i = end
		}
	}
	tokens = append(tokens, token{kind: tokenEnd, pos: len(source)})
	return tokens, nil
}

func separatesWithSemicolons(source string) bool {
	quoted := false
	for i := 0; i < len(source); i++ {
		switch source[i] {
		case '"':
			quoted = !quoted
		case ';':
			if !quoted {
				return true
			}
		}
	}
	return false
}

func scanDecimalComma(source string, start, end int) int {
	if end+1 >= len(source) || source[end] != ',' || !isDigit(source[end+1]) || strings.ContainsAny(source[start:end], ".eE") {
		return end
	}
	end++
	for end < len(source) && isDigit(source[end]) {
		end++
	}
	return end
}

func scanNumber(source string, i int) int {
	for i < len(source) && isDigit(source[i]) {
		i++
	}
	if i+1 < len(source) && source[i] == '.' && isDigit(source[i+1]) {
		i++
		for i < len(source) && isDigit(source[i]) {
			i++
		}
	} else if i < len(source) && source[i] == '.' {
		i++
	}
	if i < len(source) && (source[i] == 'e' || source[i] == 'E') {
		j := i + 1
		if j < len(source) && (source[j] == '+' || source[j] == '-') {
			j++
		}
		if j < len(source) && isDigit(source[j]) {
			for j < len(source) && isDigit(source[j]) {
				j++
			}
			i = j
		}
	}
	return i
}

func scanString(source string, start int) (string, int, bool) {
	var b strings.Builder
	for i := start + 1; i < len(source); i++ {
		if source[i] != '"' {
			b.WriteByte(source[i])
			continue
		}
		if i+1 < len(source) && source[i+1] == '"' {
			b.WriteByte('"')
			i++
			continue
		}
		return b.String(), i + 1, true
	}
	return "", 0, false
}

func matchErrorLiteral(rest string) (ErrorCode, bool) {
	for _, code := range errorCodes {
		if len(rest) >= len(code) && strings.EqualFold(rest[:len(code)], string(code)) {
			return code, true
		}
	}
	return "", false
}
