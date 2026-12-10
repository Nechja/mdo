package core

import "testing"

func TestUJCodeVersionsCountLinesNotWords(t *testing.T) {
	older := "def total(rows):\n    return sum(rows)\n"
	newer := "def total(rows, tax):\n    subtotal = sum(rows)\n    return subtotal * (1 + tax)\n"
	if got := changeSize(older, newer, true); got != "+3 / −2 lines" {
		t.Errorf("code: %q", got)
	}
	if got := changeSize("fn main() {}\n", "fn main() {}\n", true); got != "+0 / −0 lines" {
		t.Errorf("unchanged code: %q", got)
	}
	if got := changeSize("One two three.\n", "One two three. Four.\n", false); got != "+1 / −0 words" {
		t.Errorf("prose: %q", got)
	}
}
