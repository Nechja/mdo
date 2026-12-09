package markdown

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func checkSpans(t testing.TB, line string, spans []Span) {
	t.Helper()
	starts := make(map[int]bool, len(line)+1)
	for i := 0; i < len(line); {
		starts[i] = true
		_, sz := utf8.DecodeRuneInString(line[i:])
		i += sz
	}
	starts[len(line)] = true
	prev := 0
	for i, s := range spans {
		if s.Start < prev || s.End <= s.Start || s.End > len(line) {
			t.Fatalf("span %d %+v out of order or bounds in %q (prev end %d)", i, s, line, prev)
		}
		if !starts[s.Start] || !starts[s.End] {
			t.Fatalf("span %d %+v splits a rune in %q", i, s, line)
		}
		if s.Kind >= kindCount {
			t.Fatalf("span %d has unknown kind %d", i, s.Kind)
		}
		prev = s.End
	}
}

func TestInline(t *testing.T) {
	for _, c := range inlineCases {
		spans, _ := Tokenize(c.in, State{})
		checkSpans(t, c.in, spans)
		if got := dump(c.in, spans); got != c.want {
			t.Errorf("%q\n got: %s\nwant: %s", c.in, got, c.want)
		}
	}
}

func TestBlocks(t *testing.T) {
	for _, c := range blockCases {
		lines := make([]string, len(c.lines))
		for i, l := range c.lines {
			lines[i] = l.line
		}
		spans, _, infos := tokenizeDoc(lines)
		for i, w := range c.lines {
			checkSpans(t, w.line, spans[i])
			if got := dump(w.line, spans[i]); got != w.want {
				t.Errorf("%s: line %d %q\n got: %s\nwant: %s", c.name, i, w.line, got, w.want)
			}
			if got, want := infos[i], (Info{w.block, w.level, w.quote}); got != want {
				t.Errorf("%s: line %d %q info = %+v, want %+v", c.name, i, w.line, got, want)
			}
		}
	}
}

func TestNoLookaheadStillFindsTableBodyAndUnderline(t *testing.T) {
	var st State
	var infos []Block
	for _, l := range []string{"a | b", "--|--", "1 | 2", "", "Title", "====="} {
		_, out := Tokenize(l, st)
		_, _, info := TokenizeLine(l, "", st)
		infos = append(infos, info.Block)
		st = out
	}
	want := []Block{BlockParagraph, BlockTable, BlockTable, BlockBlank, BlockParagraph, BlockSetextUnderline}
	for i := range want {
		if infos[i] != want[i] {
			t.Errorf("line %d block = %d, want %d", i, infos[i], want[i])
		}
	}
}

func TestStateCarriesFenceLanguageAndMode(t *testing.T) {
	_, st := Tokenize("~~~ {.Python .numberLines}", State{})
	if st.Mode() != ModeFence || st.Lang() != "python" {
		t.Fatalf("after fence: mode %d lang %q", st.Mode(), st.Lang())
	}
	_, st = Tokenize("~~~", st)
	if st.Mode() != ModeNormal || st.Lang() != "" {
		t.Fatalf("after close: mode %d lang %q", st.Mode(), st.Lang())
	}

	_, a := Tokenize("some text", st)
	_, b := Tokenize("other text", a)
	if a != b {
		t.Fatalf("paragraph states differ: %+v vs %+v", a, b)
	}
}

func TestPathologicalLinesStayFast(t *testing.T) {

	for _, unit := range []string{"[", "*a ", "a* ", "`", "<a \"", "$x ", "[a](", "![", "_a_ *b* ", "[[", "|`", "**a*"} {
		line := strings.Repeat(unit, 200000/len(unit))
		spans, _ := Tokenize(line, State{})
		checkSpans(t, line, spans)
		spans, _ = Tokenize("| a |"+line, State{table: 2, started: true})
		checkSpans(t, "| a |"+line, spans)
	}
}

func BenchmarkTokenizeParagraph(b *testing.B) {
	line := "The **quick** brown fox [jumps](https://example.com/a?b=c) over the _lazy_ dog, `code` and #tag with [[Wiki Link|alias]] plus ~~old~~ text, snake_case_name, 2 * 3, and a trailing sentence to reach two hundred chars."
	b.SetBytes(int64(len(line)))
	b.ReportAllocs()
	st := State{started: true}
	for b.Loop() {
		Tokenize(line, st)
	}
}

func BenchmarkTokenizePlain(b *testing.B) {
	line := strings.Repeat("just some ordinary prose without markup ", 5)
	b.ReportAllocs()
	st := State{started: true}
	for b.Loop() {
		Tokenize(line, st)
	}
}
