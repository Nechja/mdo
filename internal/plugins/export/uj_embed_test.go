package export

import (
	"slices"
	"testing"
)

func TestUJEmbeddedHeadingsSitUnderTheEmbedPoint(t *testing.T) {
	cases := []struct {
		level     int
		body, out []string
	}{
		{2, []string{"# Title", "text", "## Sub", "### Deep"}, []string{"### Title", "text", "#### Sub", "##### Deep"}},
		{1, []string{"## Usage", "Usage text.", "### Detail"}, []string{"## Usage", "Usage text.", "### Detail"}},
		{0, []string{"# Whole", "## Part"}, []string{"# Whole", "## Part"}},
		{3, []string{"## Methods", "#### Six", "##### Seven"}, []string{"#### Methods", "###### Six", "###### Seven"}},
		{1, []string{"# Code", "```sh", "# not a heading", "```", "#hashtag", "    # indented code"}, []string{"## Code", "```sh", "# not a heading", "```", "#hashtag", "    # indented code"}},
		{2, []string{"Just words.", "#tag"}, []string{"Just words.", "#tag"}},
		{5, []string{"### Résumé"}, []string{"###### Résumé"}},
	}
	for _, c := range cases {
		if got := demoteUnder(c.level, slices.Clone(c.body)); !slices.Equal(got, c.out) {
			t.Errorf("under level %d: %q, want %q", c.level, got, c.out)
		}
	}
}

func TestUJHeadingLevelOfALine(t *testing.T) {
	for line, want := range map[string]int{
		"# One": 1, "### Three": 3, "   ## Indented": 2, "####### Seven": 0, "#tag": 0, "    # code": 0, "#": 1, "## ": 2, "text # not": 0,
	} {
		if got := atxLevel(line); got != want {
			t.Errorf("%q: level %d, want %d", line, got, want)
		}
	}
}
