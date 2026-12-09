package markdown

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type doc struct{ lines []string }

func (d *doc) Len() int          { return len(d.lines) }
func (d *doc) Line(i int) string { return d.lines[i] }

func (d *doc) replace(c *Cache, first, oldLast int, repl ...string) {
	d.lines = slices.Replace(d.lines, first, oldLast+1, repl...)
	c.Invalidate(first, oldLast, first+len(repl)-1)
}

func assertFresh(t *testing.T, c *Cache, d *doc, upto int) {
	t.Helper()
	fresh := NewCache(d)
	for i := 0; i <= upto && i < d.Len(); i++ {
		if got, want := dump(d.lines[i], c.Line(i)), dump(d.lines[i], fresh.Line(i)); got != want {
			t.Fatalf("line %d %q spans differ\n incremental: %s\n       fresh: %s\ndoc:\n%s", i, d.lines[i], got, want, strings.Join(d.lines, "\n"))
		}
		if !reflect.DeepEqual(c.Line(i), fresh.Line(i)) {
			t.Fatalf("line %d %q span offsets differ", i, d.lines[i])
		}
		if c.Info(i) != fresh.Info(i) {
			t.Fatalf("line %d %q info %+v, fresh %+v", i, d.lines[i], c.Info(i), fresh.Info(i))
		}
		if c.EndState(i) != fresh.EndState(i) {
			t.Fatalf("line %d %q state %+v, fresh %+v", i, d.lines[i], c.EndState(i), fresh.EndState(i))
		}
		checkSpans(t, d.lines[i], c.Line(i))
	}
}

func paragraphs(n int) *doc {
	d := &doc{}
	for i := 0; i < n; i++ {
		d.lines = append(d.lines, "some *plain* paragraph text")
	}
	return d
}

func TestCacheIsLazy(t *testing.T) {
	d := paragraphs(1000)
	c := NewCache(d)
	c.Line(5)
	if c.tokenized != 6 {
		t.Fatalf("asking for line 5 tokenized %d lines, want 6", c.tokenized)
	}
}

func TestCacheParagraphEditIsLocal(t *testing.T) {
	d := paragraphs(100)
	c := NewCache(d)
	c.Prepare(99)
	before := c.tokenized
	d.replace(c, 40, 40, "edited **text**")
	c.Prepare(99)

	if got := c.tokenized - before; got != 2 {
		t.Fatalf("paragraph edit re-tokenized %d lines, want 2", got)
	}
	assertFresh(t, c, d, 99)
}

func TestCacheFenceEditPropagatesUntilStateConverges(t *testing.T) {
	d := paragraphs(100)
	d.lines[70] = "```"
	c := NewCache(d)
	c.Prepare(99)
	before := c.tokenized
	d.replace(c, 40, 40, "```")
	c.Prepare(99)

	if got := c.tokenized - before; got != 61 {
		t.Fatalf("opening a fence re-tokenized %d lines, want 61", got)
	}
	if c.Info(55).Block != BlockCode || c.Info(71).Block != BlockParagraph {
		t.Fatalf("blocks after edit: line 55 %d, line 71 %d", c.Info(55).Block, c.Info(71).Block)
	}
	assertFresh(t, c, d, 99)

	before = c.tokenized
	d.replace(c, 41, 40, "```")
	c.Prepare(100)
	if c.Info(55).Block != BlockParagraph {
		t.Fatalf("line 55 should be prose again")
	}
	assertFresh(t, c, d, 100)
}

func TestCacheInsertAndDeleteLines(t *testing.T) {
	d := &doc{lines: strings.Split("# a\ntext\n```go\nx := 1\n```\ntail", "\n")}
	c := NewCache(d)
	c.Prepare(5)
	d.replace(c, 1, 0, "new one", "new two")
	assertFresh(t, c, d, d.Len()-1)
	d.replace(c, 3, 5)
	assertFresh(t, c, d, d.Len()-1)
	d.replace(c, 0, d.Len()-1)
	if c.Line(0) != nil || d.Len() != 0 {
		t.Fatalf("empty document should have no lines")
	}
	d.replace(c, 0, -1, "---", "k: v", "---")
	assertFresh(t, c, d, 2)
	if c.Info(1).Block != BlockFrontMatter {
		t.Fatalf("front matter not detected after reinsert")
	}
}

func TestCacheLexesCodeBlocksAcrossLines(t *testing.T) {
	d := &doc{lines: strings.Split("```go\nx := 1 /* start\nstill comment\nend */ y := `raw\nstring` + 2\n```\nprose", "\n")}
	c := NewCache(d)
	if got, want := dump(d.lines[2], c.Line(2)), `CodeComment"still comment"`; got != want {
		t.Fatalf("comment body: %s", got)
	}
	if got := dump(d.lines[4], c.Line(4)); !strings.HasPrefix(got, "CodeString\"string`\"") {
		t.Fatalf("raw string tail: %s", got)
	}

	d.replace(c, 1, 1, "x := 1")
	if got := dump(d.lines[2], c.Line(2)); strings.Contains(got, "CodeComment") {
		t.Fatalf("stale comment highlighting survived: %s", got)
	}
	assertFresh(t, c, d, d.Len()-1)
}

func TestCacheCodeSegmentsRespectMultiLineConstructs(t *testing.T) {
	cases := []struct {
		doc  string
		line int
		want string
	}{

		{"```python\ndef f(x):\n    \"\"\"Doc.\n\n    More doc.\n    a\n    b\n    c\n    d\n    e\n    \"\"\"\n    return x\n```", 9,
			`CodeString"    e"`},
		{"```python\ndef f(x):\n    \"\"\"Doc.\n\n    More doc.\n    a\n    b\n    c\n    d\n    e\n    \"\"\"\n    return x\n```", 11,
			`CodeBlock"    " CodeKeyword"return" CodeBlock" x"`},

		{"```js\nconst s = `one\n  ${x +\n  y} tail`;\nlet z;\n```", 3,
			"CodeBlock\"  y\" CodeEscape\"}\" CodeString\" tail`\" CodePunctuation\";\""},
		{"```js\nconst s = `one\n  ${x +\n  y} tail`;\nlet z;\n```", 4,
			`CodeKeyword"let" CodeBlock" z" CodePunctuation";"`},
		{"```bash\ncat <<EOF\nhello\nEOF\necho hi\n```", 3,
			`CodeString"EOF"`},
		{"```bash\ncat <<EOF\nhello\nEOF\necho hi\n```", 4,
			`CodeBuiltin"echo" CodeBlock" hi"`},

		{"```json\n{\n  \"k\": 1\n}\n```", 2,
			`CodeBlock"  " CodeTag"\"k\"" CodePunctuation":" CodeBlock" " CodeNumber"1"`},

		{"> ```go\n>   var x = 1\n> ```", 1,
			`QuoteMarker">"/Q CodeBlock"  " CodeKeyword"var" CodeBlock" x " CodePunctuation"=" CodeBlock" " CodeNumber"1"`},
	}
	for _, tc := range cases {
		d := &doc{lines: strings.Split(tc.doc, "\n")}
		c := NewCache(d)
		if got := dump(d.lines[tc.line], c.Line(tc.line)); got != tc.want {
			t.Errorf("%q line %d\n got: %s\nwant: %s", tc.doc, tc.line, got, tc.want)
		}
	}
}

func TestCacheHeadingLevel(t *testing.T) {
	d := &doc{lines: strings.Split("## Two\ntext\nSetext\n===\n```\n# not a heading\n```\n> ### quoted", "\n")}
	c := NewCache(d)
	want := []int{2, 0, 1, 0, 0, 0, 0, 3}
	for i, w := range want {
		if got := c.HeadingLevel(i); got != w {
			t.Errorf("HeadingLevel(%d) = %d, want %d", i, got, w)
		}
	}

	d.replace(c, 3, 3)
	if got := c.HeadingLevel(2); got != 0 {
		t.Errorf("after removing underline HeadingLevel(2) = %d, want 0", got)
	}
}

var palette = []string{
	"", "", "text", "more *text* here", "# heading", "```", "```go", "~~~", "~~~~", "````",
	"---", "===", "<!--", "-->", "x <!-- y", "z --> w", "$$", "| a | b |", "|--|--|", "a | b",
	"> quote", "> ```", "> code", "- item", "    indented", "/* c", "*/", "x := `raw", "` + 1",
	"<div>", "[x]: y", "1. one", "\"\"\"", "def f(): pass", "...", "key: value",
}

func randomLines(r *rand.Rand, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = palette[r.IntN(len(palette))]
	}
	return out
}

func TestCacheRandomEditsMatchFreshTokenization(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	rounds := 400
	if testing.Short() {
		rounds = 100
	}
	for round := 0; round < rounds; round++ {
		d := &doc{lines: randomLines(r, r.IntN(40))}
		c := NewCache(d)
		for step := 0; step < 30; step++ {

			switch r.IntN(3) {
			case 0:
				if d.Len() > 0 {
					c.Prepare(r.IntN(d.Len()))
				}
			case 1:
				assertFresh(t, c, d, d.Len()-1)
			}
			first := r.IntN(d.Len() + 1)
			oldLast := first - 1
			if first < d.Len() {
				oldLast += r.IntN(min(4, d.Len()-first) + 1)
			}
			d.replace(c, first, oldLast, randomLines(r, r.IntN(4))...)
		}
		assertFresh(t, c, d, d.Len()-1)
	}
}

func TestCacheHugeUnclosedFenceStaysLinear(t *testing.T) {
	d := &doc{lines: []string{"```go"}}
	for i := 0; i < 6000; i++ {
		d.lines = append(d.lines, "x := 1")
	}
	c := NewCache(d)
	c.Prepare(d.Len() - 1)
	if c.Info(5900).Block != BlockCode {
		t.Fatal("expected code")
	}
}

func BenchmarkCacheTypeInParagraph(b *testing.B) {
	d := paragraphs(5000)
	c := NewCache(d)
	c.Prepare(4999)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		d.lines[2500] = "typing " + strings.Repeat("x", i%20)
		c.Invalidate(2500, 2500, 2500)
		c.Prepare(2550)
	}
}

func BenchmarkCacheTypeInCodeBlock(b *testing.B) {
	d := &doc{lines: []string{"```go"}}
	for i := 0; i < 60; i++ {
		d.lines = append(d.lines, "\tif err := doThing(ctx, \"name\", 42); err != nil { return err } // note")
	}
	d.lines = append(d.lines, "```")
	c := NewCache(d)
	c.Prepare(61)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {

		d.lines[30] = "\tx := " + strconv.Itoa(i)
		c.Invalidate(30, 30, 30)
		c.Prepare(61)
	}
}
