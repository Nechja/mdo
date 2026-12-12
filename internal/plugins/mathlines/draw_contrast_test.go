package mathlines

import (
	"testing"

	"mdoffice/internal/core/sheet"
	"mdoffice/internal/core/theme"
	"mdoffice/internal/icons"
	"mdoffice/internal/ui/draw"
)

func TestGridCellStylesMaintainReadableContrastAcrossThemes(t *testing.T) {
	lines := []string{
		"| Item | Price | Calc | Err |",
		"| --- | ---: | ---: | ---: |",
		"| Apple | 10 | =B2*2 | =1/0 |",
		"| Pear | 20 | =SUM(B2:B2) | =B3+1 |",
	}
	sh := parseTables(lines, 2).book.Sheet(0)
	reg := theme.NewRegistry()
	ic := icons.New(icons.KindUnicode)

	check := func(t *testing.T, themeID, label string, st draw.Style) {
		t.Helper()
		if !st.FG.Set || !st.BG.Set {
			return
		}
		if ratio := theme.Contrast(st.FG.Color, st.BG.Color); ratio < 4.5 {
			t.Errorf("theme %q %s: contrast %.2f < 4.5 (fg=%v bg=%v)", themeID, label, ratio, st.FG.Color, st.BG.Color)
		}
	}

	for _, th := range reg.List() {
		c := draw.NewFrame(80, 20, th, ic).Canvas()
		g := &gridView{
			p:      &Plugin{},
			sh:     sh,
			cur:    sheet.Ref{Col: 0, Row: 0},
			anchor: sheet.Ref{Col: 0, Row: 0},
		}
		st := g.styles(c)

		// Header, active header, active formula, active error, range selection, traced, formula refs.
		sel := area{col0: 0, row0: 0, col1: 3, row1: 2}
		cases := []struct {
			name  string
			ref   sheet.Ref
			cur   sheet.Ref
			sel   area
			marks cellMarks
		}{
			{"header", sheet.Ref{Col: 0, Row: 0}, sheet.Ref{Col: 1, Row: 1}, area{col0: 1, row0: 1, col1: 1, row1: 1}, cellMarks{}},
			{"active-header", sheet.Ref{Col: 0, Row: 0}, sheet.Ref{Col: 0, Row: 0}, area{col0: 0, row0: 0, col1: 0, row1: 0}, cellMarks{}},
			{"active-body", sheet.Ref{Col: 1, Row: 1}, sheet.Ref{Col: 1, Row: 1}, area{col0: 1, row0: 1, col1: 1, row1: 1}, cellMarks{}},
			{"active-formula", sheet.Ref{Col: 2, Row: 1}, sheet.Ref{Col: 2, Row: 1}, area{col0: 2, row0: 1, col1: 2, row1: 1}, cellMarks{}},
			{"active-error", sheet.Ref{Col: 3, Row: 1}, sheet.Ref{Col: 3, Row: 1}, area{col0: 3, row0: 1, col1: 3, row1: 1}, cellMarks{}},
			{"range-header", sheet.Ref{Col: 0, Row: 0}, sheet.Ref{Col: 1, Row: 1}, sel, cellMarks{}},
			{"range-formula", sheet.Ref{Col: 2, Row: 1}, sheet.Ref{Col: 1, Row: 1}, sel, cellMarks{}},
			{"range-error", sheet.Ref{Col: 3, Row: 1}, sheet.Ref{Col: 1, Row: 1}, sel, cellMarks{}},
			{"formula-ref-body", sheet.Ref{Col: 1, Row: 1}, sheet.Ref{Col: 2, Row: 1}, sel, cellMarks{refs: []refToken{{area: area{col0: 1, row0: 1, col1: 1, row1: 2}}}}},
			{"formula-ref-header", sheet.Ref{Col: 1, Row: 0}, sheet.Ref{Col: 2, Row: 1}, sel, cellMarks{refs: []refToken{{area: area{col0: 1, row0: 0, col1: 1, row1: 1}}}}},
			{"traced-precedent", sheet.Ref{Col: 1, Row: 1}, sheet.Ref{Col: 2, Row: 1}, area{col0: 2, row0: 1, col1: 2, row1: 1}, cellMarks{precedents: map[sheet.Ref]bool{{Col: 1, Row: 1}: true}}},
			{"traced-dependent", sheet.Ref{Col: 2, Row: 1}, sheet.Ref{Col: 1, Row: 1}, area{col0: 1, row0: 1, col1: 1, row1: 1}, cellMarks{dependents: map[sheet.Ref]bool{{Col: 2, Row: 1}: true}}},
		}
		for _, tc := range cases {
			g.cur = tc.cur
			got := g.cellStyle(tc.ref, st, tc.marks, tc.sel)
			check(t, th.ID, tc.name, got)
		}
	}
}
