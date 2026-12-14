package deck

import (
	"regexp"
	"strings"
	"testing"

	"mdoffice/e2e/harness"
	"mdoffice/e2e/rig"
)

const timedDeck = "---\nduration: 10m\n---\n# One\n\n<!-- notes: Greet the room and say why this matters today. -->\n\n---\n\n## Two\n\n<!-- notes: Show the numbers. -->\n\n---\n\n## Three\n"

var wallClock = regexp.MustCompile(`(^|\s)\d\d:\d\d(\s|$)`)

func clockShown(s *rig.Screen) bool {
	for _, line := range s.Lines() {
		if wallClock.MatchString(line) {
			return true
		}
	}
	return false
}

func TestUJNotesPaneKeepsClockTimerAndNotesApart(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{130, 34}, {100, 30}, {100, 24}} {
		tm := start(t, launch{cols: size[0], rows: size[1], files: map[string]string{"timed.md": timedDeck}})
		tm.WaitFor("# One")
		present(tm, 3)
		tm.Press("n")
		s := tm.WaitFor("left · on pace")
		if !clockShown(s) {
			t.Errorf("%dx%d: the wall clock is overdrawn by the timer:\n%s", size[0], size[1], s.Text())
		}
		if !s.Contains("NOTES") || !s.Contains("Greet the room") {
			t.Errorf("%dx%d: the notes heading or text is missing:\n%s", size[0], size[1], s.Text())
		}
		if !s.Contains("Elapsed 00:00:") {
			t.Errorf("%dx%d: the elapsed timer is cut:\n%s", size[0], size[1], s.Text())
		}
		quit(t, tm)
	}
}

func TestUJSetTalkLengthWritesDurationFrontMatter(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"talk.md": "# One\n\n---\n\n## Two\n\n---\n\n## Three\n"}})
	tm.WaitFor("# One")
	runPalette(tm, "rehearse", "Set Talk Length…")
	tm.WaitFor("Talk length, like 20")
	tm.Type("20")
	tm.Press("enter")
	tm.WaitFor("duration: 20m")
	tm.WaitFor("Talk length: 20 minutes")
	runPalette(tm, "talk length", "Set Talk Length…")
	tm.WaitFor("Talk length, like 20")
	tm.Press("ctrl+a")
	tm.Type("15")
	tm.Press("enter")
	s := tm.WaitFor("duration: 15m")
	if s.Contains("duration: 20m") || strings.Count(s.Text(), "duration:") != 1 {
		t.Fatalf("the talk length was added twice:\n%s", s.Text())
	}
	tm.Press("ctrl+s")
	tm.WaitFor("Saved")
	if got := harness.ReadFile(t, tm.Dir()+"/talk.md"); !strings.HasPrefix(got, "---\nduration: 15m\n---\n# One") {
		t.Fatalf("the file is %q", got)
	}
	present(tm, 3)
	tm.Press("n")
	tm.WaitFor("left · on pace")
	quit(t, tm)
}

func TestUJTalkLengthIsFoundByRehearsalWords(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"talk.md": "# One\n\n---\n\n## Two\n\n---\n\n## Three\n"}})
	tm.WaitFor("# One")
	for _, word := range []string{"timer", "duration", "rehearse"} {
		tm.Press("f1")
		tm.WaitFor("Type a command")
		tm.Type(word)
		tm.WaitFor("Set Talk Length…")
		tm.Press("esc")
		tm.WaitGone("Command Palette")
	}
	present(tm, 3)
	tm.Type("?")
	tm.WaitFor("Deck help")
	tm.Press("pgdown")
	tm.WaitFor("Set Talk Length")
	tm.Press("esc")
	tm.WaitGone("Deck help")
	tm.Press("esc")
	tm.WaitFor("# One")
	quit(t, tm)
}

func TestUJStarterDeckMentionsTalkLength(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 40, files: map[string]string{"x.md": "x\n"}})
	tm.WaitFor("x")
	runPalette(tm, "new presentation", "New Presentation")
	tm.WaitFor("Blank Presentation")
	tm.Press("enter")
	tm.WaitFor("Presentation title")
	tm.Press("ctrl+end")
	tm.WaitFor("Set Talk Length")
	quitDiscarding(t, tm, "Untitled-1")
}

func TestUJPresenterShowsMathAsSymbols(t *testing.T) {
	t.Parallel()
	tm := start(t, launch{cols: 120, rows: 36, files: map[string]string{"math.md": "# Half\n\nIt is $\\frac{1}{2}$ and $\\alpha \\le \\beta$.\n\n---\n\n## Two\n"}})
	tm.WaitFor("# Half")
	present(tm, 2)
	s := tm.WaitFor("α ≤ β")
	if !s.Contains("½") || s.Contains(`\frac`) {
		t.Fatalf("the presenter shows raw TeX:\n%s", s.Text())
	}
	quit(t, tm)
}
