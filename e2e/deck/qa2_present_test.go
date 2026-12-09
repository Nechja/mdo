package deck

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func longDeck(items int) string {
	var b strings.Builder
	b.WriteString("# Intro\n\nfirst\n\n---\n\n# Heading One\n\n")
	for i := 1; i <= items; i++ {
		fmt.Fprintf(&b, "- item %02d with a line of text that runs right across the slide so that it reaches the scroll hint column at the right edge of the stage\n", i)
	}
	b.WriteString("\n---\n\n## Last\n\nend\n")
	return b.String()
}

func hintRowIsClear(t testing.TB, s *rig.Screen, hint, context string) {
	t.Helper()
	x, y, ok := s.Find(hint)
	if !ok {
		t.Fatalf("%s: no %q hint:\n%s", context, hint, s.Text())
	}
	if rest := strings.TrimSpace(s.Line(y)[:strings.Index(s.Line(y), hint)]); rest != "" || x < 0 {
		t.Fatalf("%s: the %q hint shares row %d with slide text %q:\n%s", context, hint, y, rest, s.Text())
	}
}

func TestQA2TallSlideShowsItsTitleWholeAndKeepsHintsOffTheText(t *testing.T) {
	t.Parallel()
	for _, size := range []struct{ cols, rows int }{{120, 36}, {80, 24}, {60, 16}} {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{cols: size.cols, rows: size.rows, files: map[string]string{"tall.md": longDeck(40)}})
			tm.WaitFor("# Intro")
			present(tm, 3)
			tm.Press("right")
			s := tm.WaitFor("2 / 3")
			s = tm.WaitFor("▼ more")
			_, titleRow := find(t, s, "H E A D I N G   O N E")
			if titleRow < 1 || strings.TrimSpace(s.Line(0)) != "" {
				t.Fatalf("the title of a tall slide must start below a clear top row, found it on row %d:\n%s", titleRow, s.Text())
			}
			hintRowIsClear(t, s, "▼ more", "top of the slide")
			if s.Contains("▲ more") {
				t.Fatalf("nothing is above the top of the slide:\n%s", s.Text())
			}
			tm.Press("down")
			s = tm.WaitFor("▲ more")
			hintRowIsClear(t, s, "▲ more", "scrolled one row")
			hintRowIsClear(t, s, "▼ more", "scrolled one row")
			for i := 0; i < 200; i++ {
				tm.Press("down")
			}
			s = tm.WaitGone("▼ more")
			if !s.Contains("item 40") || !s.Contains("2 / 3") {
				t.Fatalf("the bottom of the slide must show the last item:\n%s", s.Text())
			}
			hintRowIsClear(t, s, "▲ more", "scrolled to the bottom")
			tm.Press("left")
			tm.WaitFor("1 / 3")
			tm.Press("right")
			s = tm.WaitFor("2 / 3")
			s = tm.WaitFor("▼ more")
			if !s.Contains("H E A D I N G   O N E") || s.Contains("▲ more") {
				t.Fatalf("coming back to a tall slide starts at its top:\n%s", s.Text())
			}
			tm.Press("esc")
			tm.WaitFor("Slide 2/3")
			quit(t, tm)
		})
	}
}

func TestQA2ResizeStormDuringTransitionsSettlesOnAWholeSlide(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 100, rows: 30, motion: true, files: map[string]string{"tall.md": longDeck(40)}})
	tm.WaitFor("# Intro")
	present(tm, 3)
	sizes := [][2]int{{60, 16}, {140, 40}, {40, 10}, {90, 28}, {120, 36}, {41, 11}, {120, 36}}
	for i, size := range sizes {
		if i%2 == 0 {
			tm.Press("right")
		} else {
			tm.Press("left", "right")
		}
		tm.Resize(size[0], size[1])
	}
	tm.Press("home")
	s := tm.WaitFor("1 / 3")
	tm.Press("right")
	s = tm.WaitFor("2 / 3")
	s = tm.WaitForFunc("the tall slide drawn whole after the storm", func(s *rig.Screen) bool {
		return s.Contains("H E A D I N G   O N E") && s.Contains("▼ more") && !s.Contains("first")
	})
	if strings.TrimSpace(s.Line(0)) != "" {
		t.Fatalf("after the storm the top row must be clear:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 2/3")
	if crash := tm.CrashTrace(); crash != "" {
		t.Fatalf("crashed:\n%s", crash)
	}
	quit(t, tm)
}

func inkRows(s *rig.Screen, red rig.Color) (top, bottom, left, right int) {
	cols, rows := s.Size()
	top, bottom, left, right = rows, -1, cols, -1
	for y := 0; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if c := s.Cell(x, y); c.Fg == red || c.Bg == red {
				top, bottom = min(top, y), max(bottom, y)
				left, right = min(left, x), max(right, x)
			}
		}
	}
	return
}

func TestQA2MostlyTransparentDrawingIsCroppedForLayoutButKeepsItsScale(t *testing.T) {
	t.Parallel()
	sprite := func(size int) string {
		var b strings.Builder
		fmt.Fprintf(&b, "```pixels\nsize: %dx%d\npalette:\n  .: transparent\n  r: #E40303\n---\n", size, size)
		for y := 0; y < size; y++ {
			row := strings.Repeat(".", size)
			if y < 4 {
				row = "rrrr" + row[4:]
			}
			b.WriteString(row + "\n")
		}
		b.WriteString("```\n")
		return b.String()
	}
	source := "## Sprite\n\n" + sprite(32) + "\n---\n\n## Tight\n\n" + sprite(4)
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"art.md": source}})
	tm.WaitFor("## Sprite")
	s := present(tm, 2)
	red := rig.RGB(0xE4, 0x03, 0x03)
	s = tm.WaitForFunc("the sprite", func(s *rig.Screen) bool { _, b, _, _ := inkRows(s, red); return b >= 0 })
	expectComposed(t, s, "a 4x4 sprite in the corner of a 32x32 canvas")
	top, bottom, left, right := inkRows(s, red)
	tm.Press("right")
	tight := tm.WaitFor("2 / 2")
	tight = tm.WaitForFunc("the tight sprite", func(s *rig.Screen) bool { _, b, _, _ := inkRows(s, red); return b >= 0 })
	tTop, tBottom, tLeft, tRight := inkRows(tight, red)
	if bottom-top >= tBottom-tTop || right-left >= tRight-tLeft {
		t.Fatalf("the sprite in a big canvas must keep the canvas scale (%dx%d cells), not be blown up like a 4x4 canvas (%dx%d cells)", right-left+1, bottom-top+1, tRight-tLeft+1, tBottom-tTop+1)
	}
	tm.Press("esc")
	tm.WaitFor("Slide 2/2")
	quit(t, tm)
}

func TestQA2ClickingTheMoreHintsScrollsInsteadOfChangingSlide(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 80, rows: 24, files: map[string]string{"tall.md": longDeck(40)}})
	tm.WaitFor("# Intro")
	present(tm, 3)
	tm.Press("right")
	tm.WaitFor("2 / 3")
	s := tm.WaitFor("▼ more")
	x, y := find(t, s, "▼ more")
	tm.Click(x+5, y)
	s = tm.WaitFor("▲ more")
	if !s.Contains("2 / 3") || s.Contains("H E A D I N G") {
		t.Fatalf("clicking the down hint scrolls the slide by a page:\n%s", s.Text())
	}
	tm.Click(x, y)
	tm.WaitForFunc("a second page", func(s *rig.Screen) bool { return s.Contains("item 1") && !s.Contains("item 08") })
	x, y = find(t, tm.Screen(), "▲ more")
	tm.Click(x, y)
	tm.Click(x, y)
	s = tm.WaitGone("▲ more")
	if !s.Contains("H E A D I N G   O N E") || !s.Contains("2 / 3") {
		t.Fatalf("clicking the up hint scrolls back to the top:\n%s", s.Text())
	}
	tm.Click(10, 10)
	tm.WaitFor("3 / 3")
	tm.Press("esc")
	tm.WaitFor("Slide 3/3")
	quit(t, tm)
}

func TestQA2RevealingAStepOnATallSlideScrollsItIntoView(t *testing.T) {
	t.Parallel()
	var b strings.Builder
	b.WriteString("## Steps\n\n")
	for i := 1; i <= 30; i++ {
		fmt.Fprintf(&b, "- point %02d\n", i)
	}
	b.WriteString("\n<!-- pause -->\n\n- revealed A\n\n<!-- pause -->\n\n- revealed B\n\n---\n\n## After\n")
	tm := start(t, launch{cols: 80, rows: 24, files: map[string]string{"steps.md": b.String()}})
	tm.WaitFor("## Steps")
	s := present(tm, 2)
	s = tm.WaitFor("▼ more")
	if s.Contains("revealed") {
		t.Fatalf("the first step hides the later points:\n%s", s.Text())
	}
	tm.Press("space")
	s = tm.WaitFor("revealed A")
	if s.Contains("revealed B") || s.Contains("▼ more") || !s.Contains("1 / 2") {
		t.Fatalf("the revealed point scrolls into view and nothing hidden is offered below it:\n%s", s.Text())
	}
	tm.Press("down")
	tm.ExpectNoText("revealed B")
	tm.Wheel(40, 10, 1)
	s = tm.WaitFor("revealed B")
	if !s.Contains("1 / 2") {
		t.Fatalf("the wheel past the shown points reveals the next step on the same slide:\n%s", s.Text())
	}
	tm.Press("backspace")
	s = tm.WaitGone("revealed B")
	if !s.Contains("revealed A") || s.Contains("▼ more") {
		t.Fatalf("stepping back keeps the view on the shown points:\n%s", s.Text())
	}
	tm.Press("up")
	tm.WaitFor("point 11")
	tm.Press("esc")
	tm.WaitFor("Slide 1/2")
	quit(t, tm)
}

func TestQA2NotesMoreHintHasItsOwnRow(t *testing.T) {
	t.Parallel()
	var notes strings.Builder
	notes.WriteString("# Talk\n\nhello\n\n???\n")
	for i := 1; i <= 40; i++ {
		fmt.Fprintf(&notes, "note line %02d is a long sentence that keeps going until it fills the whole width of the notes pane\n", i)
	}
	for _, size := range []struct{ cols, rows int }{{120, 36}, {80, 24}} {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{cols: size.cols, rows: size.rows, files: map[string]string{"notes.md": notes.String()}})
			tm.WaitFor("# Talk")
			present(tm, 1)
			tm.Type("n")
			s := tm.WaitFor("Elapsed 00:")
			x, y := find(t, s, "▼ more")
			left := strings.Index(s.Line(y), "▼ more")
			segment := s.Line(y)[:left]
			if border := strings.LastIndex(segment, "│"); border >= 0 {
				segment = segment[border+len("│"):]
			}
			if strings.TrimSpace(segment) != "" {
				t.Fatalf("the notes hint at (%d,%d) covers a line of notes:\n%s", x, y, s.Text())
			}
			tm.Press("esc")
			tm.WaitFor("# Talk")
			quit(t, tm)
		})
	}
}
