package deck

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

func sameColor(c rig.Color, want theme.Color) bool {
	r, g, b := want.RGB8()
	d := func(x, y uint8) bool { return int(x)-int(y) <= 3 && int(y)-int(x) <= 3 }
	return !c.Default && d(c.R, r) && d(c.G, g) && d(c.B, b)
}

func hexColor(t testing.TB, h string) theme.Color {
	t.Helper()
	c, err := theme.Hex(h)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func rigTheme(c rig.Color) theme.Color { return theme.RGB(c.R, c.G, c.B) }

func slideCorner(s *rig.Screen) rig.Cell {
	_, rows := s.Size()
	return s.Cell(0, rows/2)
}

func showSlide(tm *rig.Term, n, total int) *rig.Screen {
	tm.Type(fmt.Sprint(n))
	tm.Press("enter")
	return tm.WaitFor(fmt.Sprintf("%d / %d", n, total))
}

func TestQA8StickyBackgroundCarriesForwardSpotColoursOneSlideAndEditsReachLaterSlides(t *testing.T) {
	t.Parallel()
	src := "# Start\n\n---\n\n<!-- bg: #204060 -->\n## Blue from here\n\n---\n\n<!-- _bg: #602040 -->\n## Only this one is plum\n\n---\n\n## Still blue\n"
	tm := start(t, launch{cols: 100, rows: 30, files: map[string]string{"bg.md": src}})
	tm.WaitFor("# Start")
	s := present(tm, 4)
	paper := themeNamed("rainbow-dark").Style(theme.EditorBG).BG
	if c := slideCorner(s); !sameColor(c.Bg, paper) {
		t.Fatalf("slide 1 has no background directive but is painted %+v", c.Bg)
	}
	blue, plum := hexColor(t, "#204060"), hexColor(t, "#602040")
	for _, c := range []struct {
		n     int
		title string
		want  theme.Color
	}{{2, "BLUE", blue}, {3, "ONLY", plum}, {4, "STILL", blue}} {
		s = showSlide(tm, c.n, 4)
		_, rows := s.Size()
		for _, cell := range []rig.Cell{s.Cell(0, 0), s.Cell(99, rows/2), s.Cell(50, rows-2)} {
			if !sameColor(cell.Bg, c.want) {
				t.Fatalf("slide %d is not painted %s everywhere, got %+v:\n%s", c.n, c.want.Hex(), cell.Bg, s.Text())
			}
		}
	}
	tm.Press("esc")
	tm.WaitFor("Slide 4/4")
	goToLine(tm, lineNumber(t, src, "<!-- bg: #204060 -->"))
	tm.Press("shift+end")
	tm.Type("<!-- bg: #406020 -->")
	tm.WaitFor("<!-- bg: #406020 -->")
	present(tm, 4)
	s = showSlide(tm, 4, 4)
	if c := slideCorner(s); !sameColor(c.Bg, hexColor(t, "#406020")) {
		t.Fatalf("editing the sticky background on slide 2 did not reach slide 4: %+v", c.Bg)
	}
	tm.Press("esc")
	tm.WaitFor("Slide 4/4")
	quit(t, tm)
}

func wordsReadable(t testing.TB, s *rig.Screen, words ...string) {
	t.Helper()
	for _, w := range words {
		x, y := find(t, s, w)
		for i := range len(w) {
			c := s.Cell(x+i, y)
			if strings.TrimSpace(c.Content) == "" {
				continue
			}
			if ratio := theme.Contrast(rigTheme(c.Fg), rigTheme(c.Bg)); ratio < 4.4 {
				t.Fatalf("%q is hard to read: %.2f:1 (fg %+v on bg %+v)\n%s", w, ratio, c.Fg, c.Bg, s.Text())
			}
		}
	}
}

func TestQA8InvertedAndColouredSlidesKeepEveryWordReadableInDarkAndLightThemes(t *testing.T) {
	t.Parallel()
	src := "# Start\n\n---\n\n<!-- _class: invert -->\n## Inverted\n\n- plain words here\n- **bold words** and `code`\n- a [link text](https://example.com)\n\n---\n\n<!-- _bg: stripe-3 -->\n## Yellow\n\n- plain words here\n- *italic words* stay readable\n\n---\n\n<!-- _bg: gradient -->\n## Gradient\n\n1. plain words here\n2. numbered too\n"
	for _, name := range []string{"rainbow-dark", "rainbow-light", "cyberpunk-tokyo-light"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{cols: 100, rows: 30, theme: name, files: map[string]string{"c.md": src}})
			tm.WaitFor("# Start")
			present(tm, 4)
			th := themeNamed(name)
			s := showSlide(tm, 2, 4)
			if c := slideCorner(s); !sameColor(c.Bg, th.On(theme.Text, theme.EditorBG).FG) {
				t.Fatalf("an inverted slide is not painted in the theme's ink: %+v", c.Bg)
			}
			wordsReadable(t, s, "plain words here", "bold words", "link text")
			s = showSlide(tm, 3, 4)
			wordsReadable(t, s, "plain words here", "italic words")
			s = showSlide(tm, 4, 4)
			wordsReadable(t, s, "plain words here", "numbered too")
			tm.Press("esc")
			tm.WaitFor("Slide 4/4")
			quit(t, tm)
		})
	}
}

func TestQA8BandsTakeTheirOwnSpaceAndUseTheThemeStripes(t *testing.T) {
	t.Parallel()
	src := "# Start\n\n---\n\n<!-- _band: left -->\n## Left\n\n" + strings.Repeat("A long line of words that would love to run all the way to the left edge. ", 3) + "\n\n---\n\n<!-- _band: top -->\n## Top\n\nwords\n"
	tm := start(t, launch{cols: 60, rows: 24, files: map[string]string{"b.md": src}})
	tm.WaitFor("# Start")
	present(tm, 3)
	stripes := themeNamed("rainbow-dark").Stripes()
	s := showSlide(tm, 2, 3)
	_, rows := s.Size()
	for y := 0; y < rows-3; y++ {
		for x, stripe := range stripes {
			if c := s.Cell(x, y); !sameColor(c.Bg, stripe) {
				t.Fatalf("left band column %d row %d is %+v, want stripe %s:\n%s", x, y, c.Bg, stripe.Hex(), s.Text())
			}
		}
		line := []rune(s.Line(y))
		for x := 0; x < len(stripes)+1 && x < len(line); x++ {
			if line[x] != ' ' {
				t.Fatalf("text runs into the left band on row %d: %q", y, s.Line(y))
			}
		}
	}
	find(t, s, "A long line")
	s = showSlide(tm, 3, 3)
	top := s.Cell(30, 0)
	if top.Content != "▀" || !sameColor(top.Fg, stripes[0]) || !sameColor(top.Bg, stripes[1]) {
		t.Fatalf("the top band does not start with the first two stripes: %+v", top)
	}
	if _, y := find(t, s, "words"); y <= (len(stripes)+1)/2 {
		t.Fatalf("text sits inside the top band at row %d", y)
	}
	tm.Press("esc")
	tm.WaitFor("Slide 3/3")
	quit(t, tm)
}

func TestQA8CodeLineHighlightsStepThroughTheirGroups(t *testing.T) {
	t.Parallel()
	src := "## Code\n\n```go {1|3-4}\npackage main\n\nfunc alpha() {\n\tbeta()\n}\n```\n\n---\n\n## After\n"
	tm := start(t, launch{cols: 100, rows: 30, files: map[string]string{"code.md": src}})
	tm.WaitFor("## Code")
	s := present(tm, 2)
	bright := func(s *rig.Screen, word string) float64 {
		c := cellAt(t, s, word)
		return theme.Contrast(rigTheme(c.Fg), rigTheme(c.Bg))
	}
	if !(bright(s, "package") > bright(s, "alpha")+1) {
		t.Fatalf("step 1 should light line 1 and dim the rest: package %.2f alpha %.2f", bright(s, "package"), bright(s, "alpha"))
	}
	tm.Press("right")
	s = tm.WaitForFunc("line 3 lit", func(s *rig.Screen) bool { return bright(s, "alpha") > bright(s, "package")+1 })
	if bright(s, "beta") < bright(s, "package")+1 {
		t.Fatalf("line 4 is part of the second group but is dimmed")
	}
	if !strings.Contains(s.Text(), "1 / 2") {
		t.Fatalf("the highlight step left the slide:\n%s", s.Text())
	}
	tm.Press("right")
	tm.WaitFor("2 / 2")
	tm.Press("left")
	s = tm.WaitFor("1 / 2")
	if bright(s, "alpha") < bright(s, "package")+1 {
		t.Fatalf("going back did not return to the last highlight group")
	}
	tm.Press("esc")
	tm.WaitFor("Slide 1/2")
	quit(t, tm)
}

func TestQA8BuildItemsRevealsListItemsOneAtATime(t *testing.T) {
	t.Parallel()
	src := "---\ndeck:\n  build: items\n---\n## Reasons\n\n- first reason\n- second reason\n  - nested detail\n- third reason\n\n---\n\n<!-- _build: none -->\n## All at once\n\n- one\n- two\n"
	tm := start(t, launch{cols: 100, rows: 30, files: map[string]string{"b.md": src}})
	tm.WaitFor("## Reasons")
	s := present(tm, 2)
	if strings.Contains(s.Text(), "first reason") {
		t.Fatalf("items should start hidden:\n%s", s.Text())
	}
	for _, want := range []string{"first reason", "nested detail", "third reason"} {
		tm.Press("right")
		s = tm.WaitFor(want)
		if want == "first reason" && strings.Contains(s.Text(), "second reason") {
			t.Fatalf("two items appeared in one step:\n%s", s.Text())
		}
	}
	if !strings.Contains(s.Text(), "1 / 2") {
		t.Fatalf("the builds should stay on slide 1:\n%s", s.Text())
	}
	tm.Press("right")
	s = tm.WaitFor("2 / 2")
	if !strings.Contains(s.Text(), "one") || !strings.Contains(s.Text(), "two") {
		t.Fatalf("_build: none should show every item at once:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 2/2")
	quit(t, tm)
}

func TestQA8PushTransitionMovesTheSlideAndReducedMotionCutsStraightThrough(t *testing.T) {
	t.Parallel()
	src := "---\ndeck:\n  transition: push\n---\n## Leaving slide\n\nold words\n\n---\n\n## Arriving slide\n\nnew words\n"
	for _, motion := range []bool{true, false} {
		tm := start(t, launch{cols: 100, rows: 30, motion: motion, files: map[string]string{"p.md": src}})
		tm.WaitFor("## Leaving")
		s := present(tm, 2)
		x0, _ := find(t, s, "old words")
		tm.Press("right")
		if motion {
			tm.WaitForFunc("the new slide pushing in from the right", func(s *rig.Screen) bool {
				x, _, ok := s.Find("new words")
				return ok && x > x0+10
			})
			tm.WaitForFunc("the new slide settled", func(s *rig.Screen) bool {
				x, _, ok := s.Find("new words")
				_, _, old := s.Find("old words")
				return ok && x <= x0+10 && !old
			})
		} else {
			first := tm.WaitFor("2 / 2")
			if _, _, ok := first.Find("old words"); ok {
				t.Fatalf("reduced motion still drew the old slide after the switch:\n%s", first.Text())
			}
		}
		tm.WaitFor("new words")
		tm.Press("esc")
		tm.WaitFor("Slide 2/2")
		quit(t, tm)
	}
}

func TestQA8ThreeColumnsShareTheirRowsAndHeaderFooterFollowDirectives(t *testing.T) {
	t.Parallel()
	src := "---\ndeck:\n  header: Quarterly review\n  footer: Team deck\n---\n<!-- layout: columns-3 -->\n## Columns\n\nalpha column\n<!-- column -->\nbeta column\n<!-- column -->\ngamma column\n\n---\n\n<!-- _paginate: false -->\n<!-- _footer: Appendix -->\n## Quiet\n\nno number here\n"
	tm := start(t, launch{cols: 120, rows: 32, files: map[string]string{"c.md": src}})
	tm.WaitFor("## Columns")
	s := present(tm, 2)
	xa, ya := find(t, s, "alpha column")
	xb, yb := find(t, s, "beta column")
	xc, yc := find(t, s, "gamma column")
	if ya != yb || yb != yc || !(xa < xb && xb < xc) {
		t.Fatalf("three columns are not side by side: (%d,%d) (%d,%d) (%d,%d)\n%s", xa, ya, xb, yb, xc, yc, s.Text())
	}
	if _, y := find(t, s, "Quarterly review"); y != 0 {
		t.Fatalf("the header is not on the top row")
	}
	find(t, s, "Team deck")
	tm.Press("right")
	s = tm.WaitFor("Appendix")
	if strings.Contains(s.Text(), "2 / 2") || strings.Contains(s.Text(), "Team deck") {
		t.Fatalf("_paginate: false and _footer did not apply:\n%s", s.Text())
	}
	tm.Press("left")
	tm.WaitFor("1 / 2")
	tm.Press("esc")
	tm.WaitFor("Slide 1/2")
	quit(t, tm)
}
