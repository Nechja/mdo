package markdown

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/layout"
)

type tabbedLines struct {
	Lines
	tab int
}

func (s tabbedLines) TabWidth() int { return s.tab }

func pipeColumns(line string, tab int) []int {
	var cols []int
	for i := range line {
		if line[i] == '|' {
			cols = append(cols, layout.TextWidthAt(line[:i], 0, tab))
		}
	}
	return cols
}

func TestFormattedTablesLineUpCellsWithTabsAtEveryTabSize(t *testing.T) {
	docs := []string{
		"|a|b|\n|-|-|\n|ab\tc|z|\n|plain|w|",
		"|a|b|c|\n|-:|:-:|-|\n|x\ty|\tq|e|\n|long text here|m|\t\tz|",
		"> |h|i|\n> |-|-|\n> |\t1|2\t|",
		"\t|a|b|\n\t|-|-|\n\t|c\td|e|",
	}
	for _, tab := range []int{2, 4, 8} {
		for _, doc := range docs {
			table, ok := TableAt(tabbedLines{Lines(strings.Split(doc, "\n")), tab}, 0)
			if !ok {
				t.Fatalf("no table in %q", doc)
			}
			lines := table.Lines()
			want := pipeColumns(lines[0], tab)
			for _, line := range lines {
				if got := pipeColumns(line, tab); !slices.Equal(got, want) {
					t.Fatalf("tab %d: pipes at %v, want %v\n%s", tab, got, want, strings.Join(lines, "\n"))
				}
			}
		}
	}
}
