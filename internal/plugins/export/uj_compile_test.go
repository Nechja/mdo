package export

import (
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

func compiled(notes ...[]string) []string {
	var lines []string
	for i, body := range notes {
		if i > 0 {
			lines = append(lines, "", pageBreak)
		}
		lines = append(lines, "", sourceLine("/v/"+string(rune('a'+i))+".md"), "")
		lines = append(lines, body...)
	}
	return lines
}

func inSet(from, target string) (string, bool) {
	switch target {
	case "a":
		return "/v/a.md", true
	case "b":
		return "/v/b.md", true
	}
	return "/v/" + target + ".md", false
}

func TestUJCompiledFootnotesKeepEveryNote(t *testing.T) {
	lines := compiled(
		[]string{"First claim[^1].", "", "[^1]: From a."},
		[]string{"Second claim[^1].", "", "[^1]: From b."},
	)
	page := RenderFragment(Parse(lines, Options{Within: inSet}))
	for _, want := range []string{`href="#fn-1">1</a>`, `href="#fn-2">2</a>`, "From a.", "From b."} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in\n%s", want, page)
		}
	}
}

func TestUJEmbeddedNotesKeepTheirOwnFootnotes(t *testing.T) {
	lines := []string{"Top[^1].", "", sourceLine("/v/b.md"), "", "Inner[^1].", "", "[^1]: Inner note.", "", sourceLine(""), "", "After[^1].", "", "[^1]: Top note."}
	page := RenderFragment(Parse(lines, Options{}))
	if !strings.Contains(page, "Inner note.") || !strings.Contains(page, "Top note.") {
		t.Fatalf("a footnote was lost:\n%s", page)
	}
	if strings.Count(page, `<li id="fn-`) != 2 {
		t.Fatalf("want two footnotes:\n%s", page)
	}
}

func TestUJCompiledLinksBecomeAnchors(t *testing.T) {
	lines := compiled(
		[]string{"# Intro", "", "## Protocol", "", "See [[b#Protocol]], [[b]], [[#Protocol]] and [[Elsewhere]]."},
		[]string{"# Methods", "", "## Protocol", "", "Back to [[a#Intro]] and [the start](a.md#intro)."},
	)
	resolve := func(target, heading string) (string, bool) { return "../" + target + ".html", true }
	file := func(f string) (string, bool) { return "/v/" + f, f == "a.md" }
	page := RenderFragment(Parse(lines, Options{Within: inSet, WithinFile: file, Resolve: resolve, PlainLinks: true, NoteTitles: map[string]string{"/v/b.md": "Methods"}}))
	for _, want := range []string{
		`<div class="note-start" id="note-a"></div>`, `<div class="note-start" id="note-b"></div>`,
		`<h2 id="protocol-1">Protocol</h2>`, `href="#protocol-1">Protocol</a>`, `href="#note-b">Methods</a>`,
		`href="#protocol">Protocol</a>`, `href="#intro">Intro</a>`, `<a href="#intro">the start</a>`, "and Elsewhere.",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in\n%s", want, page)
		}
	}
	if strings.Contains(page, "../") {
		t.Errorf("a relative note link survived:\n%s", page)
	}
}

func TestUJPageBreakMarkers(t *testing.T) {
	for _, marker := range []string{"<!-- pagebreak -->", "<!--page break-->", `\pagebreak`, `\newpage`, `<div style="page-break-after: always"></div>`, `<div style="break-before: page;"></div>`} {
		doc := Parse([]string{"one", "", marker, "", "two"}, Options{})
		if len(doc.blocks) != 3 || doc.blocks[1].kind != nodePageBreak {
			t.Errorf("%q is not a page break", marker)
		}
	}
	doc := Parse([]string{"```", `\newpage`, "```"}, Options{})
	if len(doc.blocks) != 1 || doc.blocks[0].kind != nodeCode {
		t.Errorf("a marker inside code became a page break")
	}
}

func TestUJTitlePageComesFirst(t *testing.T) {
	doc := Parse([]string{"# One", "", "Text."}, Options{Title: "My Book", TitlePage: true})
	page := RenderFragment(doc)
	if !strings.HasPrefix(page, "<section class=\"title-page\">\n<p class=\"cover-title\">My Book</p>\n</section>\n<div class=\"page-break\"></div>") {
		t.Fatalf("no title page:\n%s", page)
	}
	if text := RenderText(doc, 80); !strings.HasPrefix(text, "My Book\n\n\f") {
		t.Fatalf("plain text has no title page: %q", text)
	}
}

func TestUJPaperFollowsTheLocale(t *testing.T) {
	cases := map[string]string{"en_US.UTF-8": paperLetter, "en_GB.UTF-8": paperA4, "de_DE": paperA4, "C": paperLetter, "": paperLetter, "fr_CA.UTF-8": paperLetter}
	for locale, want := range cases {
		got := localePaper(func(key string) string {
			if key == "LANG" {
				return locale
			}
			return ""
		})
		if got != want {
			t.Errorf("LANG=%q gives %s, want %s", locale, got, want)
		}
	}
	paper := localePaper(func(key string) string {
		return map[string]string{"LC_PAPER": "en_GB.UTF-8", "LANG": "en_US.UTF-8"}[key]
	})
	if paper != paperA4 {
		t.Errorf("LC_PAPER did not win over LANG: %s", paper)
	}
}

func TestUJPrintedPageSizeAndDarkCheckboxes(t *testing.T) {
	css := Look{Theme: theme.Builtins()[0], Neutral: true, Paper: paperA4}.CSS()
	for _, want := range []string{"@page{size:A4}", "li.task>input{appearance:none", "border:1.5px solid #000", "li.task>input:checked{background:#000"} {
		if !strings.Contains(css, want) {
			t.Errorf("print CSS lacks %q", want)
		}
	}
}

func TestUJPDFDefaultsToTheNeutralLookWithoutStripes(t *testing.T) {
	var light *theme.Theme
	for _, th := range theme.Builtins() {
		if !th.Dark && len(th.Stripes()) > 0 {
			light = th
			break
		}
	}
	if look := pdfLook(light, pdfNeutral); !look.Neutral || len(look.stripes()) != 0 || strings.Contains(look.CSS(), "linear-gradient") {
		t.Errorf("the default PDF look still has stripes")
	}
	if look := pdfLook(light, pdfLight); look.Neutral || len(look.stripes()) == 0 {
		t.Errorf("the light PDF style lost the theme stripes")
	}
}

func TestUJChapterLinksDropOrderingNumbers(t *testing.T) {
	within := func(from, target string) (string, bool) { return "/v/" + target + ".md", true }
	page := RenderFragment(Parse([]string{"See [[02 Methods]] and [[03_Results|the results]]."}, Options{Within: within}))
	for _, want := range []string{">Methods</a>", ">the results</a>"} {
		if !strings.Contains(page, want) {
			t.Errorf("missing %q in\n%s", want, page)
		}
	}
}
