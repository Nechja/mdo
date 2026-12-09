package markdown

import (
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

const (
	maxCodeLine  = 16 << 10
	maxCodeBlock = 512 << 10
	maxLexers    = 256
)

var (
	lexerMu    sync.RWMutex
	lexerCache = map[string]chroma.Lexer{}
)

func lexerFor(lang string) chroma.Lexer {
	if lang == "" {
		return nil
	}
	lexerMu.RLock()
	lx, ok := lexerCache[lang]
	lexerMu.RUnlock()
	if ok {
		return lx
	}
	lx = lexers.Get(lang)
	switch strings.ToLower(lang) {
	case "json", "jsonc", "json5", "jsonl":
		lx = jsonLexer{}
	}
	if lx != nil {
		lx = chroma.Coalesce(lx)
	}
	lexerMu.Lock()

	if len(lexerCache) < maxLexers {
		lexerCache[lang] = lx
	}
	lexerMu.Unlock()
	return lx
}

func plainCode(l string) []Span {
	if l == "" {
		return nil
	}
	return []Span{{0, len(l), KindCodeBlock, 0}}
}

func lexLines(lang string, lines []string) [][]Span {
	out := make([][]Span, len(lines))
	lx := lexerFor(lang)
	ok := lx != nil
	total := 0
	if ok {
		for _, l := range lines {
			total += len(l) + 1
			if len(l) > maxCodeLine || total > maxCodeBlock || !utf8.ValidString(l) || strings.ContainsAny(l, "\n\r") {
				ok = false
				break
			}
		}
	}
	if ok {
		ok = lexInto(lx, lines, out, total)
	}
	if !ok {
		for i, l := range lines {
			out[i] = plainCode(l)
		}
	}
	return out
}

func lexInto(lx chroma.Lexer, lines []string, out [][]Span, total int) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	var sb strings.Builder
	sb.Grow(total)
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	it, err := lx.Tokenise(&chroma.TokeniseOptions{State: "root"}, sb.String())
	if err != nil {
		return false
	}
	li, col := 0, 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		kind := codeKind(tok.Type)
		v := tok.Value
		for len(v) > 0 {
			if li >= len(lines) {
				return false
			}
			nl := strings.IndexByte(v, '\n')
			seg := len(v)
			if nl >= 0 {
				seg = nl
			}
			if col+seg > len(lines[li]) {
				return false
			}
			if seg > 0 {
				row := out[li]
				if n := len(row); n > 0 && row[n-1].Kind == kind && row[n-1].End == col {
					row[n-1].End = col + seg
				} else {
					out[li] = append(row, Span{col, col + seg, kind, 0})
				}
				col += seg
			}
			if nl < 0 {
				break
			}
			if col != len(lines[li]) {
				return false
			}
			li++
			col = 0
			v = v[nl+1:]
		}
	}
	return li == len(lines) && col == 0
}

func codeKind(t chroma.TokenType) Kind {
	switch {
	case t == chroma.KeywordType:
		return KindCodeType
	case t == chroma.KeywordConstant:
		return KindCodeConstant
	case t.InCategory(chroma.Keyword):
		return KindCodeKeyword
	case t == chroma.CommentPreproc || t == chroma.CommentPreprocFile:
		return KindCodeKeyword
	case t.InCategory(chroma.Comment):
		return KindCodeComment
	case t == chroma.LiteralStringEscape || t == chroma.LiteralStringInterpol:
		return KindCodeEscape
	case t == chroma.LiteralStringRegex:
		return KindCodeRegex
	case t.InSubCategory(chroma.LiteralString):
		return KindCodeString
	case t.InSubCategory(chroma.LiteralNumber), t == chroma.LiteralDate:
		return KindCodeNumber
	case t == chroma.OperatorWord:
		return KindCodeKeyword
	case t.InCategory(chroma.Operator):
		return KindCodeOperator
	case t.InCategory(chroma.Punctuation):
		return KindCodePunctuation
	case t.InCategory(chroma.Name):
		return nameKind(t)
	case t == chroma.GenericInserted:
		return KindCodeInserted
	case t == chroma.GenericDeleted:
		return KindCodeDeleted
	case t == chroma.GenericHeading || t == chroma.GenericSubheading:
		return KindCodeHeading
	case t == chroma.GenericPrompt:
		return KindCodeKeyword
	}
	return KindCodeBlock
}

func nameKind(t chroma.TokenType) Kind {
	switch t {
	case chroma.NameFunction, chroma.NameFunctionMagic, chroma.NameDecorator:
		return KindCodeFunction
	case chroma.NameBuiltin, chroma.NameBuiltinPseudo:
		return KindCodeBuiltin
	case chroma.NameClass, chroma.NameNamespace, chroma.NameException:
		return KindCodeType
	case chroma.NameTag:
		return KindCodeTag
	case chroma.NameAttribute:
		return KindCodeAttribute
	case chroma.NameProperty:
		return KindCodeProperty
	case chroma.NameConstant:
		return KindCodeConstant
	case chroma.NameEntity:
		return KindCodeEscape
	case chroma.NameVariable, chroma.NameVariableClass, chroma.NameVariableGlobal,
		chroma.NameVariableInstance, chroma.NameVariableMagic, chroma.NameVariableAnonymous,
		chroma.NameLabel:
		return KindCodeName
	}
	return KindCodeBlock
}

type blockLexer struct {
	memo map[string]segment
	key  []byte
}

type segment struct {
	lines [][]Span
	safes []int

	grow int
}

const (
	segWindow   = 4
	maxSegments = 8192
)

var openerHints = []string{"`", "/*", `"""`, "'''", "<!--", "{-", "=begin"}

var cLikeHints = []string{"`", "/*"}

var pythonHints = []string{`"""`, "'''"}

func hintsFor(lang string) []string {
	switch lang {
	case "sh", "bash", "zsh", "shell", "fish", "ksh", "ruby", "rb", "perl", "pl", "php":

		return append(openerHints[:len(openerHints):len(openerHints)], "<<")
	case "go", "golang", "c", "c++", "cpp", "java", "rust", "rs", "javascript", "js", "typescript", "ts",
		"css", "kotlin", "swift", "scala", "c#", "csharp", "dart", "json", "jsonc":
		return cLikeHints
	case "python", "py", "python3":
		return pythonHints
	}
	return openerHints
}

func unsafeBreak(t chroma.TokenType) bool {
	if t.InSubCategory(chroma.LiteralString) {
		return true
	}
	if t.InCategory(chroma.Comment) {
		switch t {
		case chroma.CommentSingle, chroma.CommentPreproc, chroma.CommentPreprocFile, chroma.CommentHashbang:
			return false
		}
		return true
	}
	return false
}

func (b *blockLexer) lex(lang string, lines []string) [][]Span {
	out := make([][]Span, len(lines))
	lx := lexerFor(lang)
	ok := lx != nil
	total := 0
	if ok {
		for _, l := range lines {
			total += len(l) + 1
			if len(l) > maxCodeLine || total > maxCodeBlock || !utf8.ValidString(l) || strings.ContainsAny(l, "\n\r") {
				ok = false
				break
			}
		}
	}
	if !ok {
		for i, l := range lines {
			out[i] = plainCode(l)
		}
		return out
	}
	if b.memo == nil || len(b.memo) > maxSegments {
		b.memo = make(map[string]segment)
	}
	hints := hintsFor(lang)
	n := len(lines)
	first := segWindow
	for a := 0; a < n; {
		w := first
		for {
			end := min(a+w, n)
			key := append(b.key[:0], lang...)
			if end == n {
				key = append(key, 1)
			} else {
				key = append(key, 0)
			}
			for _, l := range lines[a:end] {
				key = append(key, l...)
				key = append(key, '\n')
			}
			b.key = key
			seg, hit := b.memo[string(key)]
			if !hit {
				seg = lexSegment(lx, lines[a:end], string(key[len(lang)+1:]), end == n, hints)
				b.memo[string(key)] = seg
			}
			if seg.grow == 0 {
				a += copy(out[a:], seg.lines)
				break
			}
			w = seg.grow
		}
	}
	return out
}

func lexSegment(lx chroma.Lexer, win []string, text string, atEnd bool, hints []string) segment {
	return lexSegmentWith(lx, win, text, atEnd, false, hints)
}

func lexSegmentWith(lx chroma.Lexer, win []string, text string, atEnd, greedy bool, hints []string) segment {
	if !greedy {
		return lexSegmentFirst(lx, win, text, atEnd, hints)
	}
	var safes []int
	rows, _, ok := lexWindow(lx, win, text, &safes)
	if !ok {
		return segment{lines: [][]Span{plainCode(win[0])}}
	}
	if atEnd {
		return segment{lines: rows, safes: safes}
	}
	limit := len(win) - 1
	for i := range limit {
		if dangling(win[i:i+1], rows[i:i+1], hints) {
			limit = i
			break
		}
	}
	last := -1
	for _, k := range safes {
		if k < limit {
			last = k
		}
	}
	switch {
	case last >= 0:
		return segment{lines: rows[:last+1], safes: safesUpTo(safes, last)}
	case limit == len(win)-1:
		return segment{grow: 2 * len(win)}
	case len(win) > maxFenceLines:
		return segment{lines: rows[:max(1, limit)]}
	}
	return segment{grow: maxFenceLines + 1}
}

func lexSegmentFirst(lx chroma.Lexer, win []string, text string, atEnd bool, hints []string) segment {
	rows, last, ok := lexWindow(lx, win, text, nil)
	if !ok {
		return segment{lines: [][]Span{plainCode(win[0])}}
	}
	if last < 0 {

		if !atEnd {
			return segment{grow: 2 * len(win)}
		}
		last = len(win) - 1
	}
	if !atEnd && dangling(win[:last+1], rows, hints) {
		return segment{grow: maxFenceLines + 1}
	}
	return segment{lines: rows[:last+1]}
}

func safesUpTo(safes []int, last int) []int {
	for i, k := range safes {
		if k > last {
			return safes[:i]
		}
	}
	return safes
}

func lexWindow(lx chroma.Lexer, win []string, text string, safes *[]int) (rows [][]Span, last int, ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	it, err := lx.Tokenise(&chroma.TokeniseOptions{State: "root"}, text)
	if err != nil {
		return nil, 0, false
	}
	rows = make([][]Span, len(win))
	li, col := 0, 0

	interp := 0
	for tok := it(); tok != chroma.EOF; tok = it() {
		kind := codeKind(tok.Type)
		v := tok.Value
		if tok.Type == chroma.LiteralStringInterpol {
			interp += strings.Count(v, "{") - strings.Count(v, "}")
		}
		for len(v) > 0 {
			if li >= len(win) {
				return nil, 0, false
			}
			nl := strings.IndexByte(v, '\n')
			seg := len(v)
			if nl >= 0 {
				seg = nl
			}
			if col+seg > len(win[li]) {
				return nil, 0, false
			}
			if seg > 0 {
				row := rows[li]
				if n := len(row); n > 0 && row[n-1].Kind == kind && row[n-1].End == col {
					row[n-1].End = col + seg
				} else {
					rows[li] = append(row, Span{col, col + seg, kind, 0})
				}
				col += seg
			}
			if nl < 0 {
				break
			}
			if col != len(win[li]) {
				return nil, 0, false
			}
			if interp <= 0 && !unsafeBreak(tok.Type) {
				if safes == nil {
					return rows, li, true
				}
				*safes = append(*safes, li)
			}
			li++
			col = 0
			v = v[nl+1:]
		}
	}
	if li != len(win) || col != 0 {
		return nil, 0, false
	}
	return rows, -1, true
}

func dangling(lines []string, rows [][]Span, hints []string) bool {
	for i, l := range lines {
		for _, h := range hints {
			for from := 0; ; {
				k := strings.Index(l[from:], h)
				if k < 0 {
					break
				}
				pos := from + k
				consumed := false
				for _, sp := range rows[i] {
					if sp.Start <= pos && pos < sp.End {
						consumed = sp.Kind == KindCodeString || sp.Kind == KindCodeComment || sp.Kind == KindCodeEscape || sp.Kind == KindCodeRegex
						break
					}
				}
				if !consumed {
					return true
				}
				from = pos + len(h)
			}
		}
	}
	return false
}
