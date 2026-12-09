package sheet

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"strconv"
	"testing"
)

func TestSelfReferenceIsACycle(t *testing.T) {
	s := FromRows([][]string{{"=A1+1", "=B1", "5"}})
	for col, want := range []string{"#CYCLE!", "#CYCLE!", "5"} {
		if got := s.Display(Ref{Col: col}); got != want {
			t.Errorf("column %d: got %q, want %q", col, got, want)
		}
	}
}

func TestTwoCellCycleMarksBothCellsAndTheirDependents(t *testing.T) {
	s := FromRows([][]string{{"=B1+1", "=A1+1", "=A1*2", "=IFERROR(A1,0)", "7"}})
	for col, want := range []string{"#CYCLE!", "#CYCLE!", "#CYCLE!", "0", "7"} {
		if got := s.Display(Ref{Col: col}); got != want {
			t.Errorf("column %d: got %q, want %q", col, got, want)
		}
	}
}

func TestWholeColumnRangeIncludingItsOwnCellIsACycle(t *testing.T) {
	s := FromRows([][]string{{"1", "x"}, {"2", "y"}, {"=SUM(A:A)", "=SUM(A1:A2)"}})
	if got := s.Display(Ref{Col: 0, Row: 2}); got != "#CYCLE!" {
		t.Errorf("got %q", got)
	}
	if got := s.Display(Ref{Col: 1, Row: 2}); got != "3" {
		t.Errorf("got %q", got)
	}
}

func longRing(length int) *Sheet {
	rows := make([][]string, length)
	for i := range rows {
		rows[i] = []string{"=A" + strconv.Itoa((i+1)%length+1) + "+1"}
	}
	return FromRows(rows)
}

func TestLongCycleIsReportedOnEveryMemberAndHealsWhenBroken(t *testing.T) {
	const length = 5000
	s := longRing(length)
	for row := 0; row < length; row++ {
		if got := s.Display(Ref{Row: row}); got != "#CYCLE!" {
			t.Fatalf("row %d: got %q", row, got)
		}
	}
	changed, err := s.SetCell(Ref{Row: length - 1}, "10")
	if err != nil || len(changed) != length {
		t.Fatalf("breaking the ring changed %d cells, err %v", len(changed), err)
	}
	if got := s.Display(Ref{Row: 0}); got != strconv.Itoa(10+length-1) {
		t.Errorf("head of healed chain: %q", got)
	}
	changed, _ = s.SetCell(Ref{Row: length - 1}, "=A1")
	if len(changed) != length || s.Display(Ref{Row: length / 2}) != "#CYCLE!" {
		t.Errorf("re-closing the ring changed %d cells, middle shows %q", len(changed), s.Display(Ref{Row: length / 2}))
	}
}

func TestSetCellReportsExactlyTheCellsWhoseValueChanged(t *testing.T) {
	s := mustParse(t, `
| Item   | Qty | Price | Total       |
|--------|----:|------:|------------:|
| Apples |   3 |  1.20 | =B2*C2      |
| Pears  |   5 |  0.80 | =B3*C3      |
| Sum    |     |       | =SUM(D2:D3) |
`)
	changed, _ := s.SetCell(at(t, "B2"), "10")
	want := []Ref{at(t, "B2"), at(t, "D2"), at(t, "D4")}
	if !reflect.DeepEqual(changed, want) {
		t.Errorf("changed %v, want %v", changed, want)
	}
	if got := s.Display(at(t, "D4")); got != "16" {
		t.Errorf("sum shows %q", got)
	}
	changed, _ = s.SetCell(at(t, "A2"), "Bananas")
	if !reflect.DeepEqual(changed, []Ref{at(t, "A2")}) {
		t.Errorf("label edit changed %v", changed)
	}
	changed, _ = s.SetCell(at(t, "B3"), "=5")
	if !reflect.DeepEqual(changed, []Ref{at(t, "B3")}) {
		t.Errorf("same value through a formula changed %v", changed)
	}
	if changed, _ = s.SetCell(at(t, "B3"), "=5"); changed != nil {
		t.Errorf("identical text changed %v", changed)
	}
	if _, err := s.SetCell(at(t, "Z1"), "1"); err != ErrOutOfRange {
		t.Errorf("out of range edit: %v", err)
	}
}

func TestDependentsAndPrecedentsFollowEdits(t *testing.T) {
	s := FromRows([][]string{{"1", "=A1+1", "=SUM(A1:B1)"}})
	if got := s.Dependents(Ref{}); len(got) != 2 {
		t.Errorf("dependents of A1: %v", got)
	}
	s.SetCell(Ref{Col: 1}, "9")
	if got := s.Dependents(Ref{}); !reflect.DeepEqual(got, []Ref{{Col: 2}}) {
		t.Errorf("dependents of A1 after edit: %v", got)
	}
	if got := s.Precedents(Ref{Col: 2}); !reflect.DeepEqual(got, []Ref{{Col: 0}, {Col: 1}}) {
		t.Errorf("precedents of C1: %v", got)
	}
}

type cellGenerator struct {
	random  *rand.Rand
	columns int
	rows    int
}

func (g cellGenerator) ref() string {
	name := ColumnName(g.random.IntN(g.columns)) + strconv.Itoa(g.random.IntN(g.rows)+1)
	if g.random.IntN(8) == 0 {
		name = "$" + name
	}
	return name
}

func (g cellGenerator) operand() string {
	switch g.random.IntN(6) {
	case 0:
		return strconv.Itoa(g.random.IntN(20))
	case 1:
		return fmt.Sprintf("SUM(%s:%s)", g.ref(), g.ref())
	case 2:
		return fmt.Sprintf("IF(%s>%s,%s,%s)", g.ref(), g.ref(), g.ref(), g.ref())
	case 3:
		return fmt.Sprintf("IFERROR(%s,1)", g.ref())
	}
	return g.ref()
}

func (g cellGenerator) text() string {
	switch g.random.IntN(10) {
	case 0:
		return ""
	case 1:
		return "label"
	case 2, 3:
		return strconv.Itoa(g.random.IntN(100))
	case 4:
		return fmt.Sprintf("=COUNT(%s:%s)+MAX(%s:%s)", g.ref(), g.ref(), g.ref(), g.ref())
	case 5:
		return "=" + g.operand() + "/" + g.operand()
	}
	return "=" + g.operand() + []string{"+", "-", "*", "&"}[g.random.IntN(4)] + g.operand()
}

func (g cellGenerator) sheet() *Sheet {
	rows := make([][]string, g.rows)
	for row := range rows {
		rows[row] = make([]string, g.columns)
		for col := range rows[row] {
			rows[row][col] = g.text()
		}
	}
	return FromRows(rows)
}

func snapshot(s *Sheet) []Value {
	return append([]Value(nil), s.values...)
}

func TestIncrementalRecalculationMatchesFullRecalculation(t *testing.T) {
	cycles, errors := 0, 0
	for seed := uint64(1); seed <= 60; seed++ {
		g := cellGenerator{random: rand.New(rand.NewPCG(seed, 99)), columns: 5, rows: 7}
		s := g.sheet()
		for step := 0; step < 60; step++ {
			target := Ref{Col: g.random.IntN(g.columns), Row: g.random.IntN(g.rows)}
			before := snapshot(s)
			text := g.text()
			changed, err := s.SetCell(target, text)
			if err != nil {
				t.Fatal(err)
			}
			fresh, err := ParseTable(s.Lines())
			if err != nil {
				t.Fatal(err)
			}
			reported := map[Ref]bool{}
			for _, ref := range changed {
				reported[ref] = true
			}
			for index, value := range s.values {
				ref := s.refAt(index)
				if value != fresh.values[index] {
					t.Fatalf("seed %d step %d: %v is %+v incrementally but %+v after full recalculation\n%s",
						seed, step, ref, value, fresh.values[index], s.Markdown())
				}
				differs := value != before[index]
				if differs && !reported[ref] {
					t.Fatalf("seed %d step %d: %v changed but was not reported", seed, step, ref)
				}
				if !differs && reported[ref] && ref != target {
					t.Fatalf("seed %d step %d: %v reported but unchanged", seed, step, ref)
				}
				switch value.ErrorCode() {
				case ErrorCycle:
					cycles++
				case "":
				default:
					errors++
				}
			}
		}
	}
	if cycles == 0 || errors == 0 {
		t.Errorf("generator never produced cycles (%d) or other errors (%d); the test is too weak", cycles, errors)
	}
}

func TestRecalculationIsDeterministic(t *testing.T) {
	g := cellGenerator{random: rand.New(rand.NewPCG(7, 7)), columns: 6, rows: 9}
	s := g.sheet()
	first := snapshot(s)
	for run := 0; run < 20; run++ {
		s.Recalculate()
		if !reflect.DeepEqual(first, snapshot(s)) {
			t.Fatal("recalculating an unchanged sheet changed values")
		}
	}
}
