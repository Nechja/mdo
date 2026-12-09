package sheet

import (
	"strings"
	"testing"
	"time"
)

func fixedClock() time.Time {
	return time.Date(2026, 12, 1, 15, 30, 0, 0, time.UTC)
}

func columnSheet(formula string, cells ...string) *Sheet {
	rows := make([][]string, max(len(cells), 1))
	for i := range rows {
		rows[i] = []string{"", ""}
		if i < len(cells) {
			rows[i][0] = cells[i]
		}
	}
	rows[0][1] = formula
	return FromRows(rows, WithClock(fixedClock))
}

func shown(formula string, cells ...string) string {
	return columnSheet(formula, cells...).Display(Ref{Col: 1, Row: 0})
}

func at(t *testing.T, name string) Ref {
	t.Helper()
	ref, ok := ParseRef(name)
	if !ok {
		t.Fatalf("bad ref %q", name)
	}
	return ref
}

func mustParse(t *testing.T, markdown string) *Sheet {
	t.Helper()
	s, err := ParseTable(strings.Split(strings.Trim(markdown, "\n"), "\n"), WithClock(fixedClock))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	return s
}

type expectation struct {
	formula string
	cells   []string
	want    string
}

func runExpectations(t *testing.T, cases []expectation) {
	t.Helper()
	for _, c := range cases {
		if got := shown(c.formula, c.cells...); got != c.want {
			t.Errorf("%s with %q: got %q, want %q", c.formula, c.cells, got, c.want)
		}
	}
}
