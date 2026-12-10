package sheet

import "testing"

func TestUJSortKeepsOnlyRealTotalsInPlace(t *testing.T) {
	cases := []struct {
		name  string
		apple string
		last  []string
		want  int
	}{
		{"a total stays", "1", []string{"Total", "=SUM(B2:B4)", ""}, 4},
		{"a total over an erroring input stays", "=1/0", []string{"Total", "=SUM(B2:B4)", ""}, 4},
		{"a share of the total is data", "1", []string{"Fig", "4", "=B5/SUM($B$2:$B$5)"}, 5},
		{"a running balance is data", "1", []string{"Fig", "4", "=C4+B5"}, 5},
		{"a broken formula is data", "1", []string{"Fig", "4", "=SUM(B2:B4"}, 5},
		{"a formula on its own row is data", "1", []string{"Fig", "0", "=(B2+B3)/B5"}, 5},
	}
	for _, c := range cases {
		sh := FromRows([][]string{
			{"Item", "Qty", "Note"},
			{"Pear", "3", ""},
			{"Apple", c.apple, ""},
			{"Kiwi", "2", ""},
			c.last,
		})
		if last := lastSortable(sh); last != c.want-1 {
			t.Errorf("%s: sortable rows end at row %d, want %d", c.name, last+1, c.want)
		}
	}
}

func lastSortable(sh *Sheet) int {
	blocks := sh.SortBlocks()
	if len(blocks) == 0 {
		return 0
	}
	return blocks[len(blocks)-1].Last
}
