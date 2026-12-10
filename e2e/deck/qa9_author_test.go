package deck

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/rig"
)

const qa9Talk = "# Talk\n\n---\n\n## Two\n\n- a\n- b\n\n---\n\n## Three\n"

func qa9Start(t testing.TB, l launch, source string) *rig.Term {
	t.Helper()
	if l.cols == 0 {
		l.cols, l.rows = 120, 36
	}
	l.config = autosaveOff
	l.files = map[string]string{qa8AuthorFile: source}
	tm := start(t, l)
	tm.WaitFor("Slide 1/")
	return tm
}

func qa9Selected(tm *rig.Term, n int) *rig.Screen {
	return tm.WaitFor(strconv.Itoa(n) + " selected")
}

func qa9Differs(a, b *rig.Screen, top int) bool {
	cols, rows := a.Size()
	for y := top; y < rows; y++ {
		for x := 0; x < cols; x++ {
			if a.Cell(x, y) != b.Cell(x, y) {
				return true
			}
		}
	}
	return false
}

func TestQA9GalleryPreviewsOnTheStageThenInsertsAndTabFillsTheFields(t *testing.T) {
	t.Parallel()
	tm := qa9Start(t, launch{}, qa9Talk)
	goToLine(tm, 7)
	clickMenu(t, tm, "Insert")
	tm.WaitFor("Slide Element…")
	tm.ClickText("Slide Element…")
	tm.WaitFor("flag stripes along the top and bottom")
	band := tm.WaitFor("2 / 3")
	if band.Contains("## Two") {
		t.Fatalf("the gallery did not open the stage preview:\n%s", band.Text())
	}
	tm.Type("gradient bac")
	tm.WaitForFunc("the gradient on the stage", func(s *rig.Screen) bool {
		return s.Contains("a soft gradient") && !s.Contains("flag stripes along") && qa9Differs(band, s, 24)
	})
	tm.SnapshotPNG("gradient")
	tm.Press("esc")
	s := tm.WaitFor("## Two")
	if s.Contains("2 / 3") || !s.Contains("Ln 7, Col 1") {
		t.Fatalf("Esc did not return to Write with the cursor where it was:\n%s", s.Text())
	}
	runPalette(tm, "slide element", "Insert: Slide Element…")
	tm.WaitFor("2 / 3")
	tm.Type("quote")
	tm.WaitFor("a large quote with its attribution")
	s = tm.WaitFor("Simplicity is prerequisite for reliability.")
	if s.Contains("> Simplicity") || !s.Contains("2 / 3") {
		t.Fatalf("the quote is not previewed on the stage:\n%s", s.Text())
	}
	tm.SnapshotPNG("quote-preview")
	tm.Press("enter")
	tm.WaitFor("> Simplicity is prerequisite for reliability.")
	tm.WaitFor("Tab moves to the next field")
	qa9Selected(tm, len("Simplicity is prerequisite for reliability."))
	tm.Type("Be brief")
	tm.Press("tab")
	qa9Selected(tm, len("Edsger W. Dijkstra"))
	tm.Type("Ada")
	tm.Press("tab")
	tm.WaitFor("— Ada")
	tm.WaitFor("Ln 13, Col 6")
	want := "# Talk\n\n---\n<!-- layout: quote -->\n\n## Two\n\n- a\n- b\n\n> Be brief\n\n— Ada\n\n---\n\n## Three\n"
	if got := qa8ReadAuthor(t, tm); got != want {
		t.Fatalf("saved %q", got)
	}
	quit(t, tm)
}

func TestQA9TabWalksANewSlideAndStopsAfterEscOrAnEditElsewhere(t *testing.T) {
	t.Parallel()
	tm := qa9Start(t, launch{}, qa9Talk)
	goToLine(tm, 5)
	clickMenu(t, tm, "Insert")
	tm.WaitFor("Slide from Layout…")
	tm.ClickText("Slide from Layout…")
	tm.WaitFor("a heading over two columns")
	tm.Type("two col")
	tm.Press("enter")
	tm.WaitFor("<!-- layout: split -->")
	qa9Selected(tm, len("Two sides"))
	tm.Type("Pros")
	tm.Press("tab")
	qa9Selected(tm, len("One point"))
	tm.Type("Fast")
	tm.Press("tab")
	qa9Selected(tm, len("Another point"))
	tm.Press("shift+tab")
	qa9Selected(tm, len("Fast"))
	tm.Press("tab", "tab")
	qa9Selected(tm, len("A counterpoint"))
	tm.Type("Slow")
	tm.WaitFor("- Slow")
	tm.Press("esc")
	tm.Press("down")
	tm.WaitFor("Ln 21, Col 7")
	tm.Press("tab")
	s := tm.WaitForFunc("Tab indents the list item after Esc", func(s *rig.Screen) bool {
		return strings.Contains(s.Text(), "  - And another")
	})
	if s.Contains(" selected") {
		t.Fatalf("Tab still jumped to a field after Esc:\n%s", s.Text())
	}
	got := qa8ReadAuthor(t, tm)
	for _, want := range []string{"## Two\n\n- a\n- b\n\n---\n\n<!-- layout: split -->\n## Pros\n\n- Fast\n- Another point\n\n<!-- column -->\n\n", "- Slow\n  - And another\n\n---\n\n## Three\n"} {
		if !strings.Contains(got, want) {
			t.Fatalf("saved %q, want it to contain %q", got, want)
		}
	}
	quit(t, tm)
}

func TestQA9DeckStyleWritesAndRewritesTheFrontMatter(t *testing.T) {
	t.Parallel()
	tm := qa9Start(t, launch{}, qa9Talk)
	goToLine(tm, 5)
	runPalette(tm, "deck style", "Format: Deck Style…")
	tm.WaitFor("rainbow gradient with flag stripes")
	tm.WaitFor("2 / 3")
	tm.Type("pride")
	tm.Press("enter")
	tm.WaitFor("Deck style: Pride")
	s := tm.WaitFor("theme: rainbow")
	if !s.Contains("## Two") || s.Contains("2 / 3") {
		t.Fatalf("accepting a style should return to Write:\n%s", s.Text())
	}
	want := "---\ndeck:\n  theme: rainbow\n  bg: gradient\n  band: frame\n  transition: wipe\n---\n" + qa9Talk
	if got := qa8ReadAuthor(t, tm); got != want {
		t.Fatalf("saved %q, want %q", got, want)
	}
	runPalette(tm, "deck style", "Format: Deck Style…")
	s = tm.WaitFor("hacker green on black")
	if _, y := find(t, s, "rainbow gradient with flag stripes"); !strings.Contains(s.Line(y), "rainbow") {
		t.Fatalf("Pride is not marked as the deck's style:\n%s", s.Text())
	}
	tm.Type("zerocool")
	tm.Press("enter")
	tm.WaitFor("Deck style: Zerocool")
	want = "---\ndeck:\n  transition: hack\n  style: zerocool\n---\n" + qa9Talk
	if got := qa8ReadAuthor(t, tm); got != want {
		t.Fatalf("saved %q, want %q", got, want)
	}
	tm.Press("ctrl+z")
	tm.WaitFor("theme: rainbow")
	quitDiscarding(t, tm, qa8AuthorFile)
}

func TestQA9TransitionPickerReplaysEachHighlightAndTakesTypedTiming(t *testing.T) {
	t.Parallel()
	source := "# Talk\n\n---\n<!-- _band: frame -->\n<!-- _bg: gradient -->\n\n## Two\n\n- a\n- b\n"
	tm := qa9Start(t, launch{motion: true}, source)
	goToLine(tm, 9)
	runPalette(tm, "slide transition", "Format: Slide Transition…")
	tm.WaitFor("cross-fades through the background")
	settled := tm.WaitStable(300 * time.Millisecond)
	tm.Press("down")
	tm.WaitForFunc("the next transition replays on the stage", func(s *rig.Screen) bool { return qa9Differs(settled, s, 24) })
	tm.WaitStable(300 * time.Millisecond)
	tm.Type("dissolve 900ms ease-in")
	s := tm.WaitFor("dissolve 900ms ease-in")
	if _, y := find(t, s, "dissolves cell by cell"); !strings.Contains(s.Line(y), "dissolve 900ms ease-in") || !strings.Contains(s.Line(y), "900ms ease-in │") {
		t.Fatalf("the typed timing is not on the item:\n%s", s.Text())
	}
	tm.Press("enter")
	tm.WaitFor("Slide 2 transition: dissolve 900ms ease-in")
	if got := qa8ReadAuthor(t, tm); got != strings.Replace(source, "<!-- _band: frame -->", "<!-- _transition: dissolve 900ms ease-in -->\n<!-- _band: frame -->", 1) {
		t.Fatalf("saved %q", got)
	}
	runPalette(tm, "slide transition", "Format: Slide Transition…")
	tm.WaitFor("cross-fades through the background")
	tm.Type("zoom 12parsecs")
	tm.WaitFor(`"12parsecs" is not a duration or easing`)
	tm.Press("esc")
	tm.WaitFor("- a")
	quit(t, tm)
}

func TestQA9HoverExplainsADirectiveWithASketch(t *testing.T) {
	t.Parallel()
	tm := qa9Start(t, launch{}, "# Talk\n\n---\n<!-- _band: side -->\n<!-- transition: glitch 600ms -->\n\n## Two\n\n---\n\n## Three\n")
	s := tm.WaitFor("<!-- _band: side -->")
	x, y := find(t, s, "_band: side")
	gx, gy := find(t, s, "transition: glitch")
	tm.MouseMove(x+3, y)
	s = tm.WaitFor("The _ makes it apply to this slide only.")
	if !s.Contains("┌──────────────┐") || !s.Contains("▌▌▌▌") {
		t.Fatalf("the band sketch is missing:\n%s", s.Text())
	}
	tm.SnapshotPNG("hover-band")
	tm.MouseMove(gx+2, gy)
	s = tm.WaitFor("glitch: a burst of digital noise")
	if !s.Contains("Timing: 600ms linear") || !s.Contains("Sticky: this slide and every slide after it") {
		t.Fatalf("the transition hover is incomplete:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestQA9RightClickSlideMenuSetsBandAndTransitionAndMarksThem(t *testing.T) {
	t.Parallel()
	tm := qa9Start(t, launch{}, qa9Talk)
	s := tm.WaitFor("- b")
	x, y := find(t, s, "- b")
	tm.RightClick(x+1, y)
	tm.WaitFor("Insert Slide Element…")
	tm.ClickText("Band")
	tm.WaitFor("Corner Sash")
	tm.ClickText("Side Panel")
	tm.WaitFor("<!-- _band: side -->")
	s = tm.WaitFor("Slide 2 band: side")
	x, y = find(t, s, "- b")
	tm.RightClick(x+1, y)
	tm.WaitFor("Insert Slide Element…")
	tm.ClickText("Band")
	s = tm.WaitFor("Corner Sash")
	if _, by := find(t, s, "Side Panel"); !strings.Contains(s.Line(by), "• Side Panel") {
		t.Fatalf("the slide's band is not marked:\n%s", s.Text())
	}
	tm.ClickText("Transition")
	tm.WaitFor("Preview Transitions…")
	tm.ClickText("Hack")
	tm.WaitFor("<!-- _transition: hack -->")
	want := "# Talk\n\n---\n<!-- _transition: hack -->\n<!-- _band: side -->\n\n## Two\n\n- a\n- b\n\n---\n\n## Three\n"
	if got := qa8ReadAuthor(t, tm); got != want {
		t.Fatalf("saved %q", got)
	}
	quit(t, tm)
}

func TestQA9ColonsOfferSlideElementsAndTransitionTimingsComplete(t *testing.T) {
	t.Parallel()
	tm := qa9Start(t, launch{}, "# Talk\n\n---\n\n## Intro\n\n---\n\n## Two\n\n")
	tm.Press("ctrl+end")
	tm.Type(":::")
	tm.WaitFor("flag stripes along the top and bottom")
	tm.Type("check")
	tm.Press("enter")
	tm.WaitFor("- [x] Done")
	qa9Selected(tm, len("Done"))
	tm.Type("Plan")
	tm.Press("tab")
	tm.Type("Build")
	tm.Press("tab", "tab")
	tm.Press("enter", "enter")
	tm.WaitFor("Ln 14, Col 1")
	tm.Type("<!-- _transition: fade ")
	s := tm.WaitFor("how long it takes")
	if !s.Contains("800ms") || !s.Contains("ease-in-out") || s.Contains("cross-fades") {
		t.Fatalf("durations and easings are not offered after a transition name:\n%s", s.Text())
	}
	tm.Type("800")
	tm.Press("enter")
	qa8AuthorLine(tm, "<!-- _transition: fade 800ms -->")
	want := "# Talk\n\n---\n\n## Intro\n\n---\n\n## Two\n\n- [x] Plan\n- [ ] Build\n- [ ] Next\n<!-- _transition: fade 800ms -->\n"
	if got := qa8ReadAuthor(t, tm); got != want {
		t.Fatalf("saved %q, want %q", got, want)
	}
	quit(t, tm)
}
