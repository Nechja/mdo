package outline

import (
	"strings"
	"testing"
)

const sample = `---
title: not a heading
---
# Top *styled* ` + "`code`" + `

intro

## First ##

` + "```" + `
# inside a fence
` + "```" + `

Setext Two
----------

#### Deep [link](http://x)

## Second
### Child
#not a heading
`

func titles(headings []heading, rows []row) string {
	var out []string
	for _, r := range rows {
		h := headings[r.index]
		mark := ""
		if r.context {
			mark = "~"
		}
		out = append(out, strings.Repeat(".", h.depth)+mark+h.title)
	}
	return strings.Join(out, "|")
}

func TestScanHeadingsSkipsCodeAndFrontMatterAndBuildsTheTree(t *testing.T) {
	headings := scanHeadings(strings.Split(sample, "\n"))
	got := titles(headings, visibleRows(headings, nil, ""))
	want := "Top styled code|.First|.Setext Two|..Deep link|.Second|..Child"
	if got != want {
		t.Fatalf("outline\n%s\nwant\n%s", got, want)
	}
	if headings[0].line != 3 || headings[2].level != 2 || headings[3].parent != 2 || !headings[4].children || headings[5].children {
		t.Fatalf("tree: %+v", headings)
	}
	for line, want := range map[int]int{0: -1, 3: 0, 6: 0, 7: 1, 12: 1, 13: 2, 18: 4, 19: 5, 99: 5} {
		if got := headingAt(headings, line); got != want {
			t.Errorf("headingAt(%d) = %d, want %d", line, got, want)
		}
	}
}

func TestCollapsedSubtreesAndFilteredAncestors(t *testing.T) {
	headings := scanHeadings(strings.Split(sample, "\n"))
	collapsed := map[int]bool{2: true}
	if got := titles(headings, visibleRows(headings, collapsed, "")); got != "Top styled code|.First|.Setext Two|.Second|..Child" {
		t.Fatalf("one collapsed subtree: %s", got)
	}
	collapsed[0] = true
	if got := titles(headings, visibleRows(headings, collapsed, "")); got != "Top styled code" {
		t.Fatalf("collapsed root: %s", got)
	}
	rows := visibleRows(headings, collapsed, "chi")
	if got := titles(headings, rows); got != "~Top styled code|.~Second|..Child" {
		t.Fatalf("filtering shows matches with their ancestors and ignores collapsing: %s", got)
	}
	if len(rows[2].positions) != 3 {
		t.Fatalf("match positions: %v", rows[2].positions)
	}
	if rows := visibleRows(headings, nil, "zzz"); len(rows) != 0 {
		t.Fatalf("no match should give no rows, got %d", len(rows))
	}
}

func TestSkippedLevelsStillNest(t *testing.T) {
	headings := scanHeadings([]string{"### Orphan", "# Root", "#### Far", "## Near"})
	if got := titles(headings, visibleRows(headings, nil, "")); got != "Orphan|Root|.Far|.Near" {
		t.Fatalf("got %s", got)
	}
}

func TestCollapseIdentityFollowsHeadingsThroughEdits(t *testing.T) {
	doc := []string{"# Top", "## Notes", "### a", "## Other", "### b", "## Notes", "### c"}
	old := scanHeadings(doc)
	cases := []struct {
		name  string
		lines []string
		want  map[int]int
	}{
		{"rename", []string{"# Top", "## Notes X", "### a", "## Other", "### b", "## Notes", "### c"}, map[int]int{1: 1, 5: 5}},
		{"insert above", []string{"# Top", "## New", "## Notes", "### a", "## Other", "### b", "## Notes", "### c"}, map[int]int{1: 2, 5: 6}},
		{"delete above", []string{"# Top", "## Notes", "### a", "### b", "## Notes", "### c"}, map[int]int{1: 1, 5: 4}},
	}
	for _, c := range cases {
		moved := carried(old, scanHeadings(c.lines))
		for from, to := range c.want {
			if got, ok := moved[from]; !ok || got != to {
				t.Errorf("%s: heading %d moved to %d,%v; want %d", c.name, from, got, ok, to)
			}
		}
	}
	rows := visibleRows(old, map[int]bool{1: true}, "")
	if got := titles(old, rows); got != "Top|.Notes|.Other|..b|.Notes|..c" {
		t.Fatalf("collapsing one of two same-titled headings: %s", got)
	}
}
