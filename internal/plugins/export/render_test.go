package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

func parse(src string) *document {
	return Parse(strings.Split(src, "\n"), Options{Name: "Note", LinkExt: "html", Resolve: func(target, heading string) (string, bool) {
		if target == "Roadmap" {
			href := "Roadmap.html"
			if heading != "" {
				href += "#" + slug(heading)
			}
			return href, true
		}
		return "", false
	}})
}

func fragment(src string) string { return RenderFragment(parse(src)) }

func expectContains(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func expectAbsent(t *testing.T, got string, unwanted ...string) {
	t.Helper()
	for _, s := range unwanted {
		if strings.Contains(got, s) {
			t.Errorf("unexpected %q in:\n%s", s, got)
		}
	}
}

func TestInlineMarkup(t *testing.T) {
	cases := []struct{ src, want string }{
		{"**bold** and *it* and ***both***", "<p><strong>bold</strong> and <em>it</em> and <strong><em>both</em></strong></p>"},
		{"**bold *nested* more**", "<p><strong>bold <em>nested</em> more</strong></p>"},
		{"*a **b** c*", "<p><em>a <strong>b</strong> c</em></p>"},
		{"snake_case_name and _under_", "<p>snake_case_name and <em>under</em></p>"},
		{"2 * 3 * 4", "<p>2 * 3 * 4</p>"},
		{"~~gone~~ ==lit==", "<p><del>gone</del> <mark>lit</mark></p>"},
		{"`a < b` and ``x ` y``", "<p><code>a &lt; b</code> and <code>x ` y</code></p>"},
		{"`**not bold**`", "<p><code>**not bold**</code></p>"},
		{`\*literal\* <script>`, "<p>*literal* &lt;script&gt;</p>"},
		{`[link](https://example.com "Title")`, `<p><a href="https://example.com" title="Title">link</a></p>`},
		{"[paren](https://e.com/a_(b))", `<p><a href="https://e.com/a_(b)">paren</a></p>`},
		{"[note](other.md#part)", `<p><a href="other.html#part">note</a></p>`},
		{"[x](javascript:alert(1))", `<p><a href="#">x</a></p>`},
		{"see https://example.com/a.", `<p>see <a href="https://example.com/a">https://example.com/a</a>.</p>`},
		{"<https://example.com>", `<p><a href="https://example.com">https://example.com</a></p>`},
		{"![alt *text*](img.png)", `<p><img src="img.png" alt="alt text"></p>`},
		{"[[Roadmap]] and [[Roadmap#Next Up|soon]]", `<p><a class="wikilink" href="Roadmap.html">Roadmap</a> and <a class="wikilink" href="Roadmap.html#next-up">soon</a></p>`},
		{"[[Nowhere]]", `<p><span class="wikilink broken" title="Note not found">Nowhere</span></p>`},
		{"a #todo/now but not a#b", `<p>a <span class="tag">#todo/now</span> but not a#b</p>`},
		{"AT&amp;T &copy; & co", "<p>AT&amp;T &copy; &amp; co</p>"},
		{"one  \ntwo\nthree", "<p>one<br>\ntwo\nthree</p>"},
		{"unclosed **bold and [link", "<p>unclosed **bold and [link</p>"},
	}
	for _, c := range cases {
		if got := strings.TrimSpace(fragment(c.src)); got != c.want {
			t.Errorf("%q\n got  %s\n want %s", c.src, got, c.want)
		}
	}
}

func TestBlocks(t *testing.T) {
	got := fragment(strings.Join([]string{
		"---", "title: Front Title", "tags: [a]", "---", "",
		"# One", "", "Setext", "------", "", "## One", "",
		"- [x] done", "- [ ] open", "  1. first", "  2. second", "",
		"3. three", "4. four", "",
		"> quoted **text**", "> more", "",
		"> [!warning] Careful", "> body", "",
		"***", "",
		"<!-- hidden -->", "",
		"Para one", "continues.", "",
	}, "\n"))
	expectContains(t, got,
		`<p class="doc-title">Front Title</p>`,
		`<h1 id="one">One</h1>`, `<h2 id="setext">Setext</h2>`, `<h2 id="one-1">One</h2>`,
		`<li class="task done"><input type="checkbox" disabled checked><span class="task-text">done</span></li>`,
		`<li class="task"><input type="checkbox" disabled><span class="task-text">open</span>`,
		"<ol>\n<li>first</li>\n<li>second</li>\n</ol>",
		"<ol start=\"3\">\n<li>three</li>\n<li>four</li>\n</ol>",
		"<blockquote>\n<p>quoted <strong>text</strong>\nmore</p>\n</blockquote>",
		`<aside class="callout callout-warning">`, `<p class="callout-title">Careful</p>`, "<p>body</p>",
		"<hr>", "<p>Para one\ncontinues.</p>",
	)
	expectAbsent(t, got, "hidden", "tags:", "---")
}

func TestLooseListAndNestedBlocks(t *testing.T) {
	got := fragment("- one\n\n  still one\n\n- two\n\n      code\n")
	expectContains(t, got, "<li><p>one</p>\n<p>still one</p>\n</li>", "<li><p>two</p>")
	tight := fragment("* a\n* b\n\ntext")
	expectContains(t, tight, "<ul>\n<li>a</li>\n<li>b</li>\n</ul>\n<p>text</p>")
}

func TestCodeBlocksAreHighlightedAndEscaped(t *testing.T) {
	got := fragment("```go\nfunc main() { x := \"<b>\" } // hi\n```\n\n```\nplain <tag>\n```\n\n~~~python\ndef f(): return 1\n~~~")
	expectContains(t, got,
		`<pre class="code" data-lang="go"><code>`, `<span class="k">func</span>`, `<span class="s">&#34;&lt;b&gt;&#34;</span>`,
		`<span class="c">// hi</span>`, "<pre class=\"code\"><code>plain &lt;tag&gt;</code></pre>",
		`data-lang="python"`, `<span class="k">def</span>`, `<span class="n">1</span>`,
	)
}

func TestUnclosedFenceTakesTheRest(t *testing.T) {
	got := fragment("```\n# not a heading\n- not a list")
	expectContains(t, got, "<code># not a heading\n- not a list</code>")
	expectAbsent(t, got, "<h1", "<li>")
}

func TestTabIndentedFenceDoesNotClose(t *testing.T) {
	got := fragment("```\nkept\n\t```\n# still code\n```\n# heading")
	expectContains(t, got, "<code>kept\n\t```\n# still code</code>", "<h1")
}

func TestTildeFenceInfoMayContainBackticks(t *testing.T) {
	got := fragment("~~~ js `odd`\nlet x\n~~~\n# after")
	expectContains(t, got, `data-lang="js"`, "<h1")
	expectAbsent(t, got, "<p>~~~")
}

func TestTablesShowComputedValuesAndAlignment(t *testing.T) {
	got := fragment("| Month | Income | Costs | Net |\n|:------|-------:|:-----:|-----|\n| Jan | 1200 | 800 | =B2-C2 |\n| Feb | 1350 | 790 | =B3-C3 |\n| **Total** | | | =SUM(D2:D3) |\n")
	expectContains(t, got,
		`<th class="al">Month</th><th class="ar">Income</th><th class="ac">Costs</th><th>Net</th>`,
		`<td class="computed" title="=B2-C2">400</td>`, `<td class="computed" title="=B3-C3">560</td>`,
		`<td class="computed" title="=SUM(D2:D3)">960</td>`, `<td class="al"><strong>Total</strong></td>`,
	)
	expectAbsent(t, got, ">=B2-C2<")
}

func TestPixelsBlockBecomesPNGDataURI(t *testing.T) {
	got := fragment("```pixels\npalette: . #000000, a #ff0000\naa..\n.aa.\n```")
	expectContains(t, got, `<figure class="pixels"><img alt="Pixel art, 4×2"`, `src="data:image/png;base64,iVBOR`)
}

func TestFootnotesAreNumberedByFirstReference(t *testing.T) {
	got := fragment("Second[^b] then first[^a] and again[^b]. Unknown[^zz].\n\n[^a]: Alpha *note*\n[^b]: Beta\n    continued\n")
	expectContains(t, got,
		`Second<sup class="fn"><a id="fnref-1" href="#fn-1">1</a></sup>`,
		`first<sup class="fn"><a id="fnref-2" href="#fn-2">2</a></sup>`,
		`again<sup class="fn"><a href="#fn-1">1</a></sup>`, "Unknown[^zz].",
		`<li id="fn-1">Beta`, `<li id="fn-2">Alpha <em>note</em><a class="back" href="#fnref-2"`,
	)
	if strings.Index(got, `id="fn-1"`) > strings.Index(got, `id="fn-2"`) {
		t.Errorf("footnotes out of order:\n%s", got)
	}
	expectAbsent(t, got, "[^a]:")
}

func TestTitlePrecedence(t *testing.T) {
	if got := parse("---\ntitle: FM\n---\n# H1").title; got != "FM" {
		t.Errorf("front matter title: %q", got)
	}
	if got := parse("text\n\n# The *H1*").title; got != "The H1" {
		t.Errorf("heading title: %q", got)
	}
	if got := parse("just text").title; got != "Note" {
		t.Errorf("fallback title: %q", got)
	}
}

func TestPlainText(t *testing.T) {
	src := strings.Join([]string{
		"# Title *here*", "",
		"A **bold** paragraph with a [link](https://example.com) and [[Roadmap|the roadmap]] that is long enough to wrap.", "",
		"- [x] done", "- item with a long tail that must wrap under its own text and not the bullet", "  1. nested", "",
		"> quoted words", "",
		"```go", "x := 1", "```", "",
		"| Name | Qty |", "|:-----|----:|", "| Pen | 10 |", "| Sum | =SUM(B2:B2) |", "",
		"Note[^n].", "", "[^n]: The note.",
	}, "\n")
	got := RenderText(parse(src), 40)
	want := strings.Join([]string{
		"Title here", "==========", "",
		"A bold paragraph with a link", "(https://example.com) and the roadmap", "that is long enough to wrap.", "",
		"- [x] done", "- item with a long tail that must wrap", "  under its own text and not the bullet", "  1. nested", "",
		"> quoted words", "",
		"    x := 1", "",
		"Name  Qty", "----  ---", "Pen    10", "Sum    10", "",
		"Note[1].", "",
		"------------", "[1] The note.", "",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, line := range strings.Split(got, "\n") {
		if len([]rune(line)) > 40 {
			t.Errorf("line longer than 40: %q", line)
		}
	}
	if RenderText(parse(""), 80) != "" {
		t.Error("an empty document should export as empty text")
	}
}

func TestCSSFollowsThemeAndPrintVariantKeepsContrastOnWhite(t *testing.T) {
	reg := theme.NewRegistry()
	dark, _ := reg.Get("trans-dark")
	css := Look{Theme: dark}.CSS()
	expectContains(t, css,
		"--bg:"+dark.Style(theme.EditorBG).BG.Hex()+";",
		"--h1:"+dark.Style(theme.MDHeading1).FG.Hex()+";",
		"--code-k:"+dark.Style(theme.CodeKeyword).FG.Hex()+";",
		"color-scheme:dark",
	)
	for _, stripe := range dark.Stripes() {
		expectContains(t, css, stripe.Hex())
	}
	for _, th := range reg.List() {
		look := Look{Theme: th, PrintFriendly: true}
		if look.background().Hex() != "#ffffff" {
			t.Fatalf("%s: print background %s", th.ID, look.background().Hex())
		}
		for _, v := range cssVariables {
			if strings.HasPrefix(v.name, "code") || v.name == "inline-code" {
				continue
			}
			if ratio := theme.Contrast(look.ink(v.role, paper), paper); ratio < 4.45 {
				t.Errorf("%s: --%s has contrast %.2f on white", th.ID, v.name, ratio)
			}
		}
	}
}

func TestWriteSamplePages(t *testing.T) {
	dir := os.Getenv("MDO_EXPORT_SAMPLES")
	if dir == "" {
		t.Skip("set MDO_EXPORT_SAMPLES to a folder to write sample pages")
	}
	src, err := os.ReadFile(filepath.Join("testdata", "sample.md"))
	if err != nil {
		t.Fatal(err)
	}
	reg := theme.NewRegistry()
	for _, id := range []string{"trans-dark", "rainbow-light", "lesbian-dark", "nonbinary-light"} {
		th, _ := reg.Get(id)
		doc := parse(string(src))
		os.WriteFile(filepath.Join(dir, id+".html"), []byte(RenderHTML(doc, Look{Theme: th})), 0o644)
		os.WriteFile(filepath.Join(dir, id+"-print.html"), []byte(RenderHTML(doc, Look{Theme: th, PrintFriendly: true})), 0o644)
	}
	os.WriteFile(filepath.Join(dir, "sample.txt"), []byte(RenderText(parse(string(src)), 72)), 0o644)
}
