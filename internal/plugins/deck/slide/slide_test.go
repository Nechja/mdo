package slide

import (
	"strings"
	"testing"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

func deckOf(source string) *Deck { return Parse(strings.Split(source, "\n")) }

func testOptions(width, height int) Options {
	return Options{Width: width, Height: height, Theme: theme.NewRegistry().GetOrDefault("rainbow-dark"), Icons: icons.New(icons.KindUnicode)}
}

func render(t *testing.T, source string, index, width, height int) (*Slide, *Page) {
	t.Helper()
	d := deckOf(source)
	if index >= len(d.Slides) {
		t.Fatalf("deck has %d slides, wanted slide %d", len(d.Slides), index)
	}
	o := testOptions(width, height)
	o.Meta = d.Meta
	return d.Slides[index], Render(d.Slides[index], o)
}

func TestFontGlyphsAreRectangular(t *testing.T) {
	for name, font := range map[string]*bigFont{"large": largeFont, "small": smallFont} {
		for r := rune('A'); r <= 'Z'; r++ {
			if _, ok := font.glyph(r); !ok {
				t.Errorf("%s font has no %c", name, r)
			}
		}
		for r := rune('0'); r <= '9'; r++ {
			if _, ok := font.glyph(r); !ok {
				t.Errorf("%s font has no %c", name, r)
			}
		}
		for r, rows := range font.glyphs {
			if len(rows) != font.height {
				t.Errorf("%s font %c has %d rows, want %d", name, r, len(rows), font.height)
			}
			for _, row := range rows {
				if len(row) != len(rows[0]) || strings.Trim(row, "#.") != "" {
					t.Errorf("%s font %c has a ragged or malformed row %q", name, r, row)
				}
			}
		}
	}
}

func TestFrontMatterAndDirectives(t *testing.T) {
	d := deckOf(`---
title: Doc title
author: Top Author
deck:
  theme: "trans-dark"
  align: center
  footer: Footer text
  date: 2026
  paginate: false
other:
  theme: ignored
---
# One

Text

<!-- notes: first note -->
<!-- notes: second
line -->

---
<!-- layout: split -->
## Two
<!-- align: right -->
Para

Notes: rest of the slide
is notes

---

## Three

body

???

question notes`)
	m := d.Meta
	if m.Theme != "trans-dark" || m.Align != AlignCenter || m.Footer != "Footer text" || m.Author != "Top Author" || m.Date != "2026" || m.Paginate || m.Title != "Doc title" {
		t.Fatalf("meta = %+v", m)
	}
	if len(d.Slides) != 3 {
		t.Fatalf("slides = %d", len(d.Slides))
	}
	one, two, three := d.Slides[0], d.Slides[1], d.Slides[2]
	if one.Layout != LayoutTitle || one.Notes != "first note\nsecond\nline" {
		t.Fatalf("slide 1 layout=%d notes=%q", one.Layout, one.Notes)
	}
	if two.Layout != LayoutSplit || two.Notes != "rest of the slide\nis notes" || len(two.Blocks) != 2 {
		t.Fatalf("slide 2 layout=%d notes=%q blocks=%d", two.Layout, two.Notes, len(two.Blocks))
	}
	if two.Blocks[0].Align != AlignCenter || two.Blocks[1].Align != AlignRight {
		t.Fatalf("slide 2 aligns = %d %d", two.Blocks[0].Align, two.Blocks[1].Align)
	}
	if three.Notes != "question notes" || len(three.Blocks) != 2 || three.Title != "Three" {
		t.Fatalf("slide 3 notes=%q blocks=%d title=%q", three.Notes, len(three.Blocks), three.Title)
	}
}

func TestSeparatorsInsideFencesAndExplicitLayoutOnFirstSlide(t *testing.T) {
	d := deckOf("<!-- layout: default -->\n# Only\n\n```\n---\n```\n\ntext\n\n---\n\n")
	if len(d.Slides) != 2 {
		t.Fatalf("slides = %d", len(d.Slides))
	}
	if d.Slides[0].Layout != LayoutAuto {
		t.Fatalf("explicit default layout was replaced by %d", d.Slides[0].Layout)
	}
	code := d.Slides[0].Blocks[1]
	if code.Kind != BlockCode || len(code.Code) != 1 || plainRuns(code.Code[0]) != "---" {
		t.Fatalf("fenced --- parsed as %+v", code)
	}
	if !d.Slides[1].Empty() || d.Slides[1].Steps != 1 {
		t.Fatalf("trailing slide is not empty: %+v", d.Slides[1])
	}
}

func TestPausesBecomeBuildSteps(t *testing.T) {
	s, page := render(t, "<!-- pause -->\n## T\n\n- a\n<!-- pause -->\n- b\n\n<!-- pause -->\n\nlast\n\n<!-- pause -->\n", 0, 60, 20)
	if s.Steps != 3 {
		t.Fatalf("steps = %d, want 3 (leading and trailing pauses add none)", s.Steps)
	}
	for step, want := range [][2]bool{{false, false}, {true, false}, {true, true}} {
		text := page.Text(step)
		if !strings.Contains(text, "• a") || strings.Contains(text, "• b") != want[0] || strings.Contains(text, "last") != want[1] {
			t.Fatalf("step %d shows:\n%s", step, text)
		}
	}
	full, hidden := strings.Split(page.Text(2), "\n"), strings.Split(page.Text(0), "\n")
	if len(full) != len(hidden) {
		t.Fatalf("hidden steps change the layout height: %d vs %d", len(hidden), len(full))
	}
}

func TestInlineMarkupIsRenderedWithoutMarkers(t *testing.T) {
	_, page := render(t, "Some **bold** *it* ~~gone~~ `code` [link](http://x.y) [[Target|alias]] [[Plain]] a\\*b &amp; ![pic](p.png)[^1]\n\n[^1]: note **text**", 0, 110, 20)
	text := page.Text(0)
	if !strings.Contains(text, "Some bold it gone code link alias Plain a*b & ▣ pic¹") {
		t.Fatalf("inline text:\n%s", text)
	}
	if !strings.Contains(text, "¹ note text") {
		t.Fatalf("footnote definition is not rendered:\n%s", text)
	}
	for _, marker := range []string{"**", "~~", "`", "](", "[[", "http://x.y", "\\"} {
		if strings.Contains(text, marker) {
			t.Fatalf("marker %q leaked into:\n%s", marker, text)
		}
	}
	styleOf := func(word string) draw.Style {
		for y, row := range page.Rows {
			line := strings.Split(page.Text(0), "\n")[y]
			if i := strings.Index(line, word); i >= 0 {
				return row.Cells[len([]rune(line[:i]))].Style
			}
		}
		t.Fatalf("%q not rendered", word)
		return draw.Style{}
	}
	if styleOf("bold").Attr&draw.Bold == 0 || styleOf("it ").Attr&draw.Italic == 0 || styleOf("gone").Attr&draw.Strike == 0 {
		t.Fatalf("emphasis attributes are missing")
	}
	th := theme.NewRegistry().GetOrDefault("rainbow-dark")
	if got, want := styleOf("link").FG, draw.FromTheme(th.Style(theme.MDLinkText)).FG; got != want {
		t.Fatalf("link colour %v, want %v", got, want)
	}
}

func TestLinkURLIsKeptForExport(t *testing.T) {
	runs := inlineText("see [the **docs**](https://example.com/a) now")
	var urls []string
	for _, r := range runs {
		if r.Flags.Has(markdown.FlagLink) {
			urls = append(urls, r.URL)
		}
	}
	if len(urls) == 0 {
		t.Fatalf("no link runs in %+v", runs)
	}
	for _, u := range urls {
		if u != "https://example.com/a" {
			t.Fatalf("link run lost its url: %+v", runs)
		}
	}
}

func TestWrappingRespectsCellWidths(t *testing.T) {
	source := "日本語のテキストも折り返されます。絵文字🎉と全角文字の幅を正しく数えます。 A long english sentence follows here with unbreakable_identifier_that_is_far_longer_than_the_line."
	for _, width := range []int{12, 21, 40} {
		lines := wrapGlyphs(textGlyphs(source, draw.Style{}), width)
		var joined strings.Builder
		for _, line := range lines {
			if w := glyphsWidth(line); w > width {
				t.Fatalf("width %d: line is %d cells wide", width, w)
			}
			if len(line) > 0 && (line[0].space || line[len(line)-1].space) {
				t.Fatalf("width %d: line keeps edge spaces", width)
			}
			for _, g := range line {
				joined.WriteString(g.text)
			}
		}
		if got, want := strings.ReplaceAll(joined.String(), " ", ""), strings.ReplaceAll(source, " ", ""); got != want {
			t.Fatalf("width %d lost text:\n%s\nwant\n%s", width, got, want)
		}
	}
	lines := wrapGlyphs(textGlyphs("alpha beta gamma", draw.Style{}), 11)
	if len(lines) != 2 || glyphsWidth(lines[0]) != 10 {
		t.Fatalf("words were split instead of wrapped: %d lines", len(lines))
	}
}

func TestListsNestAndMarkTasks(t *testing.T) {
	_, page := render(t, "- top\n  - nested\n    - deep\n  continued here\n1. first\n10. tenth\n- [ ] open\n- [x] done", 0, 60, 8)
	want := []string{"• top", "   ◦ nested", "      ▪ deep continued here", "1. first", "10. tenth", "☐ open", "✓ done"}
	got := strings.Split(page.Text(0), "\n")
	if len(got) != len(want) {
		t.Fatalf("list rows:\n%s", page.Text(0))
	}
	for i := range want {
		if strings.TrimSpace(got[i]) != strings.TrimSpace(want[i]) || leadingWidth(got[i])-leadingWidth(got[0]) != leadingWidth(want[i]) {
			t.Fatalf("row %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTableShowsComputedValuesAndAlignment(t *testing.T) {
	_, page := render(t, "| Item | Qty | Note |\n|:-----|----:|:----:|\n| Tea | 2 | a |\n| Cake | =B2*5 | bb |\n| Sum | =SUM(B2:B3) | **c** |", 0, 80, 20)
	got := strings.Split(page.Text(0), "\n")
	want := []string{
		"┌──────┬─────┬──────┐",
		"│ Item │ Qty │ Note │",
		"├──────┼─────┼──────┤",
		"│ Tea  │   2 │  a   │",
		"│ Cake │  10 │  bb  │",
		"│ Sum  │  12 │  c   │",
		"└──────┴─────┴──────┘",
	}
	if len(got) != len(want) {
		t.Fatalf("table:\n%s", page.Text(0))
	}
	for i := range want {
		if strings.TrimSpace(got[i]) != want[i] {
			t.Fatalf("row %d = %q, want %q", i, strings.TrimSpace(got[i]), want[i])
		}
	}
}

func TestWideTableDropsColumnsInsteadOfOverflowing(t *testing.T) {
	_, page := render(t, "| Alpha column | Beta column | Gamma column | Delta column |\n|---|---|---|---|\n| one long value | two long value | three long value | four long value |", 0, 30, 12)
	for _, line := range strings.Split(page.Text(0), "\n") {
		if draw.TextWidth(line) > 30 {
			t.Fatalf("table row is wider than the slide: %q", line)
		}
	}
	if !strings.Contains(page.Text(0), "┌") || !strings.Contains(page.Text(0), "┘") {
		t.Fatalf("table lost its frame:\n%s", page.Text(0))
	}
}

func hasHalfBlocks(text string) bool { return strings.ContainsAny(text, "▀▄█") }

func TestBigTitleFallsBackCleanly(t *testing.T) {
	source := "# Hello World\n\n## Sub"
	_, wide := render(t, source, 0, 120, 36)
	if !hasHalfBlocks(wide.Text(0)) || strings.Contains(wide.Text(0), "Hello") {
		t.Fatalf("wide title is not drawn in the block font:\n%s", wide.Text(0))
	}
	_, narrow := render(t, source, 0, 60, 10)
	if strings.Contains(narrow.Text(0), "█") || !strings.Contains(narrow.Text(0), "H E L L O   W O R L D") {
		t.Fatalf("narrow title did not fall back to spaced caps:\n%s", narrow.Text(0))
	}
	_, tiny := render(t, source, 0, 16, 36)
	if !strings.Contains(tiny.Text(0), "Hello World") {
		t.Fatalf("tiny title did not fall back to plain text:\n%s", tiny.Text(0))
	}
	d := deckOf(source)
	ascii := testOptions(120, 36)
	ascii.Icons = icons.New(icons.KindASCII)
	if text := Render(d.Slides[0], ascii).Text(0); hasHalfBlocks(text) || !strings.Contains(text, "H E L L O   W O R L D") {
		t.Fatalf("ascii icons still use block glyphs:\n%s", text)
	}
	_, cjk := render(t, "# 你好 World\n\ntext", 0, 120, 36)
	if !strings.Contains(cjk.Text(0), "你好 World") || strings.Contains(cjk.Text(0), "█") {
		t.Fatalf("non-latin title was not left as text:\n%s", cjk.Text(0))
	}
}

func TestTallSlideShrinksThenScrolls(t *testing.T) {
	var b strings.Builder
	b.WriteString("# Big Title\n\n")
	for i := 0; i < 9; i++ {
		b.WriteString("- point number with some words\n")
	}
	_, roomy := render(t, b.String(), 0, 80, 40)
	if !hasHalfBlocks(roomy.Text(0)) || roomy.MaxScroll() != 0 {
		t.Fatalf("roomy slide: big=%v scroll=%d", hasHalfBlocks(roomy.Text(0)), roomy.MaxScroll())
	}
	_, tight := render(t, b.String(), 0, 80, 12)
	if hasHalfBlocks(tight.Text(0)) || tight.MaxScroll() != 0 || len(tight.Rows) > 12 {
		t.Fatalf("tight slide kept the big title or overflowed: rows=%d scroll=%d\n%s", len(tight.Rows), tight.MaxScroll(), tight.Text(0))
	}
	_, overflow := render(t, b.String(), 0, 80, 6)
	if overflow.MaxScroll() != len(overflow.Rows)-6 || overflow.MaxScroll() <= 0 || overflow.Top != 0 {
		t.Fatalf("overflowing slide: rows=%d scroll=%d top=%d", len(overflow.Rows), overflow.MaxScroll(), overflow.Top)
	}
	first, _ := overflow.Cell(firstInk(overflow, 0), 0, 0, 0)
	last, ok := overflow.Cell(firstInk(overflow, len(overflow.Rows)-1), 5, 0, overflow.MaxScroll())
	if first.Text == "" || !ok || last.Text == "" {
		t.Fatalf("scrolling does not reach the first and last rows")
	}
}

func firstInk(p *Page, row int) int {
	left, _, _ := rowExtent(p.Rows[row].Cells)
	return max(left, 0)
}

func TestThumbnailIsBoundedAndPlain(t *testing.T) {
	d := deckOf("# Title Here\n\n" + strings.Repeat("- line\n", 30))
	o := testOptions(24, 5)
	o.Thumbnail = true
	page := Render(d.Slides[0], o)
	if len(page.Rows) > 5 || page.MaxScroll() != 0 {
		t.Fatalf("thumbnail has %d rows", len(page.Rows))
	}
	if !strings.Contains(page.Text(0), "Title Here") {
		t.Fatalf("thumbnail title:\n%s", page.Text(0))
	}
	for _, row := range page.Rows {
		if len(row.Cells) != 24 {
			t.Fatalf("thumbnail row is %d cells wide", len(row.Cells))
		}
	}
}

func TestEmptySlideAndSingleSlideDocument(t *testing.T) {
	d := deckOf("")
	if len(d.Slides) != 1 || !d.Slides[0].Empty() {
		t.Fatalf("empty document: %d slides", len(d.Slides))
	}
	page := Render(d.Slides[0], testOptions(40, 10))
	if strings.TrimSpace(page.Text(0)) != "Empty slide" {
		t.Fatalf("empty slide renders %q", page.Text(0))
	}
	plain := deckOf("just a paragraph\n\nand another")
	if len(plain.Slides) != 1 || plain.Slides[0].Title != "just a paragraph" || plain.Slides[0].Layout != LayoutAuto {
		t.Fatalf("plain document: %+v", plain.Slides[0])
	}
}

const heart = "```pixels\nsize: 3x2\npalette:\n  .: transparent\n  r: #E40303 red\n---\nr.r\n.r.\n```"

func TestPixelsBlockIsDrawnAsHalfBlocks(t *testing.T) {
	s, page := render(t, heart, 0, 40, 12)
	if len(s.Blocks) != 1 || s.Blocks[0].Kind != BlockPixels {
		t.Fatalf("pixels fence parsed as %+v", s.Blocks)
	}
	text := page.Text(0)
	if strings.Contains(text, "palette") || !hasHalfBlocks(text) {
		t.Fatalf("pixels block is not drawn:\n%s", text)
	}
	red := draw.RGB(0xE4, 0x03, 0x03)
	found := false
	for _, row := range page.Rows {
		for _, cell := range row.Cells {
			found = found || cell.Style.FG == red || cell.Style.BG == red
		}
	}
	if !found {
		t.Fatalf("no cell carries the palette colour")
	}
	broken, _ := render(t, "```pixels\nnot a drawing\n```", 0, 40, 12)
	if broken.Blocks[0].Kind != BlockCode {
		t.Fatalf("an unparsable drawing should fall back to a code block")
	}
}

func TestSplitLayoutPlacesVisualOnTheRight(t *testing.T) {
	_, page := render(t, "<!-- layout: split -->\n## Split\n\n- left one\n- left two\n\n```go\nright()\n```", 0, 100, 30)
	var leftX, rightX int
	for _, line := range strings.Split(page.Text(0), "\n") {
		if i := strings.Index(line, "left one"); i >= 0 {
			leftX = draw.TextWidth(line[:i])
		}
		if i := strings.Index(line, "right()"); i >= 0 {
			rightX = draw.TextWidth(line[:i])
		}
	}
	if leftX == 0 || rightX < leftX+30 {
		t.Fatalf("columns at %d and %d:\n%s", leftX, rightX, page.Text(0))
	}
}

func TestExportHTML(t *testing.T) {
	d := deckOf("---\ndeck:\n  footer: F<o>\n---\n# T&C\n\nBy *me* [x](javascript:alert(1)) [ok](https://a.b/?q=1&r=2)\n\n<!-- notes: secret <b> -->\n\n---\n\n## Two\n\n- a\n<!-- pause -->\n- b\n  - c\n\n```go\nif a < b { return \"x\" }\n```\n\n| A | B |\n|---|--:|\n| 1 | =A2+1 |\n\n" + heart)
	out := ExportHTML(d, theme.NewRegistry().GetOrDefault("rainbow-light"), "fallback")
	for _, want := range []string{
		"<title>T&amp;C</title>", `<section class="slide layout-title" id="slide-1"`, `id="slide-2" data-steps="2"`,
		"<h1 class=\"\">T&amp;C</h1>", "<em>me</em>", `<a href="#">x</a>`, `<a href="https://a.b/?q=1&amp;r=2">ok</a>`,
		`<aside class="notes" hidden>secret &lt;b&gt;</aside>`, `<li class="" data-step="1">b`, `<span class="k">if</span>`, `&lt;</span>`, `<span class="s">&#34;x&#34;</span>`,
		`<td style="text-align:right">2</td>`, `src="data:image/png;base64,iVBOR`, "F&lt;o&gt;", "ArrowRight",
		themeHex(theme.EditorBG, false), themeHex(theme.MDHeading1, true),
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("export lacks %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "<section") != 2 || strings.Count(out, "<ul") != strings.Count(out, "</ul>") || strings.Contains(out, "javascript:alert") {
		t.Fatalf("export structure is wrong:\n%s", out)
	}
}

func themeHex(role theme.Role, foreground bool) string {
	st := theme.NewRegistry().GetOrDefault("rainbow-light").On(role, theme.EditorBG)
	if foreground {
		return st.FG.Hex()
	}
	return st.BG.Hex()
}

const sparseArt = "```pixels\nsize: 8x8\npalette:\n  .: transparent\n  r: #E40303\n---\nr......r\n........\n........\n........\n........\n........\n........\nr......r\n```"

func firstInkRow(p *Page) int {
	for i, row := range p.Rows {
		for _, cell := range row.Cells {
			if cell.Width > 0 && strings.TrimSpace(cell.Text) != "" {
				return i
			}
		}
	}
	return -1
}

func TestDrawingShrinksBeforeTheSlideLosesItsTitleFontOrScrolls(t *testing.T) {
	source := "# Budget\n\nNotes.\n\n| A | B |\n|---|---|\n| 1 | 2 |\n| 3 | 4 |\n| 5 | 6 |\n\n" + sparseArt
	for _, size := range [][2]int{{120, 34}, {80, 22}, {200, 58}} {
		_, page := render(t, source, 0, size[0], size[1])
		if page.MaxScroll() != 0 {
			t.Fatalf("%v: the slide scrolls by %d rows", size, page.MaxScroll())
		}
		if !hasHalfBlocks(strings.Join(strings.Split(page.Text(0), "\n")[:4], "\n")) {
			t.Fatalf("%v: the title is not in the block font:\n%s", size, page.Text(0))
		}
		below := page.Height - page.Top - len(page.Rows)
		if page.Top < 1 || page.Top > below {
			t.Fatalf("%v: %d rows above and %d below, want optical centring", size, page.Top, below)
		}
	}
	_, alone := render(t, sparseArt, 0, 120, 34)
	if got := len(alone.Rows); got < 34/2 {
		t.Fatalf("a drawing alone should still be large, got %d rows", got)
	}
}

func TestDrawingWithOnlyHeaderProblemsIsStillArt(t *testing.T) {
	headerOnly := "```pixels\nsize: 2x1\npalette: r=#E40303\npalette:\n  r: #E40303\n---\nrr\n```"
	if s, _ := render(t, headerOnly, 0, 40, 12); s.Blocks[0].Kind != BlockPixels || s.Title != "Drawing" {
		t.Fatalf("header-only problems should still draw, got %+v titled %q", s.Blocks[0].Kind, s.Title)
	}
	badRows := "```pixels\nsize: 2x1\npalette:\n  r: #E40303\n---\nrZ\n```"
	if s, _ := render(t, badRows, 0, 40, 12); s.Blocks[0].Kind != BlockCode {
		t.Fatalf("unknown pixels must fall back to the source")
	}
}

func TestHiddenTableColumnsAreCountedAndNamed(t *testing.T) {
	source := "| Aaaaaaaa | Bbbbbbbb | Cccccccc | Dddddddd | Notes | Owner |\n|---|---|---|---|---|---|\n| 1 | 2 | 3 | 4 | 5 | 6 |"
	headers := []string{"Aaaaaaaa", "Bbbbbbbb", "Cccccccc", "Dddddddd", "Notes", "Owner"}
	_, narrow := render(t, source, 0, 46, 14)
	text := narrow.Text(0)
	shown := strings.Count(strings.Split(text, "\n")[1], "│") - 1
	want := "+" + string(rune('0'+6-shown)) + " more: " + strings.Join(headers[shown:], ", ")
	if shown >= 6 || shown < 1 || !strings.Contains(text, want) {
		t.Fatalf("%d columns shown, want the note %q:\n%s", shown, want, text)
	}
	_, wide := render(t, source, 0, 120, 14)
	if strings.Contains(wide.Text(0), " more: ") {
		t.Fatalf("nothing is hidden at full width:\n%s", wide.Text(0))
	}
}

func TestDirectiveProblemsAndPlainNotes(t *testing.T) {
	for line, bad := range map[string]bool{
		"<!-- layout: nonsense -->": true, "<!-- align: up -->": true,
		"<!-- layout: split -->": false, "<!-- align: centre -->": false, "<!-- pause -->": false,
		"<!-- any comment: with a colon -->": false, "plain text": false,
	} {
		if got := DirectiveProblem(line) != ""; got != bad {
			t.Errorf("DirectiveProblem(%q) flagged=%v, want %v", line, got, bad)
		}
	}
	for in, want := range map[string]string{
		"**Bold** and `code`":         "Bold and code",
		"- a *bullet*":                "• a bullet",
		"  - nested [link](http://x)": "  • nested link",
		"":                            "",
	} {
		if got := PlainInline(in); got != want {
			t.Errorf("PlainInline(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestExportHTMLListsChangeKindAndKeepTheirNumbers(t *testing.T) {
	d := deckOf("- a\n  - b\n- c\n3. d\n4. e\n")
	out := ExportHTML(d, theme.NewRegistry().GetOrDefault("rainbow-dark"), "x")
	want := "<ul class=\"\">\n<li class=\"\">a<ul class=\"\">\n<li class=\"\">b</li></ul>\n</li>\n<li class=\"\">c</li></ul>\n<ol class=\"\" start=\"3\">\n<li class=\"\">d</li>\n<li class=\"\">e</li></ol>\n"
	if !strings.Contains(out, want) {
		t.Fatalf("list markup:\n%s", out[strings.Index(out, "<ul"):strings.Index(out, "</ol>")+5])
	}
}
