package deck

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
	"mdoffice/internal/core/theme"
)

const underlineName = "typed.md"

const underlineSource = "# One\n\nalpha\n---\n## Two\n\nbeta\n\n---\n\n## Three\n"

const underlineAdvice = "heading underline, not a slide break · add a blank line above"

func startUnderline(t testing.TB) *rig.Term {
	t.Helper()
	tm := start(t, launch{files: map[string]string{underlineName: underlineSource}, config: autosaveOff})
	tm.WaitFor("# One")
	return tm
}

func TestQAHeadingUnderlineInADeckIsFlaggedAndBothViewsAgree(t *testing.T) {
	t.Parallel()
	tm := startUnderline(t)
	s := tm.WaitFor(underlineAdvice)
	_, y := find(t, s, underlineAdvice)
	if !strings.Contains(s.Line(y), "4 ---") || strings.Count(s.Text(), underlineAdvice) != 1 {
		t.Fatalf("the advice belongs on line 4 only:\n%s", s.Text())
	}
	if !s.Contains("Slide 1/2") || !s.Contains("Slide 2 · Three") {
		t.Fatalf("Write should count two slides while the underline stands:\n%s", s.Text())
	}
	s = present(tm, 2)
	if !s.Contains("beta") || s.Contains("---") {
		t.Fatalf("the presenter must agree with Write that slide 1 runs to beta:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Slide 1/2")

	goToLine(tm, 3)
	runPalette(tm, "underline into", "Deck: Turn Heading Underline into Slide Break")
	s = tm.WaitFor("Slide 2 · Two")
	if s.Contains(underlineAdvice) || !s.Contains("/3") {
		t.Fatalf("after the fix:\n%s", s.Text())
	}
	save(tm, underlineName)
	want := "# One\n\nalpha\n\n---\n## Two\n\nbeta\n\n---\n\n## Three\n"
	waitFile(t, tm.Dir()+"/"+underlineName, want, "fixed slide break")
	present(tm, 3)
	tm.Press("esc")
	tm.WaitFor("/3")
	tm.Press("ctrl+z")
	s = tm.WaitFor(underlineAdvice)
	if !s.Contains("/2") {
		t.Fatalf("one undo should restore the underline:\n%s", s.Text())
	}
	goToLine(tm, 7)
	tm.Press("f1")
	tm.WaitFor("Type a command")
	tm.Type("underline into")
	s = tm.WaitFor("No matching commands")
	tm.Press("esc")
	s = tm.WaitGone("Command Palette")
	if !s.Contains(underlineAdvice) {
		t.Fatalf("the command must not be offered or touch a line away from the cursor:\n%s", s.Text())
	}
	quitDiscarding(t, tm, underlineName)
}

func TestQAHeadingUnderlineFixFromTheContextMenu(t *testing.T) {
	t.Parallel()
	tm := startUnderline(t)
	s := tm.WaitFor(underlineAdvice)
	x, y := find(t, s, "4 ---")
	tm.RightClick(x+3, y)
	tm.WaitFor("Make This a Slide Break")
	tm.ClickText("Make This a Slide Break")
	s = tm.WaitFor("Slide 2 · Two")
	if s.Contains(underlineAdvice) {
		t.Fatalf("the advice outlived the fix:\n%s", s.Text())
	}
	quitDiscarding(t, tm, underlineName)
}

func TestQAPlainNotesWithSetextHeadingsAreNotFlagged(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{files: map[string]string{"notes.md": "Title\n---\n\nbody text\n\nSecond\n---\n\nmore\n"}})
	tm.WaitFor("body text")
	s := tm.WaitStable(100_000_000)
	if s.Contains("heading underline") {
		t.Fatalf("a document that is not a deck must not be nagged:\n%s", s.Text())
	}
	quit(t, tm)
}

func TestQABadDirectivesAreFlaggedInWrite(t *testing.T) {
	t.Parallel()
	source := "---\ndeck:\n  theme: no-such-theme\n  align: sideways\n---\n# One\n\n---\n<!-- layout: nonsense -->\n## Two\n\n<!-- align: diagonal -->\n\n<!-- layout: split -->\n<!-- just a comment -->\n\n---\n\n```pixels\nsize: 2x1\npalette:\n  r: #E40303\n---\nrr\n```\n"
	tm := start(t, launch{files: map[string]string{"bad.md": source}})
	s := tm.WaitFor(`unknown layout "nonsense", use title, section, center, split, grid…`)
	for _, want := range []string{
		`unknown theme "no-such-theme", the current theme is used`,
		`unknown align "sideways", use left, center or right`,
		`unknown align "diagonal", use left, center or right`,
		"Slide 3 · Drawing",
	} {
		if !s.Contains(want) {
			t.Fatalf("missing %q:\n%s", want, s.Text())
		}
	}
	if got := strings.Count(s.Text(), "unknown "); got != 4 {
		t.Fatalf("%d problems flagged, want 4 (valid directives and plain comments stay quiet):\n%s", got, s.Text())
	}
	quit(t, tm)
}

func TestQASlidesPanelSelectionFollowsTheSlideThroughUndoAndRedo(t *testing.T) {
	t.Parallel()
	tm := startOps(t, launch{})
	openPanel(tm)
	runPalette(tm, "focus slides", "Deck: Focus Slides Panel")
	selected := func(context, label string) {
		t.Helper()
		th := themeNamed("rainbow-dark")
		want := rigColor(th.Style(theme.SidebarItemSelected).BG)
		tm.WaitForFunc(context+": "+label+" selected", func(s *rig.Screen) bool {
			x, y, ok := s.Find(label)
			return ok && s.Cell(x, y).Bg == want
		})
	}
	tm.Press("alt+down")
	tm.WaitFor("Moved slide 1 to 2")
	selected("move", "2 One")
	tm.Press("ctrl+z")
	selected("undo", "1 One")
	tm.Press("ctrl+y")
	selected("redo", "2 One")
	tm.Press("alt+down")
	selected("second move", "3 One")
	expectOps(t, tm, "## Two\n\nbeta\n\n---\n\n## Three\n\ngamma\n\n---\n\n# One\n\nalpha\n", "move after redo acts on the followed slide")
	tm.Press("ctrl+z", "ctrl+z")
	selected("two undos", "1 One")
	tm.Press("ctrl+y", "ctrl+y")
	selected("two redos", "3 One")
	tm.WaitFor("Slide 3/3")
	quit(t, tm)
}
