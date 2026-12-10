package ui

import "testing"

func TestUJDocsNamesFollowTheirSiblings(t *testing.T) {
	cases := []struct {
		title    string
		siblings []string
		want     string
	}{
		{"ADR 0001 Bulk discount", []string{"0000-record-architecture-decisions"}, "0001-bulk-discount"},
		{"Release plan", []string{"getting-started", "api-overview"}, "release-plan"},
		{"Release plan", []string{"getting_started"}, "release_plan"},
		{"Release plan", []string{"Getting Started"}, "Release plan"},
		{"Release plan", nil, "Release plan"},
		{"Bulk Discount", []string{"Architecture", "Overview"}, "Bulk-Discount"},
	}
	for _, c := range cases {
		if got := nameLikeSiblings(c.title, c.siblings, saveDay); got != c.want {
			t.Errorf("%q beside %v: got %q, want %q", c.title, c.siblings, got, c.want)
		}
	}
	for rel, want := range map[string]bool{"docs/adr": true, "design": true, "cmd/shop": false, ".": false, "": false} {
		if got := docsFolder(rel); got != want {
			t.Errorf("docsFolder(%q) = %v", rel, got)
		}
	}
}
