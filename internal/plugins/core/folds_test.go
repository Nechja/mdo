package core

import (
	"reflect"
	"strings"
	"testing"

	"mdoffice/internal/core/markdown"
	"mdoffice/internal/plugin"
)

func TestHeadingFoldsNestByLevelSkipFencesAndTrimBlankTails(t *testing.T) {
	text := strings.Join([]string{
		"# One",
		"intro",
		"## Sub",
		"```",
		"# not a heading",
		"```",
		"",
		"# Two",
		"body",
		"",
		"",
	}, "\n")
	lines := markdown.Lines(strings.Split(text, "\n"))
	got := HeadingFolds(markdown.NewCache(lines), lines.Len())
	want := []plugin.FoldRange{{Start: 2, End: 5}, {Start: 0, End: 5}, {Start: 7, End: 8}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("folds = %v, want %v", got, want)
	}
}
