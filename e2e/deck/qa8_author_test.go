package deck

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const qa8AuthorFile = "author.md"

const qa8PopupEdge = "╰─"

func qa8StartAuthor(t testing.TB, source string) *rig.Term {
	t.Helper()
	tm := start(t, launch{cols: 100, rows: 30, config: autosaveOff, files: map[string]string{qa8AuthorFile: source}})
	tm.WaitFor("Slide 1/")
	return tm
}

func qa8AuthorLine(tm *rig.Term, text string) *rig.Screen {
	return tm.WaitForFunc("a line reading "+text, func(s *rig.Screen) bool {
		for _, line := range s.Lines() {
			if strings.HasSuffix(strings.TrimRight(line, " "), text) {
				return true
			}
		}
		return false
	})
}

func qa8ReadAuthor(t testing.TB, tm *rig.Term) string {
	t.Helper()
	save(tm, qa8AuthorFile)
	return harness.ReadFile(t, filepath.Join(tm.Dir(), qa8AuthorFile))
}

func TestQA8AuthorCompletesADirectiveNameThenItsValue(t *testing.T) {
	t.Parallel()
	tm := qa8StartAuthor(t, "# One\n\n---\n\n## Two\n\n---\n\n## Three\n\n")
	tm.Press("ctrl+end")
	tm.Type("<!-- ")
	s := tm.WaitFor("slide layout: title")
	if !s.Contains(qa8PopupEdge) || !s.Contains("left, center or right") {
		t.Fatalf("the directive names are not offered:\n%s", s.Text())
	}
	tm.Type("lay")
	tm.Press("enter")
	s = tm.WaitFor("chapter divider")
	if !s.Contains("<!-- layout:  -->") {
		t.Fatalf("accepting a name inserts it with a colon and closes the comment:\n%s", s.Text())
	}
	tm.Type("gr")
	tm.WaitFor("cards: one per")
	tm.Press("enter")
	qa8AuthorLine(tm, "<!-- layout: grid -->")
	tm.WaitGone(qa8PopupEdge)
	tm.Press("enter")
	tm.Type("<!-- _band: ")
	tm.WaitFor("diagonal")
	tm.Type("diag")
	tm.Press("tab")
	qa8AuthorLine(tm, "<!-- _band: diagonal -->")
	if got := qa8ReadAuthor(t, tm); got != "# One\n\n---\n\n## Two\n\n---\n\n## Three\n\n<!-- layout: grid -->\n<!-- _band: diagonal -->\n" {
		t.Fatalf("saved %q", got)
	}
	tm.Press("ctrl+z")
	qa8AuthorLine(tm, "<!-- _band: diag")
	quitDiscarding(t, tm, qa8AuthorFile)
}

func TestQA8AuthorEscapedDirectiveCompletionStaysClosedWhileTyping(t *testing.T) {
	t.Parallel()
	tm := qa8StartAuthor(t, "# One\n\n---\n\n## Two\n\n---\n\n## Three\n\n")
	tm.Press("ctrl+end")
	tm.Type("<!-- ")
	tm.WaitFor("slide layout: title")
	tm.Press("esc")
	tm.WaitGone(qa8PopupEdge)
	tm.Type("la")
	qa8AuthorLine(tm, "<!-- la")
	s := tm.WaitStable(150 * time.Millisecond)
	if s.Contains(qa8PopupEdge) {
		t.Fatalf("the dismissed popup came back while typing:\n%s", s.Text())
	}
	tm.Type("yout: ")
	tm.WaitFor("chapter divider")
	tm.Press("esc")
	tm.WaitGone(qa8PopupEdge)
	tm.Type("s")
	qa8AuthorLine(tm, "<!-- layout: s")
	s = tm.WaitStable(150 * time.Millisecond)
	if s.Contains(qa8PopupEdge) {
		t.Fatalf("the dismissed value popup came back while typing:\n%s", s.Text())
	}
	quitDiscarding(t, tm, qa8AuthorFile)
}

func TestQA8AuthorInvalidDirectiveIsFixedFromTheContextMenuAndUndone(t *testing.T) {
	t.Parallel()
	source := "# One\n\n---\n\n<!-- layout: splt -->\n## Two\n\nbody\n\n---\n\n## Three\n"
	tm := qa8StartAuthor(t, source)
	s := tm.WaitFor("did you mean split?")
	x, y := find(t, s, "<!-- layout: splt -->")
	th := themeNamed("rainbow-dark")
	if got, want := s.Cell(x+5, y).Fg, rigColor(th.Style(theme.MDFrontMatterKey).FG); got != want {
		t.Fatalf("the directive key is not highlighted: %v, want %v", got, want)
	}
	if got, want := s.Cell(x+13, y).Fg, rigColor(th.Style(theme.MDFrontMatterValue).FG); got != want {
		t.Fatalf("the directive value is not highlighted: %v, want %v", got, want)
	}
	tm.RightClick(x+3, y)
	tm.WaitFor(`Change "splt" to "split"`)
	tm.ClickText(`Change "splt" to "split"`)
	tm.WaitFor("<!-- layout: split -->")
	tm.WaitGone("did you mean split?")
	tm.Press("ctrl+z")
	s = tm.WaitFor("did you mean split?")
	if !s.Contains("<!-- layout: splt -->") {
		t.Fatalf("one undo restores the typo:\n%s", s.Text())
	}
	tm.Press("ctrl+y")
	tm.WaitFor("<!-- layout: split -->")
	goToLine(tm, 5)
	tm.Press("ctrl+z")
	tm.WaitFor("did you mean split?")
	runPalette(tm, "fix slide directive", "Format: Fix Slide Directive")
	tm.WaitFor("<!-- layout: split -->")
	if got := qa8ReadAuthor(t, tm); got != strings.Replace(source, "splt", "split", 1) {
		t.Fatalf("saved %q", got)
	}
	quit(t, tm)
}

func TestQA8AuthorSlideLayoutPickerInsertsThenReplaces(t *testing.T) {
	t.Parallel()
	source := "# One\n\n---\n\n## Two\n\n- a\n- b\n\n---\n\n## Three\n"
	tm := qa8StartAuthor(t, source)
	goToLine(tm, 7)
	runPalette(tm, "slide layout", "Format: Slide Layout…")
	tm.WaitFor("cards: one per")
	tm.Type("grid")
	tm.Press("enter")
	tm.WaitFor("<!-- layout: grid -->")
	tm.WaitFor("Ln 8, Col 1")
	clickMenu(t, tm, "Format")
	tm.WaitFor("Slides")
	tm.ClickText("Slides")
	tm.WaitFor("Slide Layout…")
	tm.ClickText("Slide Layout…")
	tm.WaitFor("cards: one per")
	tm.Type("quote")
	tm.Press("enter")
	s := tm.WaitFor("<!-- layout: quote -->")
	if s.Contains("layout: grid") {
		t.Fatalf("the layout was added twice:\n%s", s.Text())
	}
	want := "# One\n\n---\n<!-- layout: quote -->\n\n## Two\n\n- a\n- b\n\n---\n\n## Three\n"
	if got := qa8ReadAuthor(t, tm); got != want {
		t.Fatalf("saved %q, want %q", got, want)
	}
	runPalette(tm, "slide layout", "Format: Slide Layout…")
	s = tm.WaitFor("cards: one per")
	if _, y := find(t, s, "large quote with its attribution"); !strings.Contains(s.Line(y), "current") {
		t.Fatalf("the slide's layout is not marked current:\n%s", s.Text())
	}
	tm.Type("default")
	tm.Press("enter")
	tm.WaitFor("Slide 2 uses the default layout")
	if got := qa8ReadAuthor(t, tm); got != source {
		t.Fatalf("choosing default should remove the directive, saved %q", got)
	}
	quit(t, tm)
}

func TestQA8AuthorExamplePresentationOpensCleanAndPresents(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 100, rows: 40, config: autosaveOff, files: map[string]string{"empty.md": "x\n"}})
	tm.WaitFor("x")
	clickMenu(t, tm, "Help")
	harness.ClickMenuItem(t, tm, "Tours…")
	tm.WaitFor("Pick a tour")
	tm.Type("deck")
	tm.WaitFor("A Tour of Deck")
	tm.Press("enter")
	tm.WaitFor("Untitled-1")
	tm.WaitFor("# A Tour of Deck")
	tm.WaitFor("Slide 1/32")
	for range 20 {
		s := tm.WaitStable(50 * time.Millisecond)
		for _, bad := range []string{"did you mean", "unknown ", "heading underline", "▲"} {
			if s.Contains(bad) {
				t.Fatalf("the example deck has a warning %q:\n%s", bad, s.Text())
			}
		}
		tm.Press("pgdown")
	}
	tm.Press("ctrl+home")
	tm.WaitFor("Slide 1/32")
	present(tm, 32)
	tm.Press("end")
	tm.WaitFor("32 / 32")
	tm.Press("esc")
	tm.WaitFor("Slide ")
	quitDiscarding(t, tm, "Untitled-1")
}
