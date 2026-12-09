package markdown

import (
	"strings"

	"github.com/alecthomas/chroma/v2"
)

type jsonLexer struct{}

func (jsonLexer) Config() *chroma.Config { return &chroma.Config{Name: "JSON"} }

func (l jsonLexer) SetRegistry(*chroma.LexerRegistry) chroma.Lexer { return l }

func (l jsonLexer) SetAnalyser(func(string) float32) chroma.Lexer { return l }

func (jsonLexer) AnalyseText(string) float32 { return 0 }

func (jsonLexer) Tokenise(_ *chroma.TokeniseOptions, text string) (chroma.Iterator, error) {
	toks := jsonTokens(text)
	i := 0
	return func() chroma.Token {
		if i >= len(toks) {
			return chroma.EOF
		}
		i++
		return toks[i-1]
	}, nil
}

func isJSONSpace(c byte) bool { return c == ' ' || c == '\t' || c == '\n' || c == '\r' }

func jsonTokens(s string) []chroma.Token {
	var out []chroma.Token
	emit := func(t chroma.TokenType, v string) {
		if v != "" {
			out = append(out, chroma.Token{Type: t, Value: v})
		}
	}
	for i := 0; i < len(s); {
		c := s[i]
		j := i + 1
		switch {
		case isJSONSpace(c):
			for j < len(s) && isJSONSpace(s[j]) {
				j++
			}
			emit(chroma.Text, s[i:j])
		case c == '"':
			for j < len(s) && s[j] != '"' && s[j] != '\n' {
				if s[j] == '\\' && j+1 < len(s) && s[j+1] != '\n' {
					j++
				}
				j++
			}
			if j < len(s) && s[j] == '"' {
				j++
			}
			k := j
			for k < len(s) && (s[k] == ' ' || s[k] == '\t') {
				k++
			}
			if k < len(s) && s[k] == ':' {
				emit(chroma.NameTag, s[i:j])
			} else {
				emit(chroma.LiteralStringDouble, s[i:j])
			}
		case c == '/' && j < len(s) && s[j] == '/':
			for j < len(s) && s[j] != '\n' {
				j++
			}
			emit(chroma.CommentSingle, s[i:j])
		case c == '/' && j < len(s) && s[j] == '*':
			end := strings.Index(s[j+1:], "*/")
			if end < 0 {
				j = len(s)
			} else {
				j += end + 3
			}
			emit(chroma.CommentMultiline, s[i:j])
		case c == '-' || c >= '0' && c <= '9':
			for j < len(s) && strings.IndexByte("0123456789.eE+-", s[j]) >= 0 {
				j++
			}
			if strings.ContainsAny(s[i:j], ".eE") {
				emit(chroma.LiteralNumberFloat, s[i:j])
			} else {
				emit(chroma.LiteralNumberInteger, s[i:j])
			}
		case strings.IndexByte("{}[],:", c) >= 0:
			emit(chroma.Punctuation, s[i:j])
		case isAlpha(c):
			for j < len(s) && isAlnum(s[j]) {
				j++
			}
			switch s[i:j] {
			case "true", "false", "null":
				emit(chroma.KeywordConstant, s[i:j])
			default:
				emit(chroma.Error, s[i:j])
			}
		default:
			for j < len(s) && s[j] >= 0x80 {
				j++
			}
			emit(chroma.Error, s[i:j])
		}
		i = j
	}
	return out
}
