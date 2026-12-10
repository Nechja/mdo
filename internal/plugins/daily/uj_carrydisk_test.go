package daily

import (
	"strings"
	"testing"
)

func snapshot(text string, taskLines ...int) carry {
	c := carry{lines: strings.Split(text, "\n")}
	for _, line := range taskLines {
		c.tasks = append(c.tasks, taskAt{line: line, col: strings.Index(c.lines[line], "[")})
	}
	return c
}

func TestUJCarryMarksTheNoteAsItIsOnDiskNow(t *testing.T) {
	read := "# Earlier\n\n- [ ] one\n- [ ] two\n"
	c := snapshot(read, 2, 3)
	cases := []struct {
		name, onDisk, want string
		marked             int
	}{
		{"unchanged", read, "# Earlier\n\n- [>] one\n- [>] two\n", 2},
		{"a line added above", "# Earlier\n\nNew thought.\n\n- [ ] one\n- [ ] two\n", "# Earlier\n\nNew thought.\n\n- [>] one\n- [>] two\n", 2},
		{"a word added at the end", read + "Later words.\n", "# Earlier\n\n- [>] one\n- [>] two\nLater words.\n", 2},
		{"one task finished outside", "# Earlier\n\n- [x] one\n- [ ] two\n", "# Earlier\n\n- [x] one\n- [>] two\n", 1},
		{"both finished outside", "# Earlier\n\n- [x] one\n- [x] two\n", "# Earlier\n\n- [x] one\n- [x] two\n", 0},
	}
	for _, tc := range cases {
		lines, marked := markedOnDisk(c, tc.onDisk)
		if got := strings.Join(lines, "\n"); got != tc.want || marked != tc.marked {
			t.Errorf("%s: got %q (%d marked), want %q (%d)", tc.name, got, marked, tc.want, tc.marked)
		}
	}
	twice := snapshot("- [ ] same\n- [ ] same\n", 0, 1)
	if lines, marked := markedOnDisk(twice, "Top\n- [ ] same\n- [ ] same\n"); marked != 2 || strings.Join(lines, "\n") != "Top\n- [>] same\n- [>] same\n" {
		t.Errorf("repeated tasks: %q, %d", lines, marked)
	}
}

func TestUJCarryNeverCountsAnEmptyTaskLine(t *testing.T) {
	for _, empty := range []string{"- [ ] ", "- [ ]", "  - [ ]   ", "* [ ] "} {
		lines := strings.Split("# Day\n\n- [ ] real\n"+empty+"\n", "\n")
		if got := len(openTasks(lines)); got != 1 {
			t.Errorf("%q: count = %d", empty, got)
		}
	}
}

func TestUJCarryStatusSaysHowManyWereMarked(t *testing.T) {
	cases := []struct {
		count, marked, notes int
		want                 string
	}{
		{2, 2, 1, "Carried over 2 open tasks from a.md and marked them [>] there"},
		{1, 1, 1, "Carried over 1 open task from a.md and marked it [>] there"},
		{3, 1, 2, "Carried over 3 open tasks from 2 daily notes; marked 1 [>] there, the rest changed on disk"},
		{2, 0, 1, "Carried over 2 open tasks from a.md; none could be marked [>] there because the note changed on disk"},
	}
	for _, c := range cases {
		if got := carriedMessage(c.count, c.marked, "a.md", c.notes); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
