package markdown

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestContinueList(t *testing.T) {
	eol := -1
	cases := []struct {
		line string
		col  int
		want Continuation
	}{
		{"- foo", eol, Continuation{Prefix: "- "}},
		{"* foo", eol, Continuation{Prefix: "* "}},
		{"+ foo", eol, Continuation{Prefix: "+ "}},
		{"12. foo", eol, Continuation{Prefix: "13. "}},
		{"9) foo", eol, Continuation{Prefix: "10) "}},
		{"- [x] done", eol, Continuation{Prefix: "- [ ] "}},
		{"- [ ] todo", eol, Continuation{Prefix: "- [ ] "}},
		{"  - nested", eol, Continuation{Prefix: "  - "}},
		{"\t* [X] tabbed", eol, Continuation{Prefix: "\t* [ ] "}},
		{"> quote", eol, Continuation{Prefix: "> "}},
		{"> - item", eol, Continuation{Prefix: "> - "}},
		{"> > 1. a", eol, Continuation{Prefix: "> > 2. "}},
		{"-   wide", eol, Continuation{Prefix: "-   "}},

		{"- foo bar", 5, Continuation{Prefix: "- "}},

		{"- foo", 1, Continuation{}},
		{"12. foo", 2, Continuation{}},

		{"plain", eol, Continuation{}},
		{"---", eol, Continuation{}},
		{"* * *", eol, Continuation{}},
		{"2020.", eol, Continuation{}},
		{"**bold** start", eol, Continuation{}},
		{"-not a list", eol, Continuation{}},
		{"", eol, Continuation{}},

		{"- ", eol, Continuation{Empty: true, Replace: ""}},
		{"-", eol, Continuation{Empty: true, Replace: ""}},
		{"3. ", eol, Continuation{Empty: true, Replace: ""}},
		{"- [ ] ", eol, Continuation{Empty: true, Replace: ""}},
		{"  - ", eol, Continuation{Empty: true, Replace: "- "}},
		{"    1. ", eol, Continuation{Empty: true, Replace: "1. "}},
		{"      - ", eol, Continuation{Empty: true, Replace: "    - "}},
		{"\t\t- ", eol, Continuation{Empty: true, Replace: "\t- "}},
		{"> - ", eol, Continuation{Empty: true, Replace: "> "}},
		{"> ", eol, Continuation{Empty: true, Replace: ""}},
		{"> > ", eol, Continuation{Empty: true, Replace: "> "}},
	}
	for _, c := range cases {
		col := c.col
		if col == eol {
			col = len(c.line)
		}
		if got := ContinueList(c.line, col); got != c.want {
			t.Errorf("ContinueList(%q, %d) = %+v, want %+v", c.line, col, got, c.want)
		}
	}
}

func TestRenumberList(t *testing.T) {
	src := Lines{"intro", "3. a", "3. b", "   - nested", "   1. sub", "7. c", "", "5. d", "para", "1. other"}
	e, ok := RenumberList(src, 2)
	want := Edit{First: 1, Last: 7, Lines: []string{"3. a", "4. b", "   - nested", "   1. sub", "5. c", "", "6. d"}}
	if !ok || !reflect.DeepEqual(e, want) {
		t.Fatalf("got %+v ok=%v\nwant %+v", e, ok, want)
	}
	if _, ok := RenumberList(src, 3); ok {
		t.Error("bullet line should not renumber")
	}
	if e, ok := RenumberList(src, 4); ok {
		t.Errorf("nested list is already numbered, got %+v", e)
	}
	e, ok = RenumberList(Lines{"> 1) a", "> 1) b", "1) c"}, 0)
	if !ok || !reflect.DeepEqual(e.Lines, []string{"> 1) a", "> 2) b"}) {
		t.Errorf("quoted list: %+v ok=%v", e, ok)
	}
}

func TestLineToggles(t *testing.T) {
	type fn func(string) string
	h := func(level int) fn { return func(s string) string { return SetHeading(s, level) } }
	th := func(level int) fn { return func(s string) string { return ToggleHeading(s, level) } }
	cases := []struct {
		name string
		f    fn
		in   string
		want string
	}{
		{"task check", ToggleTask, "- [ ] a", "- [x] a"},
		{"task uncheck", ToggleTask, "- [x] a", "- [ ] a"},
		{"task uncheck upper", ToggleTask, "> - [X] a", "> - [ ] a"},
		{"task add to item", ToggleTask, "- a", "- [ ] a"},
		{"task add to ordered", ToggleTask, "  1. a", "  1. [ ] a"},
		{"task from plain", ToggleTask, "  a", "  - [ ] a"},
		{"set heading", h(2), "text", "## text"},
		{"change heading", h(1), "### old", "# old"},
		{"remove heading", h(0), "# h", "h"},
		{"heading in quote", h(3), "> # q", "> ### q"},
		{"tag is not a heading", h(1), "#tag line", "# #tag line"},
		{"clamp level", h(9), "x", "###### x"},
		{"toggle same level off", th(2), "## a", "a"},
		{"toggle other level", th(3), "## a", "### a"},
	}
	for _, c := range cases {
		if got := c.f(c.in); got != c.want {
			t.Errorf("%s: %q -> %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestBlockToggles(t *testing.T) {
	q := ToggleQuote
	l := func(k ListKind) func([]string) []string {
		return func(s []string) []string { return ToggleList(s, k) }
	}
	cases := []struct {
		name string
		f    func([]string) []string
		in   []string
		want []string
	}{
		{"quote", q, []string{"a", "", "b"}, []string{"> a", ">", "> b"}},
		{"unquote", q, []string{"> a", ">", "> b"}, []string{"a", "", "b"}},
		{"unquote one level", q, []string{"> > a"}, []string{"> a"}},
		{"mixed quotes nest", q, []string{"> a", "b"}, []string{"> > a", "> b"}},
		{"bullets on", l(ListBullet), []string{"a", "", "  b"}, []string{"- a", "", "  - b"}},
		{"bullets off", l(ListBullet), []string{"- a", "* b"}, []string{"a", "b"}},
		{"to ordered", l(ListOrdered), []string{"- a", "  - b", "c"}, []string{"1. a", "  2. b", "3. c"}},
		{"ordered off", l(ListOrdered), []string{"1. a", "2. b"}, []string{"a", "b"}},
		{"to tasks keeps state", l(ListTask), []string{"- a", "* [x] b", "3. c"}, []string{"- [ ] a", "* [x] b", "- [ ] c"}},
		{"tasks off", l(ListTask), []string{"- [ ] a", "- [x] b"}, []string{"a", "b"}},
		{"tasks to bullets", l(ListBullet), []string{"- [ ] a"}, []string{"- a"}},
		{"in quote", l(ListBullet), []string{"> a"}, []string{"> - a"}},
	}
	for _, c := range cases {
		if got := c.f(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q -> %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

var tableSrc = Lines{
	"intro",
	"| Name | 数量 | Note |",
	"|:--|--:|:-:|",
	"| 苹果 | 3 | a \\| b |",
	"| x | 1000 | `p|q` 😀 |",
	"",
	"outro",
}

func TestTableFormatAlignsByDisplayWidth(t *testing.T) {
	e, ok := FormatTable(tableSrc, 3)
	want := Edit{First: 1, Last: 4, Lines: []string{
		"| Name | 数量 |   Note   |",
		"| :--- | ---: | :------: |",
		"| 苹果 |    3 |  a \\| b  |",
		"| x    | 1000 | `p|q` 😀 |",
	}}
	if !ok || !reflect.DeepEqual(e, want) {
		t.Fatalf("got ok=%v\n%s\nwant\n%s", ok, strings.Join(e.Lines, "\n"), strings.Join(want.Lines, "\n"))
	}
	for _, line := range []int{0, 5, 6} {
		if _, ok := TableAt(tableSrc, line); ok {
			t.Errorf("line %d is not in a table", line)
		}
	}
}

func TestTableRaggedRowsAndPrefix(t *testing.T) {

	src := Lines{"> a|b", "> -|-", "> 1", "> 1|2|3"}
	if _, ok := TableAt(src, 3); ok {
		t.Fatal("line after the table's end should not be part of it")
	}
	tb, ok := TableAt(src, 1)
	if !ok || tb.First != 0 || tb.Last != 1 {
		t.Fatalf("header+delimiter table: ok=%v %+v", ok, tb)
	}
	src = Lines{"> a|b", "> -|-", "> 1|", "> 1|2|3"}
	tb, _ = TableAt(src, 0)
	want := []string{
		"> | a   | b   |     |",
		"> | --- | --- | --- |",
		"> | 1   |     |     |",
		"> | 1   | 2   | 3   |",
	}
	if got := tb.Lines(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTableNavigationAndStructureEdits(t *testing.T) {
	tb, ok := TableAt(tableSrc, 2)
	if !ok {
		t.Fatal("no table")
	}

	if r, c := tb.Locate(3, strings.Index(tableSrc[3], "3")); r != 1 || c != 1 {
		t.Errorf("Locate body = %d,%d", r, c)
	}
	if r, c := tb.Locate(2, 5); r != 0 || c != 1 {
		t.Errorf("Locate delimiter = %d,%d", r, c)
	}
	if r, c := tb.Locate(4, len(tableSrc[4])); r != 2 || c != 2 {
		t.Errorf("Locate end of last row = %d,%d", r, c)
	}
	if r, c, ok := tb.Next(1, 2); !ok || r != 2 || c != 0 {
		t.Errorf("Next wraps to next row: %d,%d,%v", r, c, ok)
	}
	if _, _, ok := tb.Next(2, 2); ok {
		t.Error("Next at last cell should report false")
	}
	if r, c, ok := tb.Prev(1, 0); !ok || r != 0 || c != 2 {
		t.Errorf("Prev wraps to header: %d,%d,%v", r, c, ok)
	}

	row := tb.InsertRow(len(tb.Rows))
	tb.Rows[2][1] = "7"
	if tb.DeleteRow(0) {
		t.Error("header row must not be deletable")
	}
	col := tb.InsertColumn(1)
	tb.Rows[0][col] = "新"
	if !tb.DeleteColumn(3) {
		t.Error("DeleteColumn failed")
	}
	lines := tb.Lines()
	want := []string{
		"| Name | 新  | 数量 |",
		"| :--- | --- | ---: |",
		"| 苹果 |     |    3 |",
		"| x    |     |    7 |",
		"|      |     |      |",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(lines, "\n"), strings.Join(want, "\n"))
	}

	for r := range tb.Rows {
		for c := 0; c < tb.Columns(); c++ {
			line, s, e := tb.CellSpan(r, c)
			if got := lines[line-tb.First][s:e]; got != tb.Rows[r][c] {
				t.Errorf("CellSpan(%d,%d) -> %q, want %q", r, c, got, tb.Rows[r][c])
			}
		}
	}
	if line, s, e := tb.CellSpan(row, 0); line != 5 || s != 2 || e != 2 {
		t.Errorf("empty cell span = %d,%d,%d", line, s, e)
	}
}

func TestSlides(t *testing.T) {
	src := Lines{
		"---",
		"title: Deck",
		"---",
		"# First **slide** [x](u)",
		"para",
		"---",
		"",
		"---",
		"",
		"Second",
		"===",
		"```",
		"---",
		"```",
		"",
		"----",
		"---",
		"## Last",
		"- item",
		"---",
	}
	got := Slides(src)
	want := []Slide{
		{3, 6, "First slide x"},
		{8, 14, "Second"},
		{16, 15, ""},
		{17, 18, "Last"},
		{20, 19, ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
	for line, want := range map[int]int{0: 0, 3: 0, 7: 0, 8: 1, 15: 1, 16: 2, 17: 3, 19: 3} {
		if got := SlideAt(got, line); got != want {
			t.Errorf("SlideAt(%d) = %d, want %d", line, got, want)
		}
	}
	if s := Slides(Lines{}); len(s) != 1 {
		t.Errorf("empty document should be one slide, got %+v", s)
	}
}

func TestCount(t *testing.T) {
	src := Lines{
		"---",
		"title: ignored words here",
		"---",
		"# Title",
		"",
		"Hello **world**, see [the docs](https://example.com/very/long \"tip\").",
		"<!-- hidden words -->",
		"- [x] 你好世界 done",
		"```go",
		"func main() {}",
		"```",
		"| a | b |",
		"|---|---|",
		"",
		"[[Target Note|shown]] and [[Other]] &amp; \\*",
	}
	got := Count(src)

	want := Stats{
		Words:         1 + 5 + 5 + 2 + 2 + 3,
		Chars:         5 + 26 + 9 + 14 + 4 + 19,
		CharsNoSpaces: 5 + 22 + 8 + 12 + 2 + 15,
	}
	want.ReadingTime = time.Duration(float64(want.Words-4)/230*60+4.0/500*60+0.5) * time.Second
	if got != want {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestPlainText(t *testing.T) {
	for in, want := range map[string]string{
		"## **Bold** and `code` ~~gone~~ ##":     "Bold and code gone",
		"see [[Note#Sec|the note]] or [[Raw]]":   "see the note or Raw",
		"![alt text](img.png) <b>x</b> AT&amp;T": "alt text x AT&T",
		"a\\*b [^1] #tag":                        "a*b  #tag",
	} {
		spans, _ := Tokenize(in, State{})
		if got := strings.TrimSpace(PlainText(in, spans)); got != want {
			t.Errorf("PlainText(%q) = %q, want %q", in, got, want)
		}
	}
}
