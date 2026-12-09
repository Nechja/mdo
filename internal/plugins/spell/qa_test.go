package spell

import (
	"testing"

	"mdoffice/internal/core/buffer"
	corespell "mdoffice/internal/core/spell"
)

func single(line int) buffer.Change {
	return buffer.Change{FirstLine: line, OldLastLine: line, NewLastLine: line}
}

func TestIgnoredOnceFollowsTheWordThroughEdits(t *testing.T) {
	lines := []string{"intro", "an 日本 wrod and a wrod here", "tail"}
	lineAt := func(i int) string { return lines[i] }
	st := &docState{ignored: []ignoredOnce{{line: 1, start: 10, word: "wrod", text: lines[1]}}}
	flagged := func() []int {
		var starts []int
		for _, m := range st.visible(1, []corespell.Misspelling{
			{Start: indexAfter(lines[1], "wrod", 0), End: 0, Word: "wrod"},
			{Start: indexAfter(lines[1], "wrod", 1), End: 0, Word: "wrod"},
		}) {
			starts = append(starts, m.Start)
		}
		return starts
	}
	if got := flagged(); len(got) != 1 || got[0] != 21 {
		t.Fatalf("only the second occurrence should stay flagged, got %v", got)
	}
	lines[1] = "xx an 日本 wrod and a wrod here"
	st.trackIgnored(single(1), lineAt)
	if got := flagged(); len(got) != 1 || got[0] != 24 {
		t.Fatalf("after typing before the word the second occurrence stays flagged, got %v (ignored %+v)", got, st.ignored)
	}
	lines[1] = "xx an 日本 wrod and a wrod here!"
	st.trackIgnored(single(1), lineAt)
	if len(st.ignored) != 1 || st.ignored[0].start != 13 {
		t.Fatalf("typing after the word moved the mark: %+v", st.ignored)
	}
	lines = []string{"intro", "new", "xx an 日本 wrod and a wrod here!", "tail"}
	st.trackIgnored(buffer.Change{FirstLine: 0, OldLastLine: 0, NewLastLine: 1}, lineAt)
	if len(st.ignored) != 1 || st.ignored[0].line != 2 {
		t.Fatalf("a line inserted above did not shift the mark: %+v", st.ignored)
	}
	lines = []string{"intro", "new", "", "xx an 日本 wrod and a wrod here!", "tail"}
	st.trackIgnored(buffer.Change{FirstLine: 2, OldLastLine: 2, NewLastLine: 3}, lineAt)
	if len(st.ignored) != 1 || st.ignored[0].line != 3 || st.ignored[0].start != 13 {
		t.Fatalf("splitting the line before the word lost the mark: %+v", st.ignored)
	}
	lines = []string{"intro", "newxx an 日本 wrod and a wrod here!", "tail"}
	st.trackIgnored(buffer.Change{FirstLine: 1, OldLastLine: 3, NewLastLine: 1}, lineAt)
	if len(st.ignored) != 1 || st.ignored[0].line != 1 || st.ignored[0].start != 16 {
		t.Fatalf("joining the line onto the one above lost the mark: %+v", st.ignored)
	}
	lines = []string{"intro", "newxx an 日本 wrod and", " a wrod here!", "tail"}
	st.trackIgnored(buffer.Change{FirstLine: 1, OldLastLine: 1, NewLastLine: 2}, lineAt)
	if len(st.ignored) != 1 || st.ignored[0].line != 1 || st.ignored[0].start != 16 {
		t.Fatalf("splitting the line after the word lost the mark: %+v", st.ignored)
	}
	lines = []string{"intro", "newxx an 日本 wrod and a wrod here!", "tail"}
	st.trackIgnored(buffer.Change{FirstLine: 1, OldLastLine: 2, NewLastLine: 1}, lineAt)
	lines = []string{"intro", "new", "xx an 日本 wrod and a wrod here!", "tail"}
	st.trackIgnored(buffer.Change{FirstLine: 1, OldLastLine: 1, NewLastLine: 2}, lineAt)
	if len(st.ignored) != 1 || st.ignored[0].line != 2 || st.ignored[0].start != 13 {
		t.Fatalf("rejoining and splitting before the word lost the mark: %+v", st.ignored)
	}
	lines[2] = "xx an 日本 wrods and a wrod here!"
	st.trackIgnored(single(2), lineAt)
	if len(st.ignored) != 0 {
		t.Fatalf("editing the ignored word itself must drop the mark: %+v", st.ignored)
	}
}

func indexAfter(text, word string, skip int) int {
	at := -1
	for i := 0; i <= skip; i++ {
		next := indexFrom(text, word, at+1)
		if next < 0 {
			return -1
		}
		at = next
	}
	return at
}

func indexFrom(text, word string, from int) int {
	for i := from; i+len(word) <= len(text); i++ {
		if text[i:i+len(word)] == word {
			return i
		}
	}
	return -1
}
