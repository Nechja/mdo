package links

import (
	"mdoffice/internal/icons"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/mdlink"
	"mdoffice/internal/ui/draw"
)

func at(path string, line int) place {
	return place{known: true, path: path, pos: buffer.Pos{Line: line}}
}

func TestTrailBackAndForwardRetraceVisits(t *testing.T) {
	var tr trail
	tr.visit(at("a", 1))
	tr.visit(at("b", 2))
	got, ok := tr.popBack()
	if !ok || got != at("b", 2) {
		t.Fatalf("back gave %+v %v", got, ok)
	}
	tr.pushForward(at("c", 3))
	got, _ = tr.popBack()
	if got != at("a", 1) {
		t.Fatalf("second back gave %+v", got)
	}
	if _, ok := tr.popBack(); ok {
		t.Fatal("back past the start should fail")
	}
	got, ok = tr.popForward()
	if !ok || got != at("c", 3) {
		t.Fatalf("forward gave %+v %v", got, ok)
	}
}

func TestTrailNewVisitDropsForwardAndSkipsRepeatsAndUnknown(t *testing.T) {
	var tr trail
	tr.visit(at("a", 1))
	tr.pushForward(at("z", 9))
	tr.visit(at("a", 1))
	tr.visit(place{})
	if len(tr.back) != 1 || len(tr.forward) != 0 {
		t.Fatalf("trail is %+v", tr)
	}
}

func TestTrailIsBoundedAndFollowsRenames(t *testing.T) {
	var tr trail
	for i := range trailLimit + 50 {
		tr.visit(at("a", i))
	}
	if len(tr.back) != trailLimit || tr.back[0].pos.Line != 50 {
		t.Fatalf("kept %d entries starting at line %d", len(tr.back), tr.back[0].pos.Line)
	}
	tr.pushForward(at("a", 7))
	tr.renamed("a", "b")
	if tr.back[0].path != "b" || tr.forward[0].path != "b" {
		t.Fatal("rename did not reach both stacks")
	}
}

func completionIn(t *testing.T, line string, col int) mdlink.Completion {
	t.Helper()
	c, ok := mdlink.CompletionAt(line, col)
	if !ok {
		t.Fatalf("no completion at %d in %q", col, line)
	}
	return c
}

func applied(line string, e buffer.Edit) string {
	return line[:e.Range.Start.Col] + e.Text + line[e.Range.End.Col:]
}

func TestCloseLinkNeverDuplicatesBrackets(t *testing.T) {
	for _, tc := range []struct {
		line   string
		col    int
		insert string
		want   string
		cursor int
	}{
		{"see [[gar", 9, "Garden", "see [[Garden]]", 14},
		{"see [[gar]] tail", 9, "Garden", "see [[Garden]] tail", 14},
		{"see [[gar] tail", 9, "Garden", "see [[Garden]] tail", 14},
		{"[[", 2, "日本語ノート", "[[日本語ノート]]", 2 + len("日本語ノート") + 2},
		{"[[Compost#rat]]", 13, "Ratios", "[[Compost#Ratios]]", 18},
		{"[[gar and [[other]]", 5, "Garden", "[[Garden]] and [[other]]", 10},
	} {
		c := completionIn(t, tc.line, tc.col)
		insert := tc.insert
		edit, cursor := closeLink(tc.line, c, insert)
		if got := applied(tc.line, edit); got != tc.want || cursor != tc.cursor {
			t.Errorf("closeLink(%q@%d) = %q cursor %d, want %q cursor %d", tc.line, tc.col, got, cursor, tc.want, tc.cursor)
		}
	}
}

func TestTagStartOnlyInsideRealTags(t *testing.T) {
	for _, tc := range []struct {
		line  string
		col   int
		start int
		ok    bool
	}{
		{"note #to", 8, 6, true},
		{"note #", 6, 6, true},
		{"#", 1, 0, false},
		{"#to", 3, 1, true},
		{"   #", 4, 0, false},
		{"C#", 2, 0, false},
		{"issue#12", 8, 0, false},
		{"`code #ta", 9, 0, false},
		{"`code` #ta", 10, 8, true},
		{"x #日本", 3 + len("日本"), 3, true},
		{"x #a/b", 6, 3, true},
	} {
		start, ok := tagStart(tc.line, tc.col)
		if ok != tc.ok || (ok && start != tc.start) {
			t.Errorf("tagStart(%q, %d) = %d %v, want %d %v", tc.line, tc.col, start, ok, tc.start, tc.ok)
		}
	}
}

func TestSuffixUnique(t *testing.T) {
	others := []string{"projects/Notes", "archive/2020/Notes", "Budget"}
	for candidate, want := range map[string]bool{
		"Notes": false, "2020/Notes": false, "old/Notes": true, "Budget": false, "Plan": true,
	} {
		if got := suffixUnique(candidate, others); got != want {
			t.Errorf("suffixUnique(%q) = %v, want %v", candidate, got, want)
		}
	}
}

func TestRewriteMentionReplacesOnlyTheMatchedOccurrence(t *testing.T) {
	text := "garden first\nThe garden loves the Plot.\nlast garden"
	got, err := rewriteMention(text, 1, textRange{4, 10}, "garden", "Garden")
	if err != nil || got != "garden first\nThe [[garden]] loves the Plot.\nlast garden" {
		t.Fatalf("got %q, %v", got, err)
	}
	got, err = rewriteMention(text, 1, textRange{21, 25}, "Plot", "Garden")
	if err != nil || got != "garden first\nThe garden loves the [[Garden|Plot]].\nlast garden" {
		t.Fatalf("got %q, %v", got, err)
	}
	got, err = rewriteMention(text, 2, textRange{5, 11}, "GARDEN", "sub/Garden")
	if err != nil || !strings.HasSuffix(got, "last [[sub/Garden|garden]]") {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestRewriteMentionRefusesWhenTheTextMoved(t *testing.T) {
	text := "one\nThe orchard loves it.\n"
	for _, tc := range []struct {
		line  int
		match textRange
	}{
		{1, textRange{4, 10}},
		{1, textRange{4, 60}},
		{5, textRange{0, 3}},
		{1, textRange{6, 6}},
	} {
		if got, err := rewriteMention(text, tc.line, tc.match, "garden", "Garden"); err == nil {
			t.Errorf("line %d %+v rewrote a moved mention: %q", tc.line, tc.match, got)
		}
	}
}

func TestExcerptKeepsTheMatchVisible(t *testing.T) {
	long := strings.Repeat("filler ", 12) + "the needle sits here and then the line goes on for a while"
	start := strings.Index(long, "needle")
	out, ranges := excerpt(long, []textRange{{start, start + 6}}, 30, "…")
	if len(ranges) != 1 || out[ranges[0].start:ranges[0].end] != "needle" {
		t.Fatalf("ranges %+v do not point at the needle in %q", ranges, out)
	}
	if !strings.HasPrefix(out, "…") || draw.TextWidth(out[:ranges[0].end]) > 30 {
		t.Fatalf("the needle is cut off within 30 cells: %q", out)
	}
}

func TestExcerptLeavesShortLinesAndIndentationAlone(t *testing.T) {
	out, ranges := excerpt("\t  - the needle", []textRange{{9, 15}}, 40, "…")
	if out != "- the needle" || len(ranges) != 1 || out[ranges[0].start:ranges[0].end] != "needle" {
		t.Fatalf("got %q %+v", out, ranges)
	}
}

func TestExcerptUsesSpareWidthForLeadingContext(t *testing.T) {
	line := strings.Repeat("word ", 10) + "needle."
	start := strings.Index(line, "needle")
	out, ranges := excerpt(line, []textRange{{start, start + 6}}, 30, "…")
	if draw.TextWidth(out) < 28 || draw.TextWidth(out) > 30 || !strings.HasSuffix(out, "needle.") {
		t.Fatalf("a short tail should be filled with context from the left: %q (%d cells)", out, draw.TextWidth(out))
	}
	if out[ranges[0].start:ranges[0].end] != "needle" {
		t.Fatalf("ranges moved off the needle: %q %+v", out, ranges)
	}
}

func TestExcerptWithWideRunes(t *testing.T) {
	line := strings.Repeat("庭の記録。", 10) + "[[Garden]] に戻る"
	start := strings.Index(line, "[[Garden]]")
	out, ranges := excerpt(line, []textRange{{start, start + 10}}, 24, "…")
	if out[ranges[0].start:ranges[0].end] != "[[Garden]]" || draw.TextWidth(out[:ranges[0].end]) > 24 {
		t.Fatalf("wide text broke the excerpt: %q %+v", out, ranges)
	}
}

func TestBoxCharJoinsEveryDirection(t *testing.T) {
	for want, dirs := range map[string][4]bool{
		"┼": {true, true, true, true}, "├": {true, true, false, true}, "┤": {true, true, true, false},
		"┌": {false, true, false, true}, "└": {true, false, false, true}, "┐": {false, true, true, false},
		"┘": {true, false, true, false}, "┬": {false, true, true, true}, "┴": {true, false, true, true},
		"─": {false, false, true, true}, "│": {true, true, false, false},
	} {
		if got := boxChar(icons.New("unicode"), dirs[0], dirs[1], dirs[2], dirs[3]); got != want {
			t.Errorf("boxChar(%v) = %q, want %q", dirs, got, want)
		}
	}
}

func TestWikilinkForKeepsTheWrittenText(t *testing.T) {
	for _, tc := range [][3]string{
		{"Garden", "garden", "[[garden]]"},
		{"Garden", "Plot", "[[Garden|Plot]]"},
		{"projects/Notes", "Notes", "[[projects/Notes|Notes]]"},
	} {
		if got := wikilinkFor(tc[0], tc[1]); got != tc[2] {
			t.Errorf("wikilinkFor(%q, %q) = %q, want %q", tc[0], tc[1], got, tc[2])
		}
	}
}
