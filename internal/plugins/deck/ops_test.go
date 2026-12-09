package deck

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/markdown"
)

func applyEdit(lines []string, e lineEdit) []string {
	out := append([]string{}, lines[:e.First]...)
	out = append(out, e.Lines...)
	return append(out, lines[e.Last+1:]...)
}

func outline(lines []string) []markdown.Slide { return markdown.Slides(markdown.Lines(lines)) }

func titles(lines []string) []string {
	var out []string
	for _, s := range outline(lines) {
		out = append(out, s.Title)
	}
	return out
}

func split(source string) []string { return strings.Split(source, "\n") }

const threeSlides = "---\ntitle: t\n---\n# A\n\nalpha\n\n---\n\n## B\n\nbeta text\n\n---\n\n## C\n\ngamma"

func TestNewSlideGoesAfterTheCurrentOne(t *testing.T) {
	lines := split(threeSlides)
	e := newSlideEdit(lines, outline(lines), 1)
	got := applyEdit(lines, e)
	if want := []string{"A", "B", newSlideTitle, "C"}; !slices.Equal(titles(got), want) {
		t.Fatalf("titles = %v\n%s", titles(got), strings.Join(got, "\n"))
	}
	if got[e.Cursor] != "## "+newSlideTitle || got[e.Cursor][e.SelectFrom:e.SelectTo] != newSlideTitle {
		t.Fatalf("cursor line %d = %q", e.Cursor, got[e.Cursor])
	}
	last := applyEdit(lines, newSlideEdit(lines, outline(lines), 2))
	if want := []string{"A", "B", "C", newSlideTitle}; !slices.Equal(titles(last), want) {
		t.Fatalf("after the last slide: %v", titles(last))
	}
}

func TestNewSlideInEmptyAndUnseparatedDocuments(t *testing.T) {
	for _, source := range []string{"", "\n\n", "# Solo\n\ntext", "---\ntitle: x\n---", "text\n---"} {
		lines := split(source)
		before := outline(lines)
		got := applyEdit(lines, newSlideEdit(lines, before, len(before)-1))
		after := outline(got)
		if len(after) != len(before)+1 || after[len(after)-1].Title != newSlideTitle {
			t.Fatalf("%q became %d slides %v:\n%s", source, len(after), titles(got), strings.Join(got, "\n"))
		}
		if len(before) > 0 && before[0].Title != after[0].Title {
			t.Fatalf("%q: the existing slide changed from %q to %q", source, before[0].Title, after[0].Title)
		}
	}
}

func TestDuplicateSlideCopiesTheBody(t *testing.T) {
	lines := split(threeSlides)
	e := duplicateSlideEdit(lines, outline(lines), 0)
	got := applyEdit(lines, e)
	if want := []string{"A", "A", "B", "C"}; !slices.Equal(titles(got), want) {
		t.Fatalf("titles = %v", titles(got))
	}
	if got[e.Cursor] != "# A" || got[0] != "---" || strings.Count(strings.Join(got, "\n"), "title: t") != 1 {
		t.Fatalf("duplicate copied the front matter or misplaced the cursor:\n%s", strings.Join(got, "\n"))
	}
	if strings.Count(strings.Join(got, "\n"), "alpha") != 2 {
		t.Fatalf("body was not copied:\n%s", strings.Join(got, "\n"))
	}
}

func TestDeleteSlideKeepsNeighboursAndFrontMatter(t *testing.T) {
	lines := split(threeSlides)
	for k, want := range [][]string{{"B", "C"}, {"A", "C"}, {"A", "B"}} {
		e, ok := deleteSlideEdit(lines, outline(lines), k)
		if !ok {
			t.Fatalf("delete %d refused", k)
		}
		got := applyEdit(lines, e)
		if !slices.Equal(titles(got), want) || got[0] != "---" || got[1] != "title: t" {
			t.Fatalf("delete %d: %v\n%s", k, titles(got), strings.Join(got, "\n"))
		}
		if e.Cursor < 0 || e.Cursor >= len(got) {
			t.Fatalf("delete %d: cursor %d outside %d lines", k, e.Cursor, len(got))
		}
	}
	solo := split("# Solo\n\ntext")
	e, ok := deleteSlideEdit(solo, outline(solo), 0)
	if !ok || strings.TrimSpace(strings.Join(applyEdit(solo, e), "")) != "" {
		t.Fatalf("deleting the only slide should clear it")
	}
	if _, ok := deleteSlideEdit([]string{""}, outline([]string{""}), 0); ok {
		t.Fatalf("deleting an empty only slide should be refused")
	}
}

func TestMoveSlideSwapsAndRoundTrips(t *testing.T) {
	lines := split(threeSlides)
	e, ok := moveSlideEdit(lines, outline(lines), 1, -1)
	if !ok {
		t.Fatal("move up refused")
	}
	moved := applyEdit(lines, e)
	if want := []string{"B", "A", "C"}; !slices.Equal(titles(moved), want) {
		t.Fatalf("titles = %v\n%s", titles(moved), strings.Join(moved, "\n"))
	}
	if moved[e.Cursor] != "## B" || moved[0] != "---" {
		t.Fatalf("cursor line %q", moved[e.Cursor])
	}
	back, ok := moveSlideEdit(moved, outline(moved), 0, 1)
	if !ok {
		t.Fatal("move down refused")
	}
	restored := applyEdit(moved, back)
	if !slices.Equal(titles(restored), []string{"A", "B", "C"}) || restored[back.Cursor] != "## B" {
		t.Fatalf("round trip: %v, cursor %q", titles(restored), restored[back.Cursor])
	}
	if _, ok := moveSlideEdit(lines, outline(lines), 0, -1); ok {
		t.Fatal("the first slide cannot move up")
	}
	if _, ok := moveSlideEdit(lines, outline(lines), 2, 1); ok {
		t.Fatal("the last slide cannot move down")
	}
}

func TestMoveSlideNeverCreatesSetextHeadings(t *testing.T) {
	lines := split("plain paragraph\n\n---\n# Heading\n---\n\ntail")
	before := outline(lines)
	if len(before) != 3 {
		t.Fatalf("fixture has %d slides", len(before))
	}
	e, ok := moveSlideEdit(lines, before, 0, 1)
	if !ok {
		t.Fatal("move refused")
	}
	got := applyEdit(lines, e)
	after := outline(got)
	if len(after) != 3 || after[0].Title != "Heading" || after[1].Title != "" || !strings.Contains(strings.Join(got, "\n"), "plain paragraph\n\n---") {
		t.Fatalf("moved deck has %d slides %v:\n%s", len(after), titles(got), strings.Join(got, "\n"))
	}
	empties := split("# A\n\n---\n\n---\n\n# C")
	e, ok = moveSlideEdit(empties, outline(empties), 1, 1)
	if !ok {
		t.Fatal("moving an empty slide refused")
	}
	if got := titles(applyEdit(empties, e)); !slices.Equal(got, []string{"A", "C", ""}) {
		t.Fatalf("empty slide move: %v", got)
	}
}

func TestOverviewGridRevealAndHitTesting(t *testing.T) {
	g := layoutOverview(120, 36, 300)
	if g.columns < 2 || g.thumbW < 20 {
		t.Fatalf("grid = %+v", g)
	}
	top := g.reveal(299, 0)
	if top%g.rowHeight() != 0 || top > g.maxTop() {
		t.Fatalf("reveal scrolled to %d (row height %d, max %d)", top, g.rowHeight(), g.maxTop())
	}
	r := g.cell(299, top)
	if r.Y < g.originY || r.Bottom() > g.originY+g.visibleHeight {
		t.Fatalf("revealed cell %+v is not fully visible in %d rows", r, g.visibleHeight)
	}
	if index, ok := g.at(r.X+1, r.Y+1, top); !ok || index != 299 {
		t.Fatalf("hit test found %d %v", index, ok)
	}
	if _, ok := g.at(r.X+1, 0, top); ok {
		t.Fatal("the header row is not a thumbnail")
	}
	if g.reveal(0, top) != 0 {
		t.Fatal("revealing the first slide should scroll to the top")
	}
	tiny := layoutOverview(60, 16, 7)
	if tiny.columns != 2 || tiny.cellH > tiny.visibleHeight {
		t.Fatalf("tiny grid = %+v", tiny)
	}
}

func TestExportPathGoesToTheExportsFolder(t *testing.T) {
	for in, want := range map[string]string{"/v/talk.md": "/v/exports/talk.html", "/v/a.b/notes": "/v/exports/a.b/notes.html", "/v/x.markdown": "/v/exports/x.html", "/elsewhere/y.md": "/elsewhere/y.html"} {
		if got := exportPath("/v", "exports", in, ".html"); got != want {
			t.Fatalf("exportPath(%q) = %q, want %q", in, got, want)
		}
	}
}
