package export

import (
	"regexp"
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
	"mdoffice/internal/ui/draw"
)

var (
	qaTagPattern  = regexp.MustCompile(`<(/?)([a-zA-Z][a-zA-Z0-9]*)((?:\s+[a-zA-Z-]+(?:="[^"<>]*")?)*)\s*>`)
	qaVoidTags    = map[string]bool{"meta": true, "br": true, "hr": true, "img": true, "input": true}
	qaRawTextTags = map[string]bool{"style": true}
	qaIDPattern   = regexp.MustCompile(` id="([^"]*)"`)
	qaHrefPattern = regexp.MustCompile(` href="#([^"]+)"`)
)

func qaWellFormed(t *testing.T, page string) {
	t.Helper()
	if !strings.HasPrefix(page, "<!DOCTYPE html>\n") {
		t.Errorf("the page does not start with the HTML5 doctype")
	}
	body := strings.TrimPrefix(page, "<!DOCTYPE html>\n")
	if open, end := strings.Index(body, "<style>"), strings.Index(body, "</style>"); open >= 0 && end > open {
		body = body[:open] + "<style>" + body[end:]
	}
	var stack []string
	rest := body
	for {
		lt := strings.IndexByte(rest, '<')
		if lt < 0 {
			break
		}
		if strings.ContainsRune(rest[:lt], '>') {
			t.Errorf("stray > in text %q", rest[:lt])
		}
		loc := qaTagPattern.FindStringSubmatchIndex(rest[lt:])
		if loc == nil || loc[0] != 0 {
			t.Fatalf("malformed tag at %q", rest[lt:min(len(rest), lt+60)])
		}
		m := qaTagPattern.FindStringSubmatch(rest[lt:])
		rest = rest[lt+loc[1]:]
		name := strings.ToLower(m[2])
		switch {
		case m[1] == "/":
			if len(stack) == 0 || stack[len(stack)-1] != name {
				t.Fatalf("</%s> closes %v", name, stack)
			}
			stack = stack[:len(stack)-1]
		case !qaVoidTags[name]:
			stack = append(stack, name)
		}
	}
	if len(stack) != 0 {
		t.Errorf("unclosed elements: %v", stack)
	}
	ids := map[string]bool{}
	for _, m := range qaIDPattern.FindAllStringSubmatch(body, -1) {
		if ids[m[1]] {
			t.Errorf("duplicate id %q", m[1])
		}
		ids[m[1]] = true
	}
	for _, m := range qaHrefPattern.FindAllStringSubmatch(body, -1) {
		if !ids[m[1]] {
			t.Errorf("in-page link #%s has no target", m[1])
		}
	}
}

const qaHostileNote = `---
title: "Quarterly <Review>"
author: Ada "Countess" Lovelace
date: 2026-12-02
---
# One & <only>

<script>document.title='pwned'</script>

<img src=x onerror="document.title='pwned'">

Inline <b onmouseover="alert(1)">html</b> <iframe src="javascript:alert(1)"></iframe> note[^a] again[^a].

[a](javascript:alert(1)) [b]( JaVaScRiPt:alert(1)) [c](<java	script:alert(1)>) [d](data:text/html,x) [e](vbscript:x) [f](<jav&#x09;ascript:alert(1)>)

![i](javascript:alert(1)) ![j](x" onerror="alert(1)) ![k](data:text/html;base64,PHNjcmlwdD4=) ![l](data:image/svg+xml,<svg onload=alert(1)>) ![m](<java	script:alert(1)>)

[[Roadmap|<img src=x onerror=alert(1)>]] [[Nowhere]] #tag

## Two

- a
  1. b
     - [x] c "quoted" 'single'

| A | B |
|:--|--:|
| <b>x</b> | =1+1 |

> [!tip] T <i>
> body

### One & <only>

[^a]: First.

    Second <para>.
`

func TestQAExportHostileMarkupIsEscapedAndThePageStaysWellFormed(t *testing.T) {
	doc := Parse(strings.Split(qaHostileNote, "\n"), Options{Name: "Note", LinkExt: "html", TOC: true})
	th := theme.NewRegistry().GetOrDefault("rainbow-dark")
	for _, look := range []Look{{Theme: th}, {Theme: th, PrintFriendly: true}} {
		page := RenderHTML(doc, look)
		qaWellFormed(t, page)
		body := page[strings.Index(page, "<body>"):]
		expectAbsent(t, body, "<script", "<iframe", "<b ", "<svg", "onerror=\"", "onmouseover=\"", "src=\"\"", "data:text/html", "data:image/svg")
		expectAbsent(t, strings.ToLower(strings.Join(strings.Fields(body), "")), "href=\"javascript:", "href=\"java&#9;script:", "src=\"java", "href=\"vbscript:", "href=\"data:")
		expectContains(t, page, "<title>Quarterly &lt;Review&gt;</title>", `<meta name="author" content="Ada &#34;Countess&#34; Lovelace">`,
			`<p class="doc-meta">Ada &#34;Countess&#34; Lovelace · 2026-12-02</p>`)
	}
}

func TestQAExportLinksCannotSmuggleAScriptSchemePastTheBrowser(t *testing.T) {
	for _, href := range []string{
		"javascript:alert(1)", " JavaScript:alert(1)", "java\tscript:alert(1)", "java\nscript:alert(1)", "\x01javascript:alert(1)",
		"vbscript:x", "data:text/html,<script>", "jav\rascript:x",
	} {
		if got := safeHref(href); got != "#" {
			t.Errorf("safeHref(%q) = %q", href, got)
		}
		if _, ok := safeImage(href); ok {
			t.Errorf("safeImage(%q) is allowed", href)
		}
	}
	for _, href := range []string{"https://example.com/a:b", "notes/a.html#x", "mailto:a@b.c", "#frag", "a/b:c.html", "?q=javascript:1"} {
		if got := safeHref(href); got != href {
			t.Errorf("safeHref(%q) = %q", href, got)
		}
	}
	if _, ok := safeImage("data:image/png;base64,AAAA"); !ok {
		t.Error("an inline PNG should stay an image")
	}
}

func TestQAExportContentsListsEveryHeadingOnceTheOptionIsOn(t *testing.T) {
	lines := strings.Split("# Top\n\n## A *b*\n\ntext\n\n### Deep\n\n## A *b*", "\n")
	with := RenderFragment(Parse(lines, Options{Name: "N", TOC: true}))
	expectContains(t, with, "<nav class=\"toc\" aria-label=\"Contents\">", `<li class="toc-1"><a href="#top">Top</a></li>`,
		`<li class="toc-2"><a href="#a-b">A b</a></li>`, `<li class="toc-3"><a href="#deep">Deep</a></li>`, `<li class="toc-2"><a href="#a-b-1">A b</a></li>`)
	if at, h1 := strings.Index(with, "<nav"), strings.Index(with, "<h1"); at < 0 || at > h1 {
		t.Errorf("the contents should come before the first heading:\n%s", with)
	}
	expectAbsent(t, RenderFragment(Parse(lines, Options{Name: "N"})), "<nav")
	expectAbsent(t, RenderFragment(Parse([]string{"# Only"}, Options{Name: "N", TOC: true})), "<nav")
}

func TestQAExportLinksToMissingNotesAreMarkedBrokenInsteadOfDead(t *testing.T) {
	opts := Options{Name: "N", LinkExt: "html", Missing: func(file string) bool { return file != "here.md" }}
	got := RenderFragment(Parse([]string{"[ok](here.md#part) [**gone**](lost.md) [web](https://e.com/x.md) [[Nowhere]]"}, opts))
	expectContains(t, got, `<a href="here.html#part">ok</a>`, `<span class="wikilink broken" title="Note not found"><strong>gone</strong></span>`,
		`<a href="https://e.com/x.md">web</a>`, `<span class="wikilink broken" title="Note not found">Nowhere</span>`)
	expectAbsent(t, got, "lost.html", "lost.md", "Nowhere.html")
	opts.LinkExt = "md"
	expectContains(t, RenderFragment(Parse([]string{"[gone](lost.md)"}, opts)), `<a href="lost.md">gone</a>`)
	if text := RenderText(Parse([]string{"[gone](lost.md) end"}, Options{Name: "N", LinkExt: "html", Missing: opts.Missing}), 80); text != "gone end\n" {
		t.Errorf("plain text of a broken link: %q", text)
	}
}

func TestQAExportFootnoteBackLinkStaysOnTheLastLineOfALongNote(t *testing.T) {
	got := fragment("Text[^a].\n\n[^a]: First.\n\n    Second.")
	expectContains(t, got, "<li id=\"fn-1\"><p>First.</p>\n<p>Second.<a class=\"back\" href=\"#fnref-1\" aria-label=\"Back to text\">↩</a></p>\n</li>")
}

func TestQAExportFrontMatterTitleIsNotRepeatedAboveAnIdenticalHeading(t *testing.T) {
	same := parse("---\ntitle: Plan\n---\n# Plan\n\nbody")
	expectAbsent(t, RenderFragment(same), "doc-title")
	if same.title != "Plan" {
		t.Errorf("title %q", same.title)
	}
	expectContains(t, fragment("---\ntitle: Plan\nauthor: [Ada, Grace]\n---\n# Other"), `<p class="doc-title">Plan</p>`, `<p class="doc-meta">Ada, Grace</p>`)
	if got := RenderText(parse("---\ntitle: Plan\nauthor: Ada\ndate: 2026-01-02\n---\n# Other\n\nbody"), 40); got != "Plan\nAda · 2026-01-02\n\nOther\n=====\n\nbody\n" {
		t.Errorf("plain text head: %q", got)
	}
}

func TestQAExportPlainTextKeepsQuotePrefixesWidthsAndColumnsWithWideText(t *testing.T) {
	src := strings.Join([]string{
		"> outer", "> > inner words", "",
		"- 日本語のリスト項目は長くても正しくインデントされるべきですよね", "",
		"> 引用された日本語のテキストも同じように折り返されるべきです", "",
		"| 名前 | Qty |", "|:--|--:|", "| 鉛筆 | 2 |", "| 👩‍👩‍👧‍👦 pen | 10 |",
	}, "\n")
	got := RenderText(parse(src), 30)
	want := strings.Join([]string{
		"> outer", ">", "> > inner words", "",
		"- 日本語のリスト項目は長くても", "  正しくインデントされるべきで", "  すよね", "",
		"> 引用された日本語のテキストも", "> 同じように折り返されるべきで", "> す", "",
		"名前    Qty", "------  ---", "鉛筆      2", "👩‍👩‍👧‍👦 pen   10", "",
	}, "\n")
	if got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
	for _, line := range strings.Split(got, "\n") {
		if draw.TextWidth(line) > 30 {
			t.Errorf("line wider than 30 cells: %q", line)
		}
	}
}

func TestQAExportPrintVariantHasNoDarkSurfaceInAnyTheme(t *testing.T) {
	surface := regexp.MustCompile(`--((?:[a-z-]+-)?bg):(#[0-9a-f]{6});`)
	for _, th := range theme.Builtins() {
		css := Look{Theme: th, PrintFriendly: true}.CSS()
		found := surface.FindAllStringSubmatch(css, -1)
		if len(found) < 5 {
			t.Fatalf("%s: surfaces not found in %q", th.ID, css[:200])
		}
		for _, m := range found {
			if lum := theme.MustHex(m[2]).Luminance(); lum < 0.6 {
				t.Errorf("%s print --%s is %s (luminance %.2f)", th.ID, m[1], m[2], lum)
			}
		}
		expectContains(t, css, "color-scheme:light", "@media print", "break-inside:avoid", "overflow-wrap:break-word")
	}
}
