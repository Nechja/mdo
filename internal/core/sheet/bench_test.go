package sheet

import (
	"fmt"
	"strings"
	"testing"
)

func benchmarkLedgerLines(rows int) []string {
	lines := make([]string, 0, rows+3)
	lines = append(lines, "| Date | Amount | Category |", "|---|---:|---|")
	cats := []string{"Food", "Fuel", "Rent", "Fun"}
	for i := range rows {
		lines = append(lines, fmt.Sprintf("| 2026-%02d-%02d | $%d.%02d | %s |", i%12+1, i%28+1, i%300, i%100, cats[i%4]))
	}
	lines = append(lines, fmt.Sprintf("| Total | =SUM(B2:B%d) | =SUMIFS(B2:B%d,C2:C%d,\"Food\") |", rows+1, rows+1, rows+1))
	return lines
}

func BenchmarkRecalc2000Rows(b *testing.B) {
	s, err := ParseTable(benchmarkLedgerLines(2000))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	toggle := false
	for b.Loop() {
		toggle = !toggle
		val := "$42.50"
		if toggle {
			val = "$99.95"
		}
		if _, err := s.SetCell(Ref{Col: 1, Row: 10}, val); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkParseAndRecalc500Rows(b *testing.B) {
	lines := benchmarkLedgerLines(500)
	b.ReportAllocs()
	for b.Loop() {
		s, err := ParseTable(lines)
		if err != nil {
			b.Fatal(err)
		}
		_ = s.Display(Ref{Col: 1, Row: 501})
	}
}

func BenchmarkRenderMarkdown500Rows(b *testing.B) {
	s, err := ParseTable(benchmarkLedgerLines(500))
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = strings.Join(s.Lines(), "\n")
	}
}
