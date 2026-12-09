package markdown

import (
	"reflect"
	"slices"
	"strings"
	"testing"
)

var fuzzStates = func() []State {
	var out []State
	for _, setup := range []string{
		"", "x", "---", "```go", "~~~~python", "```", "<!--", "$$", "<div>",
		"| a | b |\n|--|--|", "a | b", "> ```js", "> $$", "- item", "text\n",
	} {
		var st State
		if setup != "" {
			for _, l := range strings.Split(setup, "\n") {
				_, st = Tokenize(l, st)
			}
		}
		out = append(out, st)
	}
	return out
}()

func FuzzTokenize(f *testing.F) {
	for i, c := range inlineCases {
		f.Add(uint8(i), c.in, "")
	}
	for i, c := range blockCases {
		for j, l := range c.lines {
			next := ""
			if j+1 < len(c.lines) {
				next = c.lines[j+1].line
			}
			f.Add(uint8(i+j), l.line, next)
		}
	}
	f.Add(uint8(3), "x := `a\xff\xfe` /* é", "```")
	f.Add(uint8(9), "| \\| `|` [[a|b]] | **x | y** |", "")
	f.Add(uint8(0), "[a](b \"c\") ![d](<e f>) [[g#h|i]] <!-- j", "===")
	f.Add(uint8(0), "\t- [x] 你好 #标签 $x$ ~~y~~ ==z==  ", "|-|-|")
	f.Fuzz(func(t *testing.T, setup uint8, line, next string) {
		st := fuzzStates[int(setup)%len(fuzzStates)]
		spans, out, info := TokenizeLine(line, next, st)
		checkSpans(t, line, spans)
		spans2, out2, info2 := TokenizeLine(line, next, st)
		if !reflect.DeepEqual(spans, spans2) || out != out2 || info != info2 {
			t.Fatalf("tokenizing %q twice gave different results", line)
		}

		spans3, _, _ := TokenizeLine(next, "", out)
		checkSpans(t, next, spans3)

		PlainText(line, spans)
		for _, col := range []int{0, len(line) / 2, len(line)} {
			ContinueList(line, col)
		}
		ToggleTask(line)
		ToggleHeading(line, int(setup%8))
		ToggleQuote([]string{line, next})
		ToggleList([]string{line, next}, ListKind(setup%3))
	})
}

func FuzzDocument(f *testing.F) {
	for _, c := range blockCases {
		lines := make([]string, len(c.lines))
		for i, l := range c.lines {
			lines[i] = l.line
		}
		f.Add(strings.Join(lines, "\n"), uint8(1), "x")
	}
	f.Add(strings.Join(tableSrc, "\n"), uint8(3), "| new | row |")
	f.Add("```go\nx := `a\n/* b\n```\n1. a\n1. b", uint8(2), "`")
	f.Fuzz(func(t *testing.T, text string, at uint8, repl string) {
		lines := strings.Split(text, "\n")
		if len(lines) > 300 {
			lines = lines[:300]
		}
		d := &doc{lines: lines}
		c := NewCache(d)
		for i := range lines {
			checkSpans(t, lines[i], c.Line(i))
		}

		i := int(at) % len(d.lines)
		d.replace(c, i, i, strings.Split(repl, "\n")...)
		assertFresh(t, c, d, d.Len()-1)

		src := Lines(slices.Clone(d.lines))
		Count(src)
		for _, s := range Slides(src) {
			if s.First < 0 || s.Last >= len(src) || s.Last < s.First-1 {
				t.Fatalf("bad slide %+v", s)
			}
		}
		RenumberList(src, i%len(src))
		if tb, ok := TableAt(src, i%len(src)); ok {
			e := tb.Edit()
			formatted := slices.Replace(slices.Clone([]string(src)), e.First, e.Last+1, e.Lines...)
			for r := range tb.Rows {
				for col := 0; col < tb.Columns(); col++ {
					line, s, end := tb.CellSpan(r, col)
					if formatted[line][s:end] != tb.Rows[r][col] {
						t.Fatalf("CellSpan(%d,%d) mismatch", r, col)
					}
				}
			}
			tb.Locate(i, int(at))
			tb.InsertColumn(int(at) % 4)
			tb.InsertRow(int(at) % 4)
			tb.DeleteColumn(0)
			tb.Lines()
		}
	})
}
