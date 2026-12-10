package sheet

import (
	"strings"
	"testing"
)

func bookOf(text string) *Workbook {
	return ParseDocument(strings.Split(strings.Trim(text, "\n"), "\n"))
}

const wells = `
| Well  | OD   |
|-------|-----:|
| A1    | 0.5  |
| A2    | 0.7  |
| Mean  | =AVERAGE(B2:B3) |
| B1    | 0.2  |
| Total | =B4+B5 |
`

func TestUJRowsAddedOnDiskAreFollowedByTheFormulas(t *testing.T) {
	cases := []struct {
		name  string
		after string
		edit  RowEdit
		want  map[string]string
	}{
		{"a well added inside the first block", `
| Well  | OD   |
|-------|-----:|
| A1    | 0.5  |
| A1b   | 0.9  |
| A2    | 0.7  |
| Mean  | =AVERAGE(B2:B3) |
| B1    | 0.2  |
| Total | =B4+B5 |
`, RowEdit{At: 2, Count: 1, Inserted: true}, map[string]string{"B5": "=AVERAGE(B2:B4)", "B7": "=B5+B6"}},
		{"two rows added at the top", `
| Well  | OD   |
|-------|-----:|
| Z1    | 0.1  |
| Z2    | 0.1  |
| A1    | 0.5  |
| A2    | 0.7  |
| Mean  | =AVERAGE(B2:B3) |
| B1    | 0.2  |
| Total | =B4+B5 |
`, RowEdit{At: 1, Count: 2, Inserted: true}, map[string]string{"B6": "=AVERAGE(B2:B5)", "B8": "=B6+B7"}},
		{"a row removed", `
| Well  | OD   |
|-------|-----:|
| A1    | 0.5  |
| Mean  | =AVERAGE(B2:B3) |
| B1    | 0.2  |
| Total | =B4+B5 |
`, RowEdit{At: 2, Count: 1}, map[string]string{"B3": "=AVERAGE(B2:B2)", "B5": "=B3+B4"}},
	}
	for _, c := range cases {
		before, after := bookOf(wells), bookOf(c.after)
		edit, ok := RowsAddedOrRemoved(before.Sheet(0), after.Sheet(0))
		if !ok || edit != c.edit {
			t.Errorf("%s: edit %+v %v, want %+v", c.name, edit, ok, c.edit)
			continue
		}
		after.FollowRows(0, edit)
		expectTexts(t, c.name, after.Sheet(0), c.want)
	}
}

func TestUJOnlyAPlainInsertOrRemovalIsFollowed(t *testing.T) {
	cases := map[string]string{
		"a row added and a total retyped": `
| Well  | OD   |
|-------|-----:|
| A1    | 0.5  |
| A1b   | 0.9  |
| A2    | 0.7  |
| Mean  | =AVERAGE(B2:B4) |
| B1    | 0.2  |
| Total | =B4+B5 |
`,
		"rows added in two places": `
| Well  | OD   |
|-------|-----:|
| A0    | 0.1  |
| A1    | 0.5  |
| A2    | 0.7  |
| Mean  | =AVERAGE(B2:B3) |
| B0    | 0.1  |
| B1    | 0.2  |
| Total | =B4+B5 |
`,
		"same rows, a value changed": `
| Well  | OD   |
|-------|-----:|
| A1    | 0.6  |
| A2    | 0.7  |
| Mean  | =AVERAGE(B2:B3) |
| B1    | 0.2  |
| Total | =B4+B5 |
`,
	}
	for name, after := range cases {
		if edit, ok := RowsAddedOrRemoved(bookOf(wells).Sheet(0), bookOf(after).Sheet(0)); ok {
			t.Errorf("%s: treated as %+v", name, edit)
		}
	}
}

func TestUJAFormulaWhoseCellChangedKindIsReported(t *testing.T) {
	after := bookOf(`
| Well  | OD   |
|-------|-----:|
| A0    | 0.1  |
| A1    | 0.5  |
| A2    | 0.7  |
| Mean  | =AVERAGE(B2:B3) |
| B0    | 0.1  |
| B1    | 0.2  |
| Total | =B4+B5 |
`)
	got := ChangedKinds(bookOf(wells).Sheet(0), after.Sheet(0))
	if len(got) != 1 || got[0].Cell != (Ref{Col: 1, Row: 7}) || got[0].Ref != (Ref{Col: 1, Row: 3}) || got[0].Was != "a formula" || got[0].Now != "a number" {
		t.Fatalf("changes %+v", got)
	}
	if got := ChangedKinds(bookOf(wells).Sheet(0), bookOf(wells).Sheet(0)); len(got) != 0 {
		t.Fatalf("an unchanged sheet reports %+v", got)
	}
}
