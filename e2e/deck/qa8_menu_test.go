package deck

import (
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func menuRow(t testing.TB, s *rig.Screen, label string) (x, y int) {
	t.Helper()
	_, rows := s.Size()
	for y := 1; y < rows; y++ {
		line := s.Line(y)
		i := strings.Index(line, " "+label+" ")
		if i < 0 {
			continue
		}
		rest := strings.TrimSpace(line[i+len(label)+1:])
		if rest == "" || strings.HasPrefix(rest, "F5") || strings.HasPrefix(rest, "│") {
			return len([]rune(line[:i])) + 1, y
		}
	}
	t.Fatalf("menu item %q is not on the screen:\n%s", label, s.Text())
	return 0, 0
}

func TestQA8ViewMenuPresentStartsAtTheFirstSlideWithF5Shown(t *testing.T) {
	t.Parallel()
	tm := startTalk(t, launch{cols: 120, rows: 36})
	goToLine(tm, lineNumber(t, talkSource(t), "## Numbers add up"))
	clickMenu(t, tm, "View")
	s := tm.WaitFor("Slides Panel")
	x, y := menuRow(t, s, "Present")
	if line := s.Line(y); !strings.Contains(line, "F5") {
		t.Fatalf("the Present item does not show F5: %q", line)
	}
	if line := s.Line(y + 1); !strings.Contains(line, "Slides Panel") {
		t.Fatalf("Slides Panel is not next to Present: %q", line)
	}
	if s.Contains("Present from Current Slide") || s.Contains("Slide Overview") {
		t.Fatalf("the View menu carries more than Present and Slides Panel:\n%s", s.Text())
	}
	tm.Click(x+1, y)
	s = tm.WaitFor("1 / 7")
	if !hasBlockGlyphs(s) {
		t.Fatalf("the presenter did not open on the title slide:\n%s", s.Text())
	}
	tm.Press("esc")
	tm.WaitFor("Ln ")
	quit(t, tm)
}
