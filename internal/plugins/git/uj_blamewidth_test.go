package git

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestUJBlameNoteFitsBesideCode(t *testing.T) {
	long := strings.Repeat("refactor the scheduler so retries back off ", 4)
	for _, c := range [][3]string{
		{"Ada Tester", "3 days ago", "Initial notes"},
		{"Bartholomew Featherstonehaugh-Smythe", "11 months ago", long},
		{"Zoë", "just now", long},
	} {
		got := blameText(c[0], c[1], c[2])
		if n := utf8.RuneCountInString(got); n > blameWidth {
			t.Fatalf("%q is %d wide", got, n)
		}
		if !strings.Contains(got, c[1]) || !strings.HasPrefix(got, string([]rune(c[0])[:3])) {
			t.Fatalf("lost who or when: %q", got)
		}
	}
	if got := blameText("Ada Tester", "3 days ago", "Initial notes"); got != "Ada Tester, 3 days ago · Initial notes" {
		t.Fatalf("short note changed: %q", got)
	}
}
