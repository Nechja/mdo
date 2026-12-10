package mdedit

import (
	"slices"
	"testing"
)

func TestUJReferenceEntriesSkipCodeByTheMarkdownBlocks(t *testing.T) {
	lines := []string{
		"# References",
		"",
		"- Austen, J. (1813). Pride and Prejudice.",
		"",
		"````md",
		"```",
		"- Not a reference (2020).",
		"```",
		"- Still code (2021).",
		"````",
		"",
		"    - Indented code (2022).",
		"",
		"- Eliot, G. (1871). Middlemarch.",
	}
	got := referenceEntries(lines, false)
	want := []string{"Austen, J. (1813). Pride and Prejudice.", "Eliot, G. (1871). Middlemarch."}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q", got)
	}
}
