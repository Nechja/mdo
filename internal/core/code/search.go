package code

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

type SearchOptions struct {
	Regex         bool
	CaseSensitive bool
	WholeWord     bool
}

type Matcher struct {
	re   *regexp.Regexp
	word bool
}

func CompileSearch(pattern string, o SearchOptions) (*Matcher, error) {
	expr := pattern
	if !o.Regex {
		expr = regexp.QuoteMeta(pattern)
	}
	if !o.CaseSensitive {
		expr = "(?i)" + expr
	}
	re, err := regexp.Compile(expr)
	if err != nil {
		return nil, err
	}
	return &Matcher{re: re, word: o.WholeWord}, nil
}

func (m *Matcher) Line(line string) [][2]int {
	var out [][2]int
	for _, loc := range m.re.FindAllStringIndex(line, maxHitsPerLine) {
		if loc[1] > loc[0] && (!m.word || WholeWordAt(line, loc[0], loc[1])) {
			out = append(out, [2]int{loc[0], loc[1]})
		}
	}
	return out
}

const (
	maxHitsPerLine = 64
	binarySniff    = 8000
)

func LooksBinary(data []byte) bool {
	head := data[:min(len(data), binarySniff)]
	if bytes.IndexByte(head, 0) >= 0 {
		return true
	}
	if utf8.Valid(head) {
		return false
	}
	bad := 0
	for len(head) > 0 {
		r, size := utf8.DecodeRune(head)
		if r == utf8.RuneError && size == 1 && len(head) >= utf8.UTFMax {
			bad++
		}
		head = head[size:]
	}
	return bad > binarySniff/100
}

type Hit struct {
	Line   int
	Text   string
	Ranges [][2]int
	Before []string
	After  []string
}

func SearchText(m *Matcher, data []byte, context, limit int) []Hit {
	lines := SplitLines(string(data))
	var hits []Hit
	for i, line := range lines {
		ranges := m.Line(line)
		if len(ranges) == 0 {
			continue
		}
		h := Hit{Line: i, Text: line, Ranges: ranges}
		for j := max(0, i-context); j < i; j++ {
			h.Before = append(h.Before, lines[j])
		}
		for j := i + 1; j < min(len(lines), i+1+context); j++ {
			h.After = append(h.After, lines[j])
		}
		hits = append(hits, h)
		if limit > 0 && len(hits) >= limit {
			break
		}
	}
	return hits
}

func WholeWordAt(line string, start, end int) bool {
	if start > 0 {
		r, _ := utf8.DecodeLastRuneInString(line[:start])
		if IsIdentRune(r) {
			return false
		}
	}
	if end < len(line) {
		r, _ := utf8.DecodeRuneInString(line[end:])
		if IsIdentRune(r) {
			return false
		}
	}
	return true
}

func IsIdentRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

func SplitLines(s string) []string {
	lines := strings.Split(s, "\n")
	if len(lines) > 1 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, l := range lines {
		lines[i] = strings.TrimSuffix(l, "\r")
	}
	return lines
}
