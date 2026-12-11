package export

import (
	"strings"
	"testing"

	"mdoffice/internal/core/theme"
)

func TestUJNotesCanSitAfterEachChapter(t *testing.T) {
	lines := compiled(
		[]string{"# Eins", "", "Erste These[^1] und Quelle[^lee2019].", "", "[^1]: Anmerkung eins.", "[^lee2019]: Lee, K. (2019). Wheat."},
		[]string{"# Zwei", "", "Zweite These[^1] und wieder[^lee2019].", "", "[^1]: Anmerkung zwei.", "[^lee2019]: Lee, K. (2019). Wheat."},
	)
	page := RenderFragment(Parse(lines, Options{Within: inSet, ChapterNotes: true}))
	breakAt := strings.Index(page, `<div class="page-break">`)
	one, two := strings.Index(page, "Anmerkung eins."), strings.Index(page, "Anmerkung zwei.")
	if breakAt < 0 || one < 0 || two < 0 || one > breakAt || two < breakAt {
		t.Fatalf("each chapter's notes should close that chapter:\n%s", page)
	}
	if n := strings.Count(page, "Lee, K. (2019)"); n != 1 {
		t.Fatalf("the shared reference is listed %d times:\n%s", n, page)
	}
	if !strings.Contains(page, `<li id="fn-3" value="3">Anmerkung zwei.`) {
		t.Fatalf("the second chapter's list does not keep the running number:\n%s", page)
	}
	if strings.Index(page, "Zweite These") > two {
		t.Fatalf("notes came before their chapter:\n%s", page)
	}
	whole := RenderFragment(Parse(lines, Options{Within: inSet}))
	if strings.Count(whole, `<section class="footnotes">`) != 1 || strings.Index(whole, "Anmerkung eins.") < strings.Index(whole, "Zweite These") {
		t.Fatalf("by default all notes stay at the end:\n%s", whole)
	}
}

func TestUJPDFPagesAreNumberedButNotTheTitlePage(t *testing.T) {
	light := theme.NewRegistry().GetOrDefault("rainbow-light")
	doc := Parse([]string{"# Kapitel", "", "Text."}, Options{TitlePage: true, Title: "Arbeit"})
	pdf := RenderHTML(doc, Look{Theme: light, PrintFriendly: true, Neutral: true, Paper: paperA4, PageNumbers: true})
	for _, want := range []string{"counter(page)", "@page:first{@bottom-center{content:none}}"} {
		if !strings.Contains(pdf, want) {
			t.Errorf("the PDF page lacks %q", want)
		}
	}
	plain := Parse([]string{"# Kapitel", "", "Text."}, Options{})
	if got := RenderHTML(plain, Look{Theme: light, PrintFriendly: true, Neutral: true, Paper: paperA4, PageNumbers: true}); strings.Contains(got, "@page:first") {
		t.Error("a page without a title page leaves its first page unnumbered")
	}
	if got := RenderHTML(plain, Look{Theme: light, PrintFriendly: true, Paper: paperA4}); strings.Contains(got, "counter(page)") {
		t.Error("an HTML export carries page numbers that would double the browser's own")
	}
}

func TestUJNoteKindsThatStartLeftOut(t *testing.T) {
	tables := map[string]bool{
		"# Messwerte\n\n| a | b |\n|---|---|\n| 1 | 2 |\n": true,
		"| x |\n|---|\n": true,
		"# Kapitel\n\n| a |\n|---|\n\nProse after.\n": false,
		"# Leer\n": false,
	}
	for text, want := range tables {
		if got := tableOnly(strings.Split(text, "\n")); got != want {
			t.Errorf("tableOnly %v for %q", got, text)
		}
	}
	drafts := map[string]bool{
		"---\ndraft: true\n---\n# A\n":      true,
		"---\nstatus: Entwurf\n---\n# A\n":  true,
		"---\nstatus: borrador\n---\n# A\n": true,
		"---\nstatus: final\n---\n# A\n":    false,
		"---\ndraft: false\n---\n# A\n":     false,
		"# Draft ideas\n\ndraft: true\n":    false,
	}
	for text, want := range drafts {
		if got := drafted(text); got != want {
			t.Errorf("drafted %v for %q", got, text)
		}
	}
}
