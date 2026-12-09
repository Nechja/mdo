package find

import (
	"fmt"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
)

func bufferOf(text string) *buffer.Buffer { return buffer.NewFromBytes([]byte(text), buffer.Options{}) }

func compiled(t *testing.T, pattern string, o buffer.FindOptions) *buffer.Query {
	t.Helper()
	q, err := buffer.Compile(pattern, o)
	if err != nil {
		t.Fatal(err)
	}
	return q
}

func at(line, from, to int) buffer.Range {
	return buffer.Range{Start: buffer.Pos{Line: line, Col: from}, End: buffer.Pos{Line: line, Col: to}}
}

func walkForward(b *buffer.Buffer, q *buffer.Query, within buffer.Range, limit int) []buffer.Range {
	var visited []buffer.Range
	r, ok := firstMatch(b, q, within)
	for ok && len(visited) < limit {
		visited = append(visited, r)
		r, ok = nextAfter(b, q, r, within, false)
	}
	return visited
}

func TestZeroWidthMatchesAreEachVisitedOnce(t *testing.T) {
	b := bufferOf("one two\n\nthree\n")
	for pattern, want := range map[string]int{`^`: 4, `$`: 4, `\b`: 6, `x*`: 16} {
		q := compiled(t, pattern, buffer.FindOptions{Regex: true})
		visited := walkForward(b, q, wholeDocument(b), 100)
		if len(visited) != want {
			t.Errorf("%s: walked %d matches %v, want %d", pattern, len(visited), visited, want)
		}
		if all := b.FindAll(q); len(all) != len(visited) {
			t.Errorf("%s: walking found %d, FindAll found %d", pattern, len(visited), len(all))
		}
	}
}

func TestZeroWidthWalkWrapsAtTheEndOfTheDocument(t *testing.T) {
	b := bufferOf("ab\ncd")
	q := compiled(t, `$`, buffer.FindOptions{Regex: true})
	last := at(1, 2, 2)
	r, ok := nextAfter(b, q, last, wholeDocument(b), true)
	if !ok || r != at(0, 2, 2) {
		t.Fatalf("wrapped to %v %v, want the end of the first line", r, ok)
	}
	if _, ok := nextAfter(b, q, last, wholeDocument(b), false); ok {
		t.Fatal("found a match past the end without wrapping")
	}
}

func TestNavigationStaysInsideTheScope(t *testing.T) {
	b := bufferOf("fox fox\nfox fox\nfox fox\n")
	q := compiled(t, "fox", buffer.FindOptions{})
	scope := buffer.Range{Start: buffer.Pos{Line: 0, Col: 2}, End: buffer.Pos{Line: 1, Col: 5}}
	inScope := []buffer.Range{at(0, 4, 7), at(1, 0, 3)}

	if got := walkForward(b, q, scope, 10); fmt.Sprint(got) != fmt.Sprint(inScope) {
		t.Fatalf("forward walk %v, want %v", got, inScope)
	}
	if r, ok := nextMatch(b, q, buffer.Pos{Line: 1, Col: 1}, scope, true); !ok || r != inScope[0] {
		t.Fatalf("wrapping forward gave %v %v, want %v", r, ok, inScope[0])
	}
	if r, ok := prevMatch(b, q, buffer.Pos{Line: 0, Col: 4}, scope, true); !ok || r != inScope[1] {
		t.Fatalf("wrapping backward gave %v %v, want %v", r, ok, inScope[1])
	}
	if r, ok := prevMatch(b, q, buffer.Pos{Line: 2, Col: 7}, scope, false); !ok || r != inScope[1] {
		t.Fatalf("backward from beyond the scope gave %v %v, want %v", r, ok, inScope[1])
	}
	if _, ok := prevMatch(b, q, buffer.Pos{Line: 0, Col: 4}, scope, false); ok {
		t.Fatal("found a match before the scope without wrapping")
	}
	if found, _ := countMatches(b, q, scope, 100); fmt.Sprint(found) != fmt.Sprint(inScope) {
		t.Fatalf("counted %v, want %v", found, inScope)
	}
}

func TestBackwardWrapFindsAZeroWidthMatchAtTheVeryEnd(t *testing.T) {
	b := bufferOf("ab\ncd")
	q := compiled(t, `$`, buffer.FindOptions{Regex: true})
	r, ok := prevMatch(b, q, buffer.Pos{Line: 0, Col: 2}, wholeDocument(b), true)
	if !ok || r != at(1, 2, 2) {
		t.Fatalf("got %v %v, want the end of the last line", r, ok)
	}
}

func TestCountingInChunksAgreesWithFindAllAndCaps(t *testing.T) {
	var text strings.Builder
	for i := 0; i < 3*countChunkLines+17; i++ {
		fmt.Fprintf(&text, "needle %d and needle\n", i)
	}
	b := bufferOf(text.String())
	q := compiled(t, "needle", buffer.FindOptions{})
	all := b.FindAll(q)
	found, capped := countMatches(b, q, wholeDocument(b), len(all))
	if capped || fmt.Sprint(found) != fmt.Sprint(all) {
		t.Fatalf("chunked count found %d (capped %v), FindAll found %d", len(found), capped, len(all))
	}
	scope := buffer.Range{Start: buffer.Pos{Line: countChunkLines - 1, Col: 3}, End: buffer.Pos{Line: 2 * countChunkLines, Col: 6}}
	scoped, _ := countMatches(b, q, scope, len(all))
	if want := b.FindInRange(q, scope); fmt.Sprint(scoped) != fmt.Sprint(want) {
		t.Fatalf("scoped chunked count found %d, FindInRange found %d", len(scoped), len(want))
	}
	found, capped = countMatches(b, q, wholeDocument(b), 100)
	if !capped || len(found) != 100 {
		t.Fatalf("capped count gave %d matches, capped %v", len(found), capped)
	}
	if i, ok := matchIndex(all, all[777]); !ok || i != 777 {
		t.Fatalf("index of the 778th match is %d %v", i, ok)
	}
	if _, ok := matchIndex(all, at(5, 1, 3)); ok {
		t.Fatal("a range that is not a match has an index")
	}
}

func TestReplacementTemplateDelimitsNumberedGroups(t *testing.T) {
	cases := []struct {
		text  string
		regex bool
		want  string
	}{
		{"$1x", true, "${1}x"},
		{"$2-$1", true, "${2}-${1}"},
		{"cost $$5", true, "cost $$5"},
		{"${name}_$10", true, "${name}_${10}"},
		{"$1x", false, "$1x"},
	}
	for _, c := range cases {
		if got := replacementTemplate(c.text, c.regex, 99); got != c.want {
			t.Errorf("replacementTemplate(%q, %v) = %q, want %q", c.text, c.regex, got, c.want)
		}
	}
	b := bufferOf("john smith")
	q := compiled(t, `(\w+) (\w+)`, buffer.FindOptions{Regex: true})
	b.ReplaceAll(q, replacementTemplate("$2x $1", true, 2))
	if b.Text() != "smithx john" {
		t.Fatalf("replaced to %q", b.Text())
	}
}

func scopeAfter(text string, scope buffer.Range, edit func(b *buffer.Buffer), internal bool) buffer.Range {
	b := bufferOf(text)
	tail := len(b.Line(scope.End.Line)) - scope.End.Col
	var change buffer.Change
	cancel := b.OnChange(func(c buffer.Change) { change = c })
	edit(b)
	cancel()
	return shiftedScope(scope, scopeEdit{change: change, cursor: b.Cursor(), tail: tail, internal: internal},
		func(line int) int { return len(b.Line(line)) }, b.LineCount())
}

func TestScopeFollowsEdits(t *testing.T) {
	text := "zero\none two three\nfour five six\nseven\n"
	scope := buffer.Range{Start: buffer.Pos{Line: 1, Col: 4}, End: buffer.Pos{Line: 2, Col: 9}}
	typeAt := func(line, col int, s string) func(*buffer.Buffer) {
		return func(b *buffer.Buffer) {
			b.MoveTo(buffer.Pos{Line: line, Col: col}, false)
			b.InsertText(s)
		}
	}
	cases := []struct {
		name string
		edit func(*buffer.Buffer)
		want buffer.Range
	}{
		{"a line inserted above moves it down", typeAt(0, 0, "new\n"), buffer.Range{Start: buffer.Pos{Line: 2, Col: 4}, End: buffer.Pos{Line: 3, Col: 9}}},
		{"typing inside the last line extends it", typeAt(2, 2, "XX"), buffer.Range{Start: scope.Start, End: buffer.Pos{Line: 2, Col: 11}}},
		{"typing after its end leaves it alone", typeAt(2, 11, "XX"), scope},
		{"typing below leaves it alone", typeAt(3, 0, "XX"), scope},
		{"a line break inside moves the end down", typeAt(1, 8, "\n"), buffer.Range{Start: scope.Start, End: buffer.Pos{Line: 3, Col: 9}}},
	}
	for _, c := range cases {
		if got := scopeAfter(text, scope, c.edit, false); got != c.want {
			t.Errorf("%s: scope is %v, want %v", c.name, got, c.want)
		}
	}
	q := compiled(t, "five", buffer.FindOptions{})
	replaced := scopeAfter(text, scope, func(b *buffer.Buffer) {
		b.MoveTo(buffer.Pos{Line: 2, Col: 13}, false)
		b.ReplaceAllIn(q, "5", scope)
	}, true)
	if want := (buffer.Range{Start: scope.Start, End: buffer.Pos{Line: 2, Col: 6}}); replaced != want {
		t.Errorf("after a replace inside: scope is %v, want %v", replaced, want)
	}
	collapsed := scopeAfter(text, scope, func(b *buffer.Buffer) {
		b.SetSelection(buffer.Selection{Anchor: buffer.Pos{Line: 0, Col: 2}, Head: buffer.Pos{Line: 3, Col: 2}})
		b.DeleteSelection()
	}, false)
	if collapsed.Start.Line != 0 || collapsed.End.Line != 0 || collapsed.End.Before(collapsed.Start) {
		t.Errorf("after deleting everything around it: scope is %v", collapsed)
	}
}

func TestCounterText(t *testing.T) {
	q := compiled(t, "a", buffer.FindOptions{})
	three := []buffer.Range{at(0, 0, 1), at(0, 2, 3), at(4, 1, 2)}
	cases := []struct {
		s      session
		want   string
		failed bool
	}{
		{session{counted: true}, "", false},
		{session{problem: "Invalid pattern: x", counted: true}, "Bad regex", true},
		{session{query: q}, "Searching", false},
		{session{query: q, counted: true}, "No results", true},
		{session{query: q, counted: true, matches: three, hasCurrent: true, current: three[2]}, "3 of 3", false},
		{session{query: q, counted: true, matches: three}, "3 found", false},
		{session{query: q, counted: true, matches: three[:1]}, "1 found", false},
		{session{query: q, counted: true, matches: three, capped: true, hasCurrent: true, current: three[0]}, "1 of 3+", false},
		{session{query: q, counted: true, matches: three, capped: true, hasCurrent: true, current: at(9, 0, 1)}, "3+ found", false},
	}
	for _, c := range cases {
		if got, failed := c.s.counter(); got != c.want || failed != c.failed {
			t.Errorf("counter = %q (failed %v), want %q (failed %v)", got, failed, c.want, c.failed)
		}
	}
}

func TestQC6ReplacementGroupsFollowedByDigitsUseTheLongestExistingGroup(t *testing.T) {
	cases := []struct {
		text   string
		groups int
		want   string
	}{
		{"$10", 1, "${1}0"},
		{"$10", 10, "${10}"},
		{"$123", 12, "${12}3"},
		{"$3", 1, "${3}"},
		{"$$10", 1, "$$10"},
	}
	for _, c := range cases {
		if got := replacementTemplate(c.text, true, c.groups); got != c.want {
			t.Errorf("replacementTemplate(%q, groups=%d) = %q, want %q", c.text, c.groups, got, c.want)
		}
	}
}
