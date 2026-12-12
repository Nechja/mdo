package export

import (
	"strings"
	"testing"
	"time"
)

func TestUJInlineAndDisplayMathBecomeMathML(t *testing.T) {
	doc := parse("Energy $E = mc^2$ and $$\\sum_i x_i$$ here.\n\n$$\n\\frac{a}{b}\n\\le 1\n$$\n\nAfter.")
	page := RenderFragment(doc)
	expectContains(t, page,
		"<p>Energy <math><semantics><mrow><mi>E</mi><mo>=</mo>",
		`and <math display="block"><semantics>`, "<munder><mo largeop=\"true\" movablelimits=\"true\">∑</mo>",
		"</p>\n<math display=\"block\"><semantics><mrow><mfrac>", "<mo>≤</mo>",
		"<p>After.</p>",
	)
	if strings.Contains(page, "$") {
		t.Errorf("dollar signs leaked into the HTML:\n%s", page)
	}
	text := RenderText(doc, 80)
	for _, want := range []string{"Energy $E = mc^2$ and $$\\sum_i x_i$$ here.", "$$\n\\frac{a}{b}\n\\le 1\n$$"} {
		if !strings.Contains(text, want) {
			t.Errorf("plain text lost the TeX source %q:\n%s", want, text)
		}
	}
}

func TestUJDollarsThatAreNotMathStayText(t *testing.T) {
	cases := map[string]string{
		"It costs $5 and $10 today.":  "<p>It costs $5 and $10 today.</p>",
		"Escaped \\$x$ stays.":        "<p>Escaped $x$ stays.</p>",
		"Code `$x$` stays.":           "<p>Code <code>$x$</code> stays.</p>",
		"A lone $ sign.":              "<p>A lone $ sign.</p>",
		"Between $ spaces $ is text.": "<p>Between $ spaces $ is text.</p>",
		"Range $1-$2 is money.":       "<p>Range $1-$2 is money.</p>",
		"Line $a\nb$ do not join.":    "<p>Line $a\nb$ do not join.</p>",
		"```\n$$\nx\n$$\n```":         "<pre class=\"code\"><code>$$\nx\n$$</code></pre>",
		"$$\nnever closed\n\nmore":    "<p>$$\nnever closed</p>\n<p>more</p>",
		"$$$$ empty":                  "<p>$$$$ empty</p>",
	}
	for src, want := range cases {
		if got := RenderFragment(parse(src)); !strings.Contains(got, want) {
			t.Errorf("%q\n got  %q\n want %q", src, got, want)
		}
	}
}

func TestUJMathBlocksWorkInsideListsAndQuotesAndBreakParagraphs(t *testing.T) {
	page := RenderFragment(parse("Text before\n$$\nx^2\n$$ then words\n\n> $$\n> y\n> $$\n\n- item\n\n  $$\n  z\n  $$\n"))
	expectContains(t, page,
		"<p>Text before</p>\n<math display=\"block\">", "<msup><mi>x</mi><mn>2</mn></msup>", "<p>then words</p>",
		"<blockquote>\n<math display=\"block\"><semantics><mrow><mi>y</mi>",
		"<math display=\"block\"><semantics><mrow><mi>z</mi>",
	)
}

func TestUJHostileMathCannotInjectMarkup(t *testing.T) {
	src := "Try $\\text{</math><script>alert(1)</script>}$ and\n\n$$\n</math><img src=x onerror=alert(1)>\n$$\n"
	page := qa5Render(t, "hostile math", src)
	for _, bad := range []string{"<script>alert", "<img src=x"} {
		if strings.Contains(page[strings.Index(page, "<body"):], bad) {
			t.Errorf("hostile TeX produced %q", bad)
		}
	}
	expectContains(t, page, "&lt;/math&gt;&lt;script&gt;")
}

func TestUJUnknownTeXCommandsShowTheirSourceInRed(t *testing.T) {
	page := qa5Render(t, "unknown command", "See $\\foo{x} + 1$.")
	expectContains(t, page, `<mtext class="tex-unknown">\foo</mtext>`, "<mi>x</mi>", ".tex-unknown{color:")
}

func TestUJMegabyteOfDollarsExportsQuickly(t *testing.T) {
	for name, src := range map[string]string{
		"inline":  strings.Repeat("$a ", 1<<20/3),
		"display": strings.Repeat("$$ ", 1<<20/3),
		"lines":   strings.Repeat("$a b\n", 1<<20/5),
	} {
		began := time.Now()
		page := qa5Render(t, name, src)
		if took := time.Since(began); took > 3*time.Second*raceMultiplier {
			t.Errorf("%s: took %v", name, took)
		}
		if strings.Contains(page, "<math") {
			t.Errorf("%s: unpaired dollars became math", name)
		}
	}
}
