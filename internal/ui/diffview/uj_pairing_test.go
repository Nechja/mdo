package diffview

import "testing"

func TestUJProseEditPairsWithItsOldParagraphNotTheInsertedOne(t *testing.T) {
	old := []string{"# Trip", "We leave on Friday morning with the dogs.", "End"}
	cur := []string{"# Trip", "A brand new paragraph about something else entirely.", "We leave on Sunday morning with the dogs.", "End"}
	m := newModel(old, cur, false, false)
	friday := old[1]
	if got := m.oldSpans[1]; len(got) != 1 || friday[got[0].Start:got[0].End] != "Friday" {
		t.Fatalf("old spans %v", got)
	}
	if got := m.curSpans[2]; len(got) != 1 || cur[2][got[0].Start:got[0].End] != "Sunday" {
		t.Fatalf("new spans %v", got)
	}
	if len(m.curSpans[1]) != 0 {
		t.Fatalf("inserted paragraph was paired: %v", m.curSpans[1])
	}
	rows := m.rows(true)
	var paired []row
	for _, r := range rows {
		if r.left.kind == deleted && r.right.kind == inserted {
			paired = append(paired, r)
		}
	}
	if len(paired) != 1 || paired[0].left.no != 2 || paired[0].right.no != 3 {
		t.Fatalf("side by side pairs %+v", paired)
	}
}
