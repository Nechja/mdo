package sheet

import (
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/layout"
)

func pipeColumns(line string, tab int) []int {
	var cols []int
	for i := range line {
		if line[i] == '|' {
			cols = append(cols, layout.TextWidthAt(line[:i], 0, tab))
		}
	}
	return cols
}

func expectAligned(t *testing.T, lines []string, tab int) {
	t.Helper()
	want := pipeColumns(lines[0], tab)
	for _, line := range lines {
		if got := pipeColumns(line, tab); !slices.Equal(got, want) {
			t.Fatalf("tab %d: pipes at %v, want %v\n%s", tab, got, want, strings.Join(lines, "\n"))
		}
	}
}

func TestTablesWithTabsLineUpWhenFormattedAndWhenAColumnWidens(t *testing.T) {
	rows := [][]string{{"Name", "N", "Note"}, {"ab\tc", "1", "\tx"}, {"x", "3", "y\tz"}}
	for _, tab := range []int{2, 4, 8} {
		canonical := FromRows(rows, WithTabWidth(tab))
		_ = canonical.SetAlignment(1, AlignRight)
		lines := canonical.Lines()
		expectAligned(t, lines, tab)
		for _, edit := range []struct{ ref, text string }{{"A3", "a much longer name"}, {"B3", "123456789"}, {"C2", "q\tr\ts"}} {
			s, err := ParseTable(lines, WithTabWidth(tab))
			if err != nil {
				t.Fatal(err)
			}
			ref, _ := ParseRef(edit.ref)
			if _, err := s.SetCell(ref, edit.text); err != nil {
				t.Fatal(err)
			}
			expectAligned(t, s.Lines(), tab)
		}
	}
}
