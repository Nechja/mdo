package export

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"mdoffice/internal/core/theme"
)

var qa5Tag = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)([^<>]*?)(/?)>`)

var qa5Void = map[string]bool{"br": true, "hr": true, "img": true, "meta": true, "link": true, "input": true, "col": true, "wbr": true, "source": true}

var qa5RawText = regexp.MustCompile(`(?s)<(style|script)\b[^>]*>.*?</(style|script)>`)

func qa5Balanced(t *testing.T, name, page string) {
	t.Helper()
	body := qa5RawText.ReplaceAllString(page, "")
	body = regexp.MustCompile(`(?s)<!--.*?-->`).ReplaceAllString(body, "")
	body = strings.Replace(body, "<!DOCTYPE html>", "", 1)
	var stack []string
	for _, m := range qa5Tag.FindAllStringSubmatch(body, -1) {
		tag := strings.ToLower(m[2])
		switch {
		case qa5Void[tag] || m[4] == "/":
		case m[1] == "":
			stack = append(stack, tag)
		default:
			if len(stack) == 0 || stack[len(stack)-1] != tag {
				t.Fatalf("%s: </%s> closes %v", name, tag, stack[max(0, len(stack)-3):])
			}
			stack = stack[:len(stack)-1]
		}
	}
	if len(stack) != 0 {
		t.Fatalf("%s: unclosed %v", name, stack[max(0, len(stack)-5):])
	}
	text := qa5Tag.ReplaceAllString(body, "")
	if i := strings.IndexAny(text, "<>"); i >= 0 {
		t.Fatalf("%s: raw %q in text near %q", name, text[i], text[max(0, i-30):min(len(text), i+30)])
	}
}

func qa5Render(t *testing.T, name, src string) string {
	t.Helper()
	began := time.Now()
	doc := parse(src)
	page := RenderHTML(doc, Look{Theme: theme.NewRegistry().GetOrDefault("rainbow-light")})
	text := RenderText(doc, 72)
	if took := time.Since(began); took > time.Second {
		t.Logf("%s: rendering %d bytes took %v", name, len(src), took)
	}
	qa5Balanced(t, name, page)
	_ = text
	return page
}

var qa5Pathological = map[string]string{
	"deep quotes":       strings.Repeat(">", 10_000) + " deep",
	"deep quote lines":  strings.Repeat("> ", 2_000) + "a\n" + strings.Repeat("> ", 1_000) + "b",
	"deep list":         qa5DeepList(1_000),
	"deep emphasis":     strings.Repeat("*", 10_000) + "x" + strings.Repeat("*", 10_000),
	"deep brackets":     strings.Repeat("[", 10_000) + "x" + strings.Repeat("]", 10_000),
	"megabyte line":     strings.Repeat("word **bold** `code` [l](u) ", 1<<20/28),
	"unclosed fence":    "# T\n\n```go\nfunc main() {\n<script>",
	"unclosed tilde":    "~~~\n<b>\n",
	"unclosed math":     "$$\nx < y\n",
	"unclosed comment":  "a\n<!-- never closed\n<b>",
	"html block":        "<div class=\"x\">\n<b>bold</b>\n</div>\n\n<script>alert(1)</script>\n\n<details><summary>s</summary>\n\nbody\n</details>",
	"setext atx mix":    "Title\n=====\n## Sub ##\nText\n---\n# \n#\n####### seven\n#notheading",
	"escaped pipes cjk": "| 名前 | a \\| b | `x|y` |\n|:--|:-:|--:|\n| 日本語 | 你好\\|世界 | [[n\\|alias]] |\n| only one |",
	"footnotes":         "Text[^1] and[^missing] and[^2].\n\n[^1]: first <b>\n[^2]: second [^1]\n[^1]: duplicate",
	"math":              "Inline $a<b$ and $$c>d$$ and \\$5.\n\n$$\n\\frac{1}{2} < x\n$$",
	"front matter dash": "---\ntitle: a --- b\ntags: [x]\nbody: |\n  ---\n---\n# Heading",
	"bom front matter":  "\ufeff---\ntitle: BOM\n---\nbody",
	"only front matter": "---\n---",
	"unclosed front":    "---\ntitle: x\n# not a heading",
	"hr not front":      "text\n---\nmore\n---",
	"injection": "[x](javascript:alert(1)) [y](JaVaScRiPt:alert(1)) [z](\" onmouseover=\"alert(1)) " +
		"![a\" onerror=\"x](p.png \"t\\\" onload=\\\"y\") <a href=x>raw</a> [[<b>|<i>]] `<code>` &amp; &lt; & <",
	"nul and controls": "a\x00b\x1bc\r\nd",
	"tabs everywhere":  "\t- a\n\t\t- b\n\t```\n\tcode\n\t```",
}

func qa5DeepList(depth int) string {
	var sb strings.Builder
	for i := range depth {
		fmt.Fprintf(&sb, "%s- item %d\n", strings.Repeat("  ", i), i)
	}
	return sb.String()
}

func TestQA5PathologicalMarkdownExportsWellFormedHTML(t *testing.T) {
	for name, src := range qa5Pathological {
		qa5Render(t, name, src)
	}
}

func TestQA5ExportNeverEmitsExecutableURLsOrBreaksAttributes(t *testing.T) {
	page := qa5Render(t, "injection", qa5Pathological["injection"])
	lower := regexp.MustCompile(`"[^"<>]*"`).ReplaceAllString(strings.ToLower(page), `""`)
	if strings.Contains(strings.ToLower(page), "javascript:") {
		t.Error("a javascript: URL survived into the export")
	}
	for _, bad := range []string{" onmouseover=", " onerror=", " onload=", "<script>alert", "<a href=x>"} {
		if strings.Contains(lower, bad) {
			i := strings.Index(lower, bad)
			t.Errorf("export contains %q: %s", bad, lower[max(0, i-60):min(len(lower), i+60)])
		}
	}
	html := qa5Render(t, "html block", qa5Pathological["html block"])
	if strings.Contains(html, "<script>alert") {
		t.Error("an HTML block in the note became live script in the export")
	}
}

func TestQA5FrontMatterEdgeCasesStayOutOfTheBody(t *testing.T) {
	cases := map[string][]string{
		"front matter dash": {"<h1", "Heading"},
		"bom front matter":  {"body"},
	}
	for name, wants := range cases {
		page := qa5Render(t, name, qa5Pathological[name])
		body := page[strings.Index(page, "<body"):]
		for _, want := range wants {
			if !strings.Contains(body, want) {
				t.Errorf("%s: %q missing", name, want)
			}
		}
		for _, leak := range []string{"title:", "tags:", "\ufeff"} {
			if strings.Contains(body, leak) {
				t.Errorf("%s: front matter %q leaked into the body", name, leak)
			}
		}
	}
}

func TestQA5OnlyShortTablesAndCodeRefuseToSplitAcrossPrintedPages(t *testing.T) {
	long := "```\n" + strings.Repeat("x\n", longCodeLines+1) + "```\n\n| a |\n|--|\n" + strings.Repeat("| r |\n", longTableRows+1)
	short := "```\nx\n```\n\n| a |\n|--|\n| r |\n"
	page := qa5Render(t, "long", long)
	expectContains(t, page, `<pre class="code long">`, `<table class="long">`, "pre:not(.long),table:not(.long)", "tr{break-inside:avoid}")
	small := qa5Render(t, "short", short)
	if strings.Contains(small, `class="code long"`) || strings.Contains(small, `<table class="long">`) {
		t.Error("a short block was marked long, so it may split across pages")
	}
}

func TestQA5ExportingAListNestedThreeThousandDeepStaysFast(t *testing.T) {
	cases := map[string]string{
		"plain":            qa5DeepList(3_000),
		"table above":      "| a | b |\n|---|---|\n| 1 | 2 |\n\n" + qa5DeepList(3_000),
		"pipes every item": strings.ReplaceAll(qa5DeepList(3_000), "item", "a | b"),
	}
	for name, src := range cases {
		began := time.Now()
		doc := parse(src)
		page := RenderHTML(doc, Look{Theme: theme.NewRegistry().GetOrDefault("rainbow-light")})
		RenderText(doc, 72)
		took := time.Since(began)
		t.Logf("%s: %d bytes exported in %v", name, len(src), took)
		if took > 5*time.Second {
			t.Errorf("%s: exporting took %v", name, took)
		}
		if got := strings.Count(page, "<ul"); got != 3_000 {
			t.Errorf("%s: %d nested lists, want 3000", name, got)
		}
	}
	page := RenderHTML(parse("| a | b |\n|---|---|\n| 1 | 2 |\n\n- x\n  | c | d |\n  |---|---|\n  | 3 | 4 |\n"), Look{Theme: theme.NewRegistry().GetOrDefault("rainbow-light")})
	if strings.Count(page, "<table") != 2 {
		t.Errorf("a table inside a list item was lost:\n%s", page)
	}
}
