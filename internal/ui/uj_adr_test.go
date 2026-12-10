package ui

import (
	"testing"
	"time"
)

var saveDay = time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)

func TestUJDecisionNamesTakeTheNextNumberFromTheFolder(t *testing.T) {
	adrs := []string{"0000-record-architecture-decisions", "0001-bulk-discount"}
	cases := []struct {
		title    string
		siblings []string
		want     string
	}{
		{"Use Postgres for orders", adrs, "0002-use-postgres-for-orders"},
		{"ADR-7: Use Kafka", adrs, "0002-use-kafka"},
		{"RFC 12 Streaming", adrs, "0002-streaming"},
		{"Use HTTP 2 for the API", adrs, "0002-use-http-2-for-the-api"},
		{"3. Use Postgres", adrs, "0002-use-postgres"},
		{"3: Use Postgres", adrs, "0002-use-postgres"},
		{"3) Use Postgres", adrs, "0002-use-postgres"},
		{"3.5 release notes", adrs, "0002-3-5-release-notes"},
		{"2025 roadmap", adrs, "0002-2025-roadmap"},
		{"ADR 0001 Bulk discount", []string{"0000-record-architecture-decisions"}, "0001-bulk-discount"},
		{"Pick a queue", []string{"001_first", "002_second", "003_third"}, "004_pick_a_queue"},
		{"Use Postgres", []string{"README", "index", "template", "0000-x", "0001-y"}, "0002-use-postgres"},
		{"Use Postgres", []string{"adr-template", "0000-x", "0001-y", "0002-z"}, "0003-use-postgres"},
		{"Use Postgres", []string{"adr-001-use-go", "adr-002-use-sql"}, "adr-003-use-postgres"},
		{"Use Postgres", []string{"adr-template", "0000-use-markdown-architectural-decision-records"}, "0001-use-postgres"},
		{"Use Postgres", []string{"ADR-001-Use-Go", "ADR-002-Use-SQL"}, "ADR-003-Use-Postgres"},
		{"Wrap up", []string{"1-intro", "2-setup", "3-usage", "4-api", "5-faq", "6-x", "7-y", "8-z", "9-q", "10-r"}, "11-wrap-up"},
	}
	for _, c := range cases {
		if got := nameLikeSiblings(c.title, c.siblings, saveDay); got != c.want {
			t.Errorf("%q beside %v: got %q, want %q", c.title, c.siblings, got, c.want)
		}
	}
}

func TestUJSaveNamesOnlyCountRealSequences(t *testing.T) {
	cases := []struct {
		title    string
		siblings []string
		want     string
	}{
		{"Pick a queue", []string{"001_first", "009_second"}, "pick_a_queue"},
		{"Weekly sync", []string{"2024-01-05-standup", "2024-02-11-retro"}, "2026-12-09-weekly-sync"},
		{"Q3 plan", []string{"20240105-kickoff", "20240211-review"}, "20261209-q3-plan"},
		{"Q3 plan", []string{"2024-01-kickoff", "2024-02-review"}, "2026-12-q3-plan"},
		{"Retro", []string{"2023-retro", "2024-retro"}, "2026-retro"},
		{"Kickoff", []string{"template", "20240105-review"}, "20261209-kickoff"},
		{"2026-12-01 kickoff", []string{"2024-01-05-standup", "2024-02-11-retro"}, "2026-12-01-kickoff"},
		{"Release plan", []string{"1234567-x", "1234568-y"}, "release-plan"},
		{"Release plan", []string{"0001-x", "0002-y", "overview", "guide", "faq"}, "release-plan"},
	}
	for _, c := range cases {
		if got := nameLikeSiblings(c.title, c.siblings, saveDay); got != c.want {
			t.Errorf("%q beside %v: got %q, want %q", c.title, c.siblings, got, c.want)
		}
	}
}

func TestUJSaveAsPrefersTheDeepestDocsFolderWithNumberedSiblings(t *testing.T) {
	cases := []struct {
		folders map[string][]string
		want    string
	}{
		{map[string][]string{"docs": {"README"}, "docs/adr": {"0001-x", "0002-y"}}, "docs/adr"},
		{map[string][]string{"doc": {"README", "setup"}, "doc/adr": {"0001-record-architecture-decisions"}}, "doc/adr"},
		{map[string][]string{"docs": {"setup", "api"}, "docs/adr": {"notes"}}, "docs"},
		{map[string][]string{"docs": {"README"}}, "docs"},
		{map[string][]string{"documentation/decisions": {"adr-001-a"}, "adr": {"0001-old"}}, "documentation/decisions"},
	}
	for _, c := range cases {
		got, ok := docsHome(func(rel string) []string { return c.folders[rel] })
		if !ok || got != c.want {
			t.Errorf("%v: got %q, %v; want %q", c.folders, got, ok, c.want)
		}
	}
	if got, ok := docsHome(func(string) []string { return nil }); ok {
		t.Errorf("no docs folders gave %q", got)
	}
}
