package deck

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

type extent struct{ left, right, top, bottom int }

func slideExtent(t testing.TB, s *rig.Screen) (extent, int, int) {
	t.Helper()
	cols, rows := s.Size()
	stage := rows - 2
	e := extent{left: cols, right: -1, top: stage, bottom: -1}
	for y := 0; y < stage; y++ {
		for x := 0; x < cols; x++ {
			c := s.Cell(x, y)
			if strings.TrimSpace(c.Content) == "" && c.Bg == s.Cell(0, 0).Bg {
				continue
			}
			e.left, e.right = min(e.left, x), max(e.right, x)
			e.top, e.bottom = min(e.top, y), max(e.bottom, y)
		}
	}
	if e.right < 0 {
		t.Fatalf("the slide is empty:\n%s", s.Text())
	}
	return e, cols, stage
}

func expectComposed(t testing.TB, s *rig.Screen, context string) {
	t.Helper()
	e, cols, stage := slideExtent(t, s)
	leftGap, rightGap := e.left, cols-1-e.right
	topGap, bottomGap := e.top, stage-1-e.bottom
	if d := leftGap - rightGap; d < -1 || d > 1 {
		t.Fatalf("%s: side margins %d and %d are not balanced:\n%s", context, leftGap, rightGap, s.Text())
	}
	if topGap < 1 || topGap > bottomGap || bottomGap > 2*topGap+2 {
		t.Fatalf("%s: top margin %d and bottom margin %d, want the content slightly above the middle:\n%s", context, topGap, bottomGap, s.Text())
	}
	if s.Contains("more") {
		t.Fatalf("%s: a slide that fits must not scroll:\n%s", context, s.Text())
	}
}

const composedSource = "# Budget\n\nNotes about the plan.\n\n| Month | Income | Costs | Net |\n|-------|-------:|------:|-----|\n| Jan   |   1200 |   800 | =B2-C2 |\n| Feb   |   1350 |   790 | =B3-C3 |\n\n```pixels\nsize: 8x8\npalette:\n  .: transparent\n  r: #E40303\n---\nr......r\n.r....r.\n..r..r..\n...rr...\n...rr...\n..r..r..\n.r....r.\nr......r\n```\n\n---\n\n## Short\n\nJust one line.\n\n---\n<!-- layout: code -->\n## Code\n\n```go\nfunc main() {}\n```\n\n---\n\n# Only A Title\n"

func TestQASlidesAreComposedAtEverySize(t *testing.T) {
	t.Parallel()
	for _, size := range []struct{ cols, rows int }{{120, 36}, {80, 24}, {200, 60}} {
		t.Run(fmt.Sprintf("%dx%d", size.cols, size.rows), func(t *testing.T) {
			t.Parallel()
			tm := start(t, launch{cols: size.cols, rows: size.rows, files: map[string]string{"composed.md": composedSource}})
			tm.WaitFor("# Budget")
			s := present(tm, 4)
			tm.SnapshotPNG("drawing")
			expectComposed(t, s, "table and drawing")
			if !hasBlockGlyphs(s.Region(0, 0, size.cols, slideTop(t, s)+4)) || s.Contains("B U D G E T") || s.Contains("# Budget") {
				t.Fatalf("the title lost its block font to the drawing:\n%s", s.Text())
			}
			if !s.Contains("400") || !s.Contains("560") {
				t.Fatalf("the table was squeezed out:\n%s", s.Text())
			}
			red := rig.RGB(0xE4, 0x03, 0x03)
			if !screenHas(s, func(c rig.Cell) bool { return c.Fg == red || c.Bg == red }) {
				t.Fatalf("the drawing is missing:\n%s", s.Text())
			}
			for i, context := range []string{"short slide", "code slide", "title only"} {
				tm.Press("right")
				s = tm.WaitFor(fmt.Sprintf("%d / 4", i+2))
				tm.SnapshotPNG(context)
				expectComposed(t, s, context)
			}
			if !hasBlockGlyphs(s) {
				t.Fatalf("a title that fits must use the block font:\n%s", s.Text())
			}
			tm.Press("esc")
			tm.WaitFor("Slide 4/4")
			quit(t, tm)
		})
	}
}

func slideTop(t testing.TB, s *rig.Screen) int {
	t.Helper()
	e, _, _ := slideExtent(t, s)
	return e.top
}

func TestQAHeaderOnlyProblemsStillDrawThePixels(t *testing.T) {
	t.Parallel()
	source := "## Art\n\n```pixels\nsize: 4x2\npalette: nonsense\npalette:\n  r: #E40303\n---\nrrrr\nrrrr\n```\n"
	tm := start(t, launch{files: map[string]string{"art.md": source}})
	tm.WaitFor("## Art")
	present(tm, 1)
	red := rig.RGB(0xE4, 0x03, 0x03)
	s := tm.WaitForFunc("the drawing in red", func(s *rig.Screen) bool {
		return screenHas(s, func(c rig.Cell) bool { return c.Fg == red || c.Bg == red })
	})
	if s.Contains("palette") || s.Contains("rrrr") {
		t.Fatalf("the drawing fell back to its source:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("## Art")
	quit(t, tm)
}

func TestQAWideTableSaysWhichColumnsAreHidden(t *testing.T) {
	t.Parallel()
	source := "## Wide\n\n| Name | Description | Another | Fourth | Fifth | Sixth | Seventh |\n|---|---|---|---|---|---|---|\n| aaaaaaaa | bbbbbbbb | cccccccc | dddddddd | eeeeeeee | ffffffff | gggggggg |\n"
	tm := start(t, launch{cols: 40, rows: 16, files: map[string]string{"wide.md": source}})
	tm.WaitFor("## Wide")
	tm.Press("f5")
	s := tm.WaitFor(" more: ")
	if !s.Contains("Name") || strings.Contains(s.Line(mustRow(t, s, "Name")), "Seventh") {
		t.Fatalf("expected the leading columns and a note about the rest:\n%s", s.Text())
	}
	shown := strings.Count(s.Line(mustRow(t, s, "Name")), "│") - 1
	headers := []string{"Name", "Description", "Another", "Fourth", "Fifth", "Sixth", "Seventh"}
	if !s.Contains(fmt.Sprintf("+%d more: %s,", 7-shown, headers[shown])) {
		t.Fatalf("%d columns are drawn, the note disagrees:\n%s", shown, s.Text())
	}
	tm.Resize(120, 30)
	s = tm.WaitGone(" more: ")
	if !s.Contains("Seventh") {
		t.Fatalf("every column fits now:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("## Wide")
	quit(t, tm)
}

func mustRow(t testing.TB, s *rig.Screen, text string) int {
	t.Helper()
	_, y := find(t, s, text)
	return y
}

func TestQAOverviewDoubleClickOpensThatSlideAndStaysThere(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	present(tm, 7)
	tm.Type("o")
	s := tm.WaitFor("1 of 7")
	x, y := find(t, s, "2 Why plain text")
	tm.DoubleClick(x+3, y-3)
	tm.WaitFor("2 / 7")
	tm.WaitGone("Overview")
	s = tm.WaitStable(150_000_000)
	if !s.Contains("2 / 7") || s.Contains("Works over SSH") {
		t.Fatalf("the second click of a double-click advanced the deck:\n%s", s.Text())
	}
	tm.Click(40, 10)
	tm.WaitFor("Works over SSH")
	tm.Press("esc")
	tm.WaitFor("Slide 2/7")
	quit(t, tm)
}

func TestQABlankScreenSwallowsTheWheel(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{})
	present(tm, 7)
	tm.Press("end")
	tm.WaitFor("7 / 7")
	tm.Type("b")
	tm.WaitGone("7 / 7")
	tm.Wheel(40, 10, -1)
	s := tm.WaitFor("Questions?")
	if !s.Contains("7 / 7") {
		t.Fatalf("the wheel moved the deck behind the blank screen:\n%s", s.Text())
	}
	tm.Type(".")
	tm.WaitGone("7 / 7")
	tm.Wheel(40, 10, 1)
	tm.WaitFor("7 / 7")
	tm.Wheel(40, 10, -1)
	tm.WaitFor("6 / 7")
	tm.Press("esc")
	tm.WaitFor("Slide 6/7")
	quit(t, tm)
}

func TestQAPresentKeepsItsSlideWhenSlidesAppearBeforeIt(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	path := filepath.Join(tm.Dir(), opsName)
	reload := func(content string) {
		harness.WriteFile(t, path, content)
		tm.Blur()
		tm.Focus()
	}
	present(tm, 3)
	tm.Press("right")
	s := tm.WaitFor("2 / 3")
	if !s.Contains("beta") {
		t.Fatalf("slide 2:\n%s", s.Text())
	}
	reload("# Zero\n\nnew opener\n\n---\n\n" + opsSource)
	s = tm.WaitFor("3 / 4")
	if !s.Contains("beta") || s.Contains("alpha") {
		t.Fatalf("the presenter should still show the slide it was on, now third:\n%s", s.Text())
	}
	reload("# Zero\n\nnew opener\n\n---\n\n" + strings.Replace(opsSource, "beta", "beta, edited", 1) + "\n---\n\n## Four\n")
	s = tm.WaitFor("3 / 5")
	if !s.Contains("beta, edited") {
		t.Fatalf("an edit to the current slide plus a slide after it:\n%s", s.Text())
	}
	reload(strings.Replace(opsSource, "beta", "beta, edited", 1))
	s = tm.WaitFor("2 / 3")
	if !s.Contains("beta, edited") {
		t.Fatalf("removing the opener again:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 2/3")
	quit(t, tm)
}

func TestQAPresenterTimerPausesResetsAndNotesScroll(t *testing.T) {
	t.Parallel()
	var notes strings.Builder
	notes.WriteString("# Talk\n\nhello\n\n???\n**Bold** point with `code`\n- a bullet\n")
	for i := 1; i <= 60; i++ {
		fmt.Fprintf(&notes, "nl-%02d\n", i)
	}
	notes.WriteString("\n---\n\n## Two\n")
	tm := start(t, launch{files: map[string]string{"notes.md": notes.String()}})
	tm.WaitFor("# Talk")
	present(tm, 2)
	tm.Type("n")
	s := tm.WaitFor("Elapsed 00:")
	if !s.Contains("Bold point with code") || s.Contains("**") || !s.Contains("• a bullet") {
		t.Fatalf("notes should read as text, not as markup:\n%s", s.Text())
	}
	if !s.Contains("nl-01") || s.Contains("nl-60") || !s.Contains("more") {
		t.Fatalf("long notes should start at the top and say there is more:\n%s", s.Text())
	}
	for i := 0; i < 5; i++ {
		tm.Press("down")
	}
	s = tm.WaitGone("nl-01")
	if !s.Contains("nl-04") || !s.Contains("1 / 2") {
		t.Fatalf("down scrolls the notes of a slide that fits:\n%s", s.Text())
	}
	x, y := find(t, s, "nl-04")
	tm.Wheel(x, y, -1)
	tm.Wheel(x, y, -1)
	tm.Wheel(x, y, -1)
	tm.Wheel(x, y, -1)
	tm.Wheel(x, y, -1)
	tm.Wheel(x, y, -1)
	s = tm.WaitFor("Bold point")
	if !s.Contains("1 / 2") {
		t.Fatalf("the wheel over the notes must scroll them, not change slide:\n%s", s.Text())
	}

	tm.Type("p")
	s = tm.WaitFor("Timer paused at")
	px, py := find(t, s, "Paused 00:")
	frozen := strings.TrimSpace(s.Line(py)[strings.Index(s.Line(py), "Paused"):])
	_ = px
	s = tm.WaitGone("Timer paused at", 6e9)
	if !s.Contains(frozen) {
		t.Fatalf("the paused timer moved on from %q:\n%s", frozen, s.Text())
	}
	tm.Type("r")
	tm.WaitFor("Paused 00:00:00")
	tm.Type("p")
	tm.WaitFor("Timer running")
	tm.WaitForFunc("the timer to run again", func(s *rig.Screen) bool {
		return s.Contains("Elapsed 00:") && !s.Contains("Elapsed 00:00:00")
	}, 8e9)
	tm.Type("?")
	s = tm.WaitFor("pause / reset the timer")
	for _, want := range []string{"this help", "blank the screen, any key returns", "next theme while presenting", "click to jump along the deck", "scroll, then next / previous"} {
		if !s.Contains(want) {
			t.Fatalf("help lacks %q:\n%s", want, s.Text())
		}
	}
	tm.Press("esc")
	tm.WaitGone("Deck help")
	tm.Press("esc")
	tm.WaitFor("# Talk")
	quit(t, tm)
}
