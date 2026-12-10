package deck

import (
	"strings"
	"testing"
)

const ujThesisTalk = "# Soil Moisture and Wheat Yield\n\nAna Ruiz, thesis defence\n\n---\n\n## Question\n\nDoes moisture drive yield?\n\n---\n\n## Results\n\nYield rose with moisture up to a point.\n\n<!-- notes: Point at the curve. -->\n"

func TestUJNotesPaneKeepsTheSlideLeftOfTheDivider(t *testing.T) {
	t.Parallel()
	for _, size := range [][2]int{{130, 34}, {100, 30}} {
		tm := start(t, launch{cols: size[0], rows: size[1], files: map[string]string{"talk.md": ujThesisTalk}})
		tm.WaitFor("# Soil")
		present(tm, 3)
		tm.Press("n")
		s := tm.WaitFor("Elapsed")
		for _, want := range []string{"NEXT", "NOTES", "No notes for this slide", "Question", "Ana Ruiz, thesis defence"} {
			if !s.Contains(want) {
				t.Errorf("%dx%d: %q is missing or cut:\n%s", size[0], size[1], want, s.Text())
			}
		}
		x, _ := find(t, s, "│ NOTES")
		for y, line := range s.Lines()[:size[1]-3] {
			runes := []rune(line)
			if x < len(runes) && runes[x] != '│' {
				t.Errorf("%dx%d: row %d crosses the notes divider: %q", size[0], size[1], y, line)
			}
		}
		if strings.Contains(s.Text(), "▀▀│") {
			t.Errorf("%dx%d: the title bars touch the divider:\n%s", size[0], size[1], s.Text())
		}
		quit(t, tm)
	}
}
