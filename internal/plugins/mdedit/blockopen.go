package mdedit

import (
	"slices"
	"strings"
	"unicode"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/plugin"
)

type blockOpeners struct {
	comment    []string
	endSymbols []string
	endWords   []string
	startWords []string
	closer     string
}

var hashComment = []string{"#"}

var rubyStarts = []string{"def", "class", "module", "if", "unless", "while", "until", "case", "begin", "else", "elsif", "when", "ensure", "rescue", "for"}

var blockOpenersByLanguage = map[string]blockOpeners{
	"Python":       {comment: hashComment, endSymbols: []string{":"}},
	"Cython":       {comment: hashComment, endSymbols: []string{":"}},
	"Starlark":     {comment: hashComment, endSymbols: []string{":"}},
	"GDScript":     {comment: hashComment, endSymbols: []string{":"}},
	"GDScript3":    {comment: hashComment, endSymbols: []string{":"}},
	"YAML":         {comment: hashComment, endSymbols: []string{":"}},
	"Nim":          {comment: hashComment, endSymbols: []string{":", "="}},
	"CoffeeScript": {comment: hashComment, endSymbols: []string{"->", "=>"}},
	"Ruby":         {comment: hashComment, endWords: []string{"do"}, startWords: rubyStarts, closer: "end"},
	"Crystal":      {comment: hashComment, endWords: []string{"do"}, startWords: rubyStarts, closer: "end"},
	"Elixir":       {comment: hashComment, endSymbols: []string{"->"}, endWords: []string{"do", "else"}, closer: "end"},
	"Lua":          {comment: []string{"--"}, endWords: []string{"then", "do", "else", "repeat"}, startWords: []string{"function", "local function"}, closer: "end"},
	"Bash":         {comment: hashComment, endSymbols: []string{";then", "; then", ";do", "; do"}, startWords: []string{"then", "do", "else", "case"}},
	"Fish":         {comment: hashComment, startWords: []string{"function", "if", "for", "while", "switch", "begin", "else", "case"}, closer: "end"},
	"Julia":        {comment: hashComment, endWords: []string{"do"}, startWords: []string{"function", "if", "elseif", "else", "for", "while", "begin", "let", "module", "struct", "mutable struct", "macro", "try", "catch", "finally", "quote"}, closer: "end"},
	"Haskell":      {comment: []string{"--"}, endSymbols: []string{"="}, endWords: []string{"where", "do", "of", "let"}},
	"Erlang":       {comment: []string{"%"}, endSymbols: []string{"->"}},
}

func opensBlock(language, line string) bool {
	rules, ok := blockOpenersByLanguage[language]
	if !ok {
		return false
	}
	code := strings.TrimSpace(codeOnly(line, rules.comment))
	if code == "" {
		return false
	}
	for _, symbol := range rules.endSymbols {
		if strings.HasSuffix(code, symbol) {
			return true
		}
	}
	if strings.HasSuffix(code, "|") {
		if open := strings.LastIndexByte(code[:len(code)-1], '|'); open > 0 {
			code = strings.TrimSpace(code[:open])
		}
	}
	words := strings.FieldsFunc(code, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' })
	if len(words) == 0 {
		return false
	}
	last := words[len(words)-1]
	if rules.closer != "" && last == rules.closer {
		return false
	}
	if slices.Contains(rules.endWords, last) && strings.HasSuffix(code, last) {
		return true
	}
	for _, start := range rules.startWords {
		if code == start || strings.HasPrefix(code, start+" ") || strings.HasPrefix(code, start+"(") {
			return true
		}
	}
	return false
}

func codeOnly(line string, comments []string) string {
	var b strings.Builder
	var quote byte
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0:
			if c == '\\' && i+1 < len(line) {
				i++
			} else if c == quote {
				quote = 0
				b.WriteByte(c)
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
			b.WriteByte(c)
		default:
			for _, marker := range comments {
				if strings.HasPrefix(line[i:], marker) {
					return b.String()
				}
			}
			b.WriteByte(c)
		}
	}
	return b.String()
}

func (p *Plugin) blockEnter(d plugin.Document) bool {
	b := d.Buffer()
	if b.HasSelection() {
		return false
	}
	cur := b.Cursor()
	line := b.Line(cur.Line)
	before := strings.TrimRight(line[:cur.Col], " \t")
	if !opensBlock(d.Markdown().Language(), before) {
		return false
	}
	after := strings.TrimLeft(line[cur.Col:], " \t")
	inner := line[:len(line)-len(strings.TrimLeft(line, " \t"))] + indentUnit(b.Options())
	return p.apply(d, []buffer.Edit{{
		Range: buffer.Range{Start: buffer.Pos{Line: cur.Line, Col: len(before)}, End: buffer.Pos{Line: cur.Line, Col: len(line) - len(after)}},
		Text:  "\n" + inner,
	}}, caret(buffer.Pos{Line: cur.Line + 1, Col: len(inner)}))
}
