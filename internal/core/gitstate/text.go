package gitstate

import (
	"bytes"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Text struct {
	Lines        []string
	CRLF         bool
	FinalNewline bool
	Binary       bool
	CRs          []bool
}

const binarySniff = 8000

func IsBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), binarySniff)], 0) >= 0
}

func SplitText(data []byte) Text {
	if IsBinary(data) {
		return Text{Binary: true}
	}
	t := Text{FinalNewline: len(data) > 0 && data[len(data)-1] == '\n'}
	if len(data) == 0 {
		return t
	}
	s := string(data)
	if t.FinalNewline {
		s = s[:len(s)-1]
	}
	t.Lines = strings.Split(s, "\n")
	crs := make([]bool, len(t.Lines))
	crlf := 0
	for i, l := range t.Lines {
		if strings.HasSuffix(l, "\r") {
			t.Lines[i] = l[:len(l)-1]
			crs[i] = true
			crlf++
		}
	}
	t.CRLF = crlf > 0 && crlf*2 >= len(t.Lines)
	if crlf > 0 && crlf < len(t.Lines) {
		t.CRs = crs
	}
	return t
}

func (t Text) Bytes() []byte {
	eol := "\n"
	if t.CRLF {
		eol = "\r\n"
	}
	var b strings.Builder
	for i, l := range t.Lines {
		b.WriteString(l)
		switch {
		case i == len(t.Lines)-1 && !t.FinalNewline:
		case i < len(t.CRs) && t.CRs[i]:
			b.WriteString("\r\n")
		case i < len(t.CRs):
			b.WriteString("\n")
		default:
			b.WriteString(eol)
		}
	}
	return []byte(b.String())
}

func TrimCR(lines []string) []string {
	out, copied := lines, false
	for i, l := range lines {
		if strings.HasSuffix(l, "\r") {
			if !copied {
				out, copied = append([]string(nil), lines...), true
			}
			out[i] = l[:len(l)-1]
		}
	}
	return out
}

type Span struct{ Start, End int }

func WordDiff(old, cur string) (oldSpans, curSpans []Span) {
	a, b := tokens(old), tokens(cur)
	ids := map[string]int{}
	intern := func(ts []Span, s string) []int {
		out := make([]int, len(ts))
		for i, t := range ts {
			word := s[t.Start:t.End]
			id, ok := ids[word]
			if !ok {
				id = len(ids)
				ids[word] = id
			}
			out[i] = id
		}
		return out
	}
	for _, h := range diffIDs(intern(a, old), intern(b, cur)) {
		if h.OldCount > 0 {
			oldSpans = appendSpan(oldSpans, Span{a[h.OldStart].Start, a[h.OldStart+h.OldCount-1].End})
		}
		if h.NewCount > 0 {
			curSpans = appendSpan(curSpans, Span{b[h.NewStart].Start, b[h.NewStart+h.NewCount-1].End})
		}
	}
	return oldSpans, curSpans
}

func appendSpan(spans []Span, s Span) []Span {
	if n := len(spans); n > 0 && spans[n-1].End == s.Start {
		spans[n-1].End = s.End
		return spans
	}
	return append(spans, s)
}

func tokenClass(r rune) int {
	switch {
	case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
		return 1
	case unicode.IsSpace(r):
		return 2
	}
	return 0
}

func tokens(s string) []Span {
	var out []Span
	start, class := 0, -1
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		c := tokenClass(r)
		if c != class || c == 0 {
			if i > start {
				out = append(out, Span{start, i})
			}
			start, class = i, c
		}
		i += size
	}
	if len(s) > start {
		out = append(out, Span{start, len(s)})
	}
	return out
}
