package sheet

import (
	"strings"
	"testing"
)

const roadmap = `| Initiative      | Priority | Effort (wks) | % done | Q1 2027 | Q2 2027 |
|-----------------|---------:|-------------:|-------:|--------:|--------:|
| Partner portal  |        3 |            8 |    10% |       4 |       4 |
| Saved baskets   |        1 |            5 |    60% |       5 |         |
| Colour themes   |        4 |            3 |     0% |         |       3 |
| Invoice exports |        2 |            6 |    25% |       3 |       3 |
| Capacity        |          |              |        |      12 |      10 |
| Planned         |          |              |        | =SUM(E2:E5) | =SUM(F2:F5) |`

func roadmapSheet(t *testing.T, text string) *Sheet {
	t.Helper()
	s, err := ParseTable(strings.Split(text, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestUJACapacityRowUnderTheItemsIsNotAMissingItem(t *testing.T) {
	s := roadmapSheet(t, roadmap)
	if short := s.ShortTotals(); len(short) != 0 {
		t.Fatalf("Capacity is a different kind of row, so Planned is not short: %+v", short)
	}
}

func TestUJAnItemAddedAboveCapacityIsTheOnlyRowExtendReaches(t *testing.T) {
	text := strings.Replace(roadmap, "| Capacity ", "| Gift cards      |        5 |              |        |       2 |       1 |\n| Capacity ", 1)
	s := roadmapSheet(t, text)
	short := s.ShortTotals()
	if len(short) != 2 || short[0].Through != 5 || short[1].Through != 5 {
		t.Fatalf("both totals leave out only the Gift cards row: %+v", short)
	}
	for _, total := range short {
		if err := s.ExtendTotal(total); err != nil {
			t.Fatal(err)
		}
	}
	if got := s.Text(Ref{Col: 4, Row: 7}) + " " + s.Text(Ref{Col: 5, Row: 7}); got != "=SUM(E2:E6) =SUM(F2:F6)" {
		t.Fatalf("Extend stops before Capacity: %s", got)
	}
}

func TestUJABlankRowBetweenCapacityAndTheTotalLeavesTheSameNumbersOut(t *testing.T) {
	with := roadmapSheet(t, strings.Replace(roadmap, "| Planned ", "|  |  |  |  |  |  |\n| Planned ", 1))
	without := roadmapSheet(t, roadmap)
	for col := 4; col <= 5; col++ {
		a, b := with.LeftOutNumbers(Ref{Col: col, Row: 7}), without.LeftOutNumbers(Ref{Col: col, Row: 6})
		if a != b || a != 1 {
			t.Fatalf("column %d: dropping a blank row changes nothing that is left out: %d vs %d", col, a, b)
		}
	}
}

func TestUJANewColumnTakesItsNeighboursAlignmentAndTotal(t *testing.T) {
	s := roadmapSheet(t, roadmap)
	if err := s.InsertColumn(6); err != nil {
		t.Fatal(err)
	}
	if err := s.FillColumnLike(6, 5); err != nil {
		t.Fatal(err)
	}
	if s.Alignment(6) != AlignRight {
		t.Fatalf("Q3 aligns like Q2: %v", s.Alignment(6))
	}
	if got := s.Text(Ref{Col: 6, Row: 6}); got != "=SUM(G2:G5)" {
		t.Fatalf("Planned adds up the new column too: %q", got)
	}
	for row := 1; row < 6; row++ {
		if got := s.Text(Ref{Col: 6, Row: row}); got != "" {
			t.Fatalf("item and capacity cells stay empty, row %d has %q", row+1, got)
		}
	}
}

func TestUJAColumnInsertedOnTheLeftFollowsTheColumnItPushedRight(t *testing.T) {
	s := roadmapSheet(t, roadmap)
	if err := s.InsertColumn(4); err != nil {
		t.Fatal(err)
	}
	if err := s.FillColumnLike(4, 5); err != nil {
		t.Fatal(err)
	}
	if got := s.Text(Ref{Col: 4, Row: 6}) + " " + s.Text(Ref{Col: 5, Row: 6}); got != "=SUM(E2:E5) =SUM(F2:F5)" {
		t.Fatalf("the new column gets its own total and the old one keeps its own: %s", got)
	}
}

func TestUJANewColumnBesideTheLabelsCopiesNoFormula(t *testing.T) {
	s := roadmapSheet(t, "| Item | Cost | Share |\n|---|---:|---:|\n| Rent | 10 | =B2/B4 |\n| Food | 20 | =B3/B4 |\n| Total | =SUM(B2:B3) | |")
	if err := s.InsertColumn(3); err != nil {
		t.Fatal(err)
	}
	if err := s.FillColumnLike(3, 2); err != nil {
		t.Fatal(err)
	}
	for row := 1; row < 4; row++ {
		if got := s.Text(Ref{Col: 3, Row: row}); got != "" {
			t.Fatalf("per-row shares reach another column, so nothing is copied: row %d %q", row+1, got)
		}
	}
}

func TestUJSortingTheItemsNeverMovesADifferentKindOfRow(t *testing.T) {
	budget := `| Zutat   | Menge | Preis |
|---------|------:|------:|
| Mehl    |     2 |   1.8 |
| Zucker  |     1 |   0.9 |
| Butter  |     3 |   2.5 |
| Budget  |       |    10 |
| Summe   |       | =SUM(C2:C4) |`
	for name, c := range map[string]struct {
		text   string
		col    int
		fixed  []string
		sorted []string
	}{
		"roadmap by Q1":      {roadmap, 4, []string{"Capacity", "Planned"}, []string{"Invoice exports", "Partner portal", "Saved baskets", "Colour themes"}},
		"roadmap by Q2 desc": {roadmap, 5, []string{"Capacity", "Planned"}, nil},
		"budget by price":    {budget, 2, []string{"Budget", "Summe"}, []string{"Zucker", "Mehl", "Butter"}},
	} {
		s := roadmapSheet(t, c.text)
		before := map[string]int{}
		for row := 1; row < len(s.cells); row++ {
			before[strings.TrimSpace(s.Text(Ref{Row: row}))] = row
		}
		if _, err := s.SortWithin(c.col, name == "roadmap by Q2 desc", s.SortBlocks()); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, label := range c.fixed {
			if got := strings.TrimSpace(s.Text(Ref{Row: before[label]})); got != label {
				t.Errorf("%s: %s moved; row %d is now %q", name, label, before[label], got)
			}
		}
		for i, label := range c.sorted {
			if got := strings.TrimSpace(s.Text(Ref{Row: i + 1})); got != label {
				t.Errorf("%s: row %d is %q, want %q", name, i+1, got, label)
			}
		}
	}
}
