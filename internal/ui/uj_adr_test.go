package ui

import "testing"

func TestUJDecisionNamesTakeTheNextNumberFromTheFolder(t *testing.T) {
	adrs := []string{"0000-record-architecture-decisions", "0001-bulk-discount"}
	cases := []struct {
		title    string
		siblings []string
		want     string
	}{
		{"3. Use Postgres", adrs, "0002-use-postgres"},
		{"Use Postgres for orders", adrs, "0002-use-postgres-for-orders"},
		{"ADR-7: Use Kafka", adrs, "0002-use-kafka"},
		{"Use HTTP 2 for the API", adrs, "0002-use-http-2-for-the-api"},
		{"ADR 0001 Bulk discount", []string{"0000-record-architecture-decisions"}, "0001-bulk-discount"},
		{"Pick a queue", []string{"001_first", "009_second"}, "010_pick_a_queue"},
		{"Use Postgres", []string{"README", "index", "template", "0000-x", "0001-y"}, "0002-use-postgres"},
	}
	for _, c := range cases {
		if got := nameLikeSiblings(c.title, c.siblings); got != c.want {
			t.Errorf("%q beside %v: got %q, want %q", c.title, c.siblings, got, c.want)
		}
	}
}
