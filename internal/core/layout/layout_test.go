package layout

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
	"unicode"

	"mdoffice/internal/core/buffer"
)

func rowTexts(text string, l Line) []string {
	var out []string
	for _, r := range l.Rows() {
		out = append(out, text[r.Start:r.End])
	}
	return out
}

func TestWordWrap(t *testing.T) {
	cases := []struct {
		name  string
		text  string
		width int
		want  []string
	}{
		{"breaks after spaces", "the quick brown fox", 10, []string{"the quick ", "brown fox"}},

		{"exact fit", "hello world", 5, []string{"hello ", "world"}},
		{"long word is broken", "a supercalifragilistic b", 8, []string{"a ", "supercal", "ifragili", "stic b"}},
		{"wide chars never split", "日本語のテキスト", 5, []string{"日本", "語の", "テキ", "スト"}},
		{"wide char moves whole", "abcd日", 5, []string{"abcd", "日"}},
		{"clusters never split", "ab👨\u200d👩\u200d👧cd", 3, []string{"ab", "👨\u200d👩\u200d👧", "cd"}},
		{"tabs expand to stops", "a\tbc\tdef", 8, []string{"a\tbc\t", "def"}},
		{"empty line is one row", "", 10, []string{""}},
	}
	for _, c := range cases {
		l := New(c.text, Options{Width: c.width, TabWidth: 4, Wrap: true})
		if got := rowTexts(c.text, l); !slices.Equal(got, c.want) {
			t.Errorf("%s: rows = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestHangingIndent(t *testing.T) {
	cases := []struct {
		text   string
		indent int
	}{
		{"- item one two three four", 2},
		{"  * nested item two three four", 4},
		{"12. numbered item two three", 4},
		{"- [ ] task item two three four", 6},
		{"> quoted text two three four", 2},
		{"> - quoted list item three four", 4},
		{"    indented code two three", 4},
		{"-not a list two three four five", 0},
		{"2024 was a year two three four", 0},
		{"plain paragraph two three four", 0},
	}
	for _, c := range cases {
		l := New(c.text, Options{Width: 16, TabWidth: 4, Wrap: true, HangingIndent: true})
		if l.RowCount() < 2 {
			t.Fatalf("%q did not wrap", c.text)
		}
		for i, r := range l.Rows() {
			want := c.indent
			if i == 0 {
				want = 0
			}
			if r.Indent != want {
				t.Errorf("%q row %d indent = %d, want %d", c.text, i, r.Indent, want)
			}
			if r.Indent+len(strings.TrimRight(c.text[r.Start:r.End], " ")) > 16 {
				t.Errorf("%q row %d overflows with its indent", c.text, i)
			}
		}
	}

	l := New("        - deep item with words", Options{Width: 12, TabWidth: 4, Wrap: true, HangingIndent: true})
	if got := l.Row(1).Indent; got != 0 {
		t.Errorf("indent over half the width should be dropped, got %d", got)
	}

	l = New("- alpha beta gamma", Options{Width: 9, TabWidth: 4, Wrap: true, HangingIndent: true})
	if row, x := l.Locate(8); row != 1 || x != 2 {
		t.Errorf("Locate(8) = row %d x %d, want row 1 x 2", row, x)
	}
	if col := l.Col(1, 0); col != 8 {
		t.Errorf("a click in the hanging indent should land on the row start, got %d", col)
	}
}

func TestLocateAndColAtWrapPoints(t *testing.T) {
	text := "hello world again"
	l := New(text, Options{Width: 6, TabWidth: 4, Wrap: true})
	if row, x := l.Locate(6); row != 1 || x != 0 {
		t.Errorf("a wrap point belongs to the next row: got row %d x %d", row, x)
	}
	if row, x := l.Locate(5); row != 0 || x != 5 {
		t.Errorf("Locate(5) = row %d x %d", row, x)
	}

	if col := l.Col(0, 40); col != 5 {
		t.Errorf("Col past end of row 0 = %d, want 5", col)
	}
	if col := l.Col(2, 40); col != len(text) {
		t.Errorf("Col past end of last row = %d, want %d", col, len(text))
	}
	if l.RowEnd(0) != 5 || l.RowStart(1) != 6 || l.RowEnd(2) != len(text) {
		t.Errorf("row edges wrong: %d %d %d", l.RowEnd(0), l.RowStart(1), l.RowEnd(2))
	}
}

func TestNoWrapUsesSameMapping(t *testing.T) {
	text := "\t日本 " + strings.Repeat("x", 300)
	l := New(text, Options{Width: 10, TabWidth: 4})
	if l.RowCount() != 1 {
		t.Fatalf("rows = %d", l.RowCount())
	}
	if _, x := l.Locate(len(text)); x != 4+4+1+300 {
		t.Errorf("x at end = %d", x)
	}
	if col := l.Col(0, 5); col != 1 {
		t.Errorf("right half of a wide char maps to its start, got %d", col)
	}
	if col := l.Col(0, 2); col != 0 {
		t.Errorf("inside a tab maps to the tab, got %d", col)
	}
}

func TestCellsAreDrawable(t *testing.T) {
	text := "a\t日\x01\xffz"
	l := New(text, Options{TabWidth: 4})
	var sb strings.Builder
	x := 0
	for _, c := range l.Cells(0) {
		if c.X != x {
			t.Fatalf("cell at col %d has x %d, want %d", c.Col, c.X, x)
		}
		x += c.Width
		sb.WriteString(c.Text)
	}
	if got, want := sb.String(), "a   日\uFFFD\uFFFDz"; got != want {
		t.Fatalf("drawn %q, want %q", got, want)
	}
}

type lines []string

func (l lines) LineCount() int    { return len(l) }
func (l lines) Line(i int) string { return l[i] }

func TestMoveRows(t *testing.T) {
	doc := lines{
		"alpha beta gamma",
		"",
		"日本語日本語",
		"xy",
	}
	o := Options{Width: 6, TabWidth: 4, Wrap: true}
	p := buffer.Pos{Line: 0, Col: 4}
	var got []buffer.Pos
	for i := 0; i < 7; i++ {
		p = Down(doc, o, p, 4)
		got = append(got, p)
	}
	want := []buffer.Pos{
		{Line: 0, Col: 10},
		{Line: 0, Col: 15},
		{Line: 1, Col: 0},
		{Line: 2, Col: 6},
		{Line: 2, Col: 15},
		{Line: 3, Col: 2},
		{Line: 3, Col: 2},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("down stops = %v\nwant        %v", got, want)
	}
	if got := MoveRows(doc, o, buffer.Pos{Line: 3, Col: 1}, 1, -5); got != (buffer.Pos{Line: 0, Col: 7}) {
		t.Errorf("five rows up = %+v", got)
	}
	if got := Up(doc, o, buffer.Pos{Line: 0, Col: 3}, 3); got != (buffer.Pos{}) {
		t.Errorf("up from the first row = %+v", got)
	}
	if got := MoveRows(doc, o, buffer.Pos{Line: 0, Col: 0}, 0, 3); got != (buffer.Pos{Line: 1, Col: 0}) {
		t.Errorf("three rows down = %+v", got)
	}
}

func TestLayoutProperties(t *testing.T) {
	alphabet := []string{
		"a", "b", "word", "longerword", " ", " ", "  ", "\t", "-", ".", "日", "本語", "かな",
		"e\u0301", "👨\u200d👩\u200d👧", "🇯🇵", "é", "- ", "> ", "1. ",
	}
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 3000; i++ {
		var sb strings.Builder
		for n := rng.Intn(30); n > 0; n-- {
			sb.WriteString(alphabet[rng.Intn(len(alphabet))])
		}
		text := sb.String()
		o := Options{
			Width:         1 + rng.Intn(40),
			TabWidth:      1 + rng.Intn(8),
			Wrap:          rng.Intn(5) != 0,
			HangingIndent: rng.Intn(2) == 0,
		}
		l := New(text, o)
		rows := l.Rows()

		if got := strings.Join(rowTexts(text, l), ""); got != text {
			t.Fatalf("%q %+v: rows concatenate to %q", text, o, got)
		}
		var bounds []int
		buffer.EachCluster(text, func(start, _, _ int) bool {
			bounds = append(bounds, start)
			return true
		})
		bounds = append(bounds, len(text))

		for ri, r := range rows {
			if !slices.Contains(bounds, r.Start) {
				t.Fatalf("%q %+v: row %d starts inside a cluster", text, o, ri)
			}
			if ri > 0 && r.Start == r.End {
				t.Fatalf("%q %+v: empty continuation row %d", text, o, ri)
			}
			if ri > 0 && unicode.IsSpace(rune(text[r.Start])) {
				t.Fatalf("%q %+v: row %d starts with whitespace", text, o, ri)
			}
			if !o.Wrap {
				continue
			}

			cells := l.Cells(ri)
			for len(cells) > 0 && strings.TrimSpace(text[cells[len(cells)-1].Col:cells[len(cells)-1].End]) == "" {
				cells = cells[:len(cells)-1]
			}
			if len(cells) > 1 {
				if last := cells[len(cells)-1]; last.X+last.Width > o.Width {
					t.Fatalf("%q %+v: row %d text reaches cell %d", text, o, ri, last.X+last.Width)
				}
			}
		}

		prevRow, prevX := 0, -1
		for _, col := range bounds {
			row, x := l.Locate(col)
			if row < prevRow || (row == prevRow && x <= prevX) {
				t.Fatalf("%q %+v: col %d at (%d,%d) does not advance past (%d,%d)", text, o, col, row, x, prevRow, prevX)
			}
			prevRow, prevX = row, x
			if got := l.Col(row, x); got != col {
				t.Fatalf("%q %+v: col %d -> (%d,%d) -> col %d", text, o, col, row, x, got)
			}
			if col < rows[row].Start || col > rows[row].End {
				t.Fatalf("%q %+v: col %d located on row %d [%d,%d)", text, o, col, row, rows[row].Start, rows[row].End)
			}
		}

		for ri, r := range rows {
			for x := 0; x <= r.Indent+r.Width+1; x++ {
				col := l.Col(ri, x)
				if got, _ := l.Locate(col); got != ri {
					t.Fatalf("%q %+v: cell (%d,%d) -> col %d which is on row %d", text, o, ri, x, col, got)
				}
			}
		}
	}
}

func TestCaretSnapsToTheNearestEdgeOfWideCells(t *testing.T) {
	text := "\t日本 ab"
	l := New(text, Options{Width: 40, TabWidth: 4})
	cases := []struct{ x, want int }{
		{0, 0}, {1, 0}, {2, 1}, {3, 1},
		{4, 1}, {5, 4}, {6, 4}, {7, 7},
		{8, 7}, {9, 8}, {10, 9}, {11, len(text)}, {60, len(text)},
	}
	for _, c := range cases {
		if got, _ := l.Caret(0, c.x); got != c.want {
			t.Errorf("Caret(0, %d) = %d, want %d", c.x, got, c.want)
		}
	}
	wrapped := New("日本語日本語 ab cd", Options{Width: 6, TabWidth: 4, Wrap: true})
	if wrapped.RowCount() != 3 {
		t.Fatalf("rows = %d", wrapped.RowCount())
	}
	if got, trailing := wrapped.Caret(0, 5); got != len("日本語") || !trailing {
		t.Errorf("the right half of the last character of an unspaced row = %d, %v", got, trailing)
	}
	if got, trailing := wrapped.Caret(0, 4); got != len("日本") || trailing {
		t.Errorf("the left half of the last character of an unspaced row = %d, %v", got, trailing)
	}
	if got, trailing := wrapped.Caret(1, 30); got != wrapped.RowEnd(1) || trailing {
		t.Errorf("past the end of a row that ends in a space = %d, %v, want %d before the space", got, trailing, wrapped.RowEnd(1))
	}
	if _, ok := wrapped.SoftEnd(1); ok {
		t.Errorf("a row that ends in a space has no soft end")
	}
	if _, ok := wrapped.SoftEnd(2); ok {
		t.Errorf("the last row has no soft end")
	}
	if got, trailing := wrapped.Caret(2, 30); got != len("日本語日本語 ab cd") || trailing {
		t.Errorf("past the end of the last row = %d, %v", got, trailing)
	}
}
