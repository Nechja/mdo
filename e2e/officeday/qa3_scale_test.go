package officeday_test

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/e2e/rig"
)

func ledger(rows int) string {
	var b strings.Builder
	b.WriteString("# Ledger\n\n| Date | Amount | Category |\n|---|---:|---|\n")
	for i := 0; i < rows; i++ {
		fmt.Fprintf(&b, "| 2026-%02d-%02d | $%d.%02d | %s |\n", i%12+1, i%28+1, i%300, i%100, []string{"Food", "Fuel", "Rent", "Fun"}[i%4])
	}
	fmt.Fprintf(&b, "| Total | =SUM(B2:B%d) | =SUMIFS(B2:B%d,C2:C%d,\"Food\") |\n", rows+1, rows+1, rows+1)
	return b.String()
}

func dollars(cents int) string {
	whole := fmt.Sprint(cents / 100)
	for i := len(whole) - 3; i > 0; i -= 3 {
		whole = whole[:i] + "," + whole[i:]
	}
	return fmt.Sprintf("$%s.%02d", whole, cents%100)
}

func ledgerCents(rows int, food bool) int {
	total := 0
	for i := 0; i < rows; i++ {
		if !food || i%4 == 0 {
			total += i%300*100 + i%100
		}
	}
	return total
}

func longDeck(slides int) string {
	parts := make([]string, slides)
	for i := range parts {
		parts[i] = fmt.Sprintf("## Topic %d\n\n- first point\n- second point\n\n| a | b |\n|---|---|\n| %d | =A2*2 |\n", i+1, i+1)
	}
	return strings.Join(parts, "\n---\n\n")
}

func TestQA3ATwoThousandRowLedgerStaysResponsiveForEverydayEdits(t *testing.T) {
	t.Parallel()
	tm := start(t, day{files: map[string]string{"Ledger.md": ledger(2000)}, open: "Ledger.md"})
	tm.WaitFor("# Ledger")
	tm.Press("ctrl+g")
	tm.Type("5")
	tm.Press("enter")
	tm.Press("alt+a")
	tm.WaitFor("Cell A2")
	tm.Press("ctrl+down")
	tm.WaitFor("Cell A2002")
	s := tm.WaitFor(dollars(ledgerCents(2000, false)))
	if !s.Contains(dollars(ledgerCents(2000, true))) {
		t.Fatalf("the category total is missing:\n%s", s.Text())
	}
	goToCell(tm, "B2")
	for i := 0; i < 20; i++ {
		tm.Press("down")
	}
	tm.WaitFor("Cell B22")
	tm.Type("$1000")
	tm.Press("enter")
	tm.WaitFor("Cell B23")
	tm.Press("ctrl+end")
	tm.WaitFor(dollars(ledgerCents(2000, false) + 100000 - (20%300*100 + 20)))
	goToCell(tm, "B2")
	tm.Press("alt+shift+down")
	tm.WaitFor("Sorted rows 2-2001 by column B, descending · row 2002 kept in place")
	tm.WaitFor("fx $1000")
	tm.Press("ctrl+z")
	tm.WaitFor("2  2026-01-01 │       $0.00")
}

func TestQA3ASixtySlideDeckPresentsJumpsAndOverviewsPromptly(t *testing.T) {
	t.Parallel()
	tm := start(t, day{files: map[string]string{"Deck.md": longDeck(60)}, open: "Deck.md"})
	tm.WaitFor("## Topic 1")
	tm.Press("f5")
	tm.WaitFor("1 / 60")
	tm.Press("end")
	tm.WaitFor("60 / 60")
	tm.Type("42")
	tm.Press("enter")
	s := tm.WaitFor("42 / 60")
	if !s.Contains("84") {
		t.Fatalf("the slide's formula is not computed:\n%s", s.Text())
	}
	tm.Press("o")
	tm.WaitFor("Topic 42")
	tm.Press("esc")
	tm.WaitFor("42 / 60")
	tm.Press("esc")
	tm.WaitForFunc("the presentation to close", func(s *rig.Screen) bool { return strings.Contains(s.Text(), "Slide 42/60") })
}
