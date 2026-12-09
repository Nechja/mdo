package markdown

import (
	"strings"
	"testing"
	"time"
)

func qa5Tokenize(t *testing.T, name, text string) *Cache {
	t.Helper()
	began := time.Now()
	lines := Lines(strings.Split(text, "\n"))
	c := NewCache(lines)
	c.Prepare(len(lines) - 1)
	for i := range lines {
		checkSpans(t, lines[i], c.Line(i))
		c.Info(i)
	}
	Count(lines)
	Slides(lines)
	for i := range lines {
		if tb, ok := TableAt(lines, i); ok {
			tb.Lines()
		}
	}
	if took := time.Since(began); took > time.Second {
		t.Logf("%s: %d bytes took %v", name, len(text), took)
	}
	return c
}

func TestQA5PathologicalLinesTokenizeWithinBounds(t *testing.T) {
	inputs := map[string]string{
		"deep quotes":      strings.Repeat(">", 10_000) + " x",
		"deep spaced":      strings.Repeat("> ", 10_000) + "- [ ] x",
		"deep emphasis":    strings.Repeat("*", 10_000) + "x" + strings.Repeat("*", 10_000),
		"deep brackets":    strings.Repeat("[", 10_000) + "x" + strings.Repeat("](", 10_000),
		"deep backticks":   strings.Repeat("`", 10_000) + "x",
		"many backticks":   strings.Repeat("` ", 50_000),
		"megabyte prose":   strings.Repeat("word **bold** `code` [l](u) [[w|a]] #tag $m$ ", 1<<20/44),
		"megabyte stars":   strings.Repeat("*a ", 1<<20/3),
		"megabyte under":   strings.Repeat("_a ", 1<<20/3),
		"megabyte links":   strings.Repeat("[a](", 1<<20/4),
		"megabyte wiki":    strings.Repeat("[[a", 1<<20/3),
		"megabyte html":    strings.Repeat("<b ", 1<<20/3),
		"megabyte math":    strings.Repeat("$a ", 1<<20/3),
		"megabyte pipes":   "| a |\n|--|\n|" + strings.Repeat(" x \\|", 1<<20/5),
		"unclosed fence":   "```go\nfunc() {\n",
		"unclosed math":    "$$\nx\n",
		"html block":       "<div>\n*not md*\n</div>\n\n<!--\n# hidden\n-->\n# shown",
		"setext atx":       "Title\n===\n## A ##\nText\n---\n#\n####### 7",
		"table cjk":        "| 名前 | a \\| b |\n|:--|--:|\n| 日本語 | 你好 |",
		"bom frontmatter":  "\ufeff---\ntitle: x\n---\n# H",
		"dash frontmatter": "---\na: ---\n---\n# H",
	}
	for name, text := range inputs {
		qa5Tokenize(t, name, text)
	}
}

func TestQA5HeadingsAfterOddBlocks(t *testing.T) {
	cases := []struct {
		text  string
		level map[int]int
	}{
		{"```\n# code\n", map[int]int{1: 0}},
		{"<!--\n# hidden\n-->\n# shown", map[int]int{1: 0, 3: 1}},
		{"Title\n===\n## A ##", map[int]int{0: 1, 2: 2}},
		{"---\na: b\n---\n# H", map[int]int{0: 0, 3: 1}},
		{"####### seven\n#tag", map[int]int{0: 0, 1: 0}},
	}
	for _, c := range cases {
		cache := qa5Tokenize(t, c.text, c.text)
		for line, want := range c.level {
			if got := cache.HeadingLevel(line); got != want {
				t.Errorf("%q line %d: heading level %d, want %d", c.text, line, got, want)
			}
		}
	}
}
