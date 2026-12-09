package spell

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/core/markdown"
	corespell "mdoffice/internal/core/spell"
)

func checked(text string, words ...string) lineEntry {
	e := lineEntry{text: text, checked: true}
	for _, w := range words {
		e.issues = append(e.issues, corespell.Misspelling{Word: w})
	}
	return e
}

func stateWith(entries ...lineEntry) *docState {
	st := &docState{entries: entries, pending: map[int]bool{}}
	for _, e := range entries {
		if e.checked {
			st.count += len(e.issues)
		}
	}
	return st
}

func texts(st *docState) []string {
	var out []string
	for _, e := range st.entries {
		out = append(out, e.text)
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSpliceKeepsCountsAndEntriesAlignedWithTheBuffer(t *testing.T) {
	st := stateWith(checked("a", "x"), checked("b", "y", "z"), checked("c"), checked("d", "w"))
	st.pending[3] = true
	st.splice(buffer.Change{FirstLine: 1, OldLastLine: 1, NewLastLine: 1})
	if st.count != 2 || st.entries[1].checked || st.entries[1].text != "b" || len(st.entries) != 4 {
		t.Fatalf("single-line edit: count %d entries %+v", st.count, st.entries)
	}
	st.splice(buffer.Change{FirstLine: 1, OldLastLine: 1, NewLastLine: 3})
	if got := texts(st); !equal(got, []string{"a", "", "", "", "c", "d"}) || st.count != 2 {
		t.Fatalf("insert: %q count %d", got, st.count)
	}
	if !st.pending[5] || st.pending[3] {
		t.Fatalf("pending lines did not move with the text: %v", st.pending)
	}
	st.splice(buffer.Change{FirstLine: 3, OldLastLine: 5, NewLastLine: 3})
	if got := texts(st); !equal(got, []string{"a", "", "", ""}) || st.count != 1 || len(st.pending) != 0 {
		t.Fatalf("delete: %q count %d pending %v", got, st.count, st.pending)
	}
	st.splice(buffer.Change{FirstLine: 2, OldLastLine: 9, NewLastLine: 2})
	if st.entries != nil || st.count != 0 {
		t.Fatalf("an impossible change must reset the state: %+v", st)
	}
}

func TestSurvivingKeepsOnlyUntouchedWholeWords(t *testing.T) {
	e := &lineEntry{issues: []corespell.Misspelling{{Start: 0, End: 3, Word: "teh"}, {Start: 8, End: 12, Word: "wrod"}}}
	cases := map[string]int{
		"teh big wrod":   2,
		"teh big wrods":  1,
		"teh big wrod.":  2,
		"the big wrod":   1,
		"tehx big wrod":  0,
		"teh":            1,
		"":               0,
		"teh big 'wrod'": 1,
	}
	for text, want := range cases {
		if got := len(surviving(e, text)); got != want {
			t.Errorf("surviving(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestSkipRangesMergesAdjacentNonProseSpans(t *testing.T) {
	got := skipRanges([]markdown.Span{
		{Start: 0, End: 4, Kind: markdown.KindText}, {Start: 4, End: 5, Kind: markdown.KindCodeMarker},
		{Start: 5, End: 8, Kind: markdown.KindCode}, {Start: 8, End: 9, Kind: markdown.KindCodeMarker},
		{Start: 9, End: 14, Kind: markdown.KindText}, {Start: 14, End: 30, Kind: markdown.KindLinkURL},
	})
	want := []corespell.Range{{Start: 4, End: 9}, {Start: 14, End: 30}}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("skipRanges = %+v, want %+v", got, want)
	}
}

func TestSweepReusesItsHighlightingAndMatchesAFreshSweep(t *testing.T) {
	checker, err := corespell.New(corespell.EnUS)
	if err != nil {
		t.Fatal(err)
	}
	docs := map[string][]string{
		"go":                      {"package x", "", "// a mispeled comment", "func f() string {", "\treturn \"wrds in a string\"", "}", "/* open", "tpyo inside", "*/", "var x = 1 // fine"},
		markdown.LanguageMarkdown: {"# Titel", "", "Some prose with a mispeled word.", "", "```", "notchecked codez", "```", "", "> qoute", "Last line."},
	}
	edits := []func([]string) []string{
		func(l []string) []string { l[2] += " extra wrod"; return l },
		func(l []string) []string { return slices.Insert(l, 4, "```", "inserted fense") },
		func(l []string) []string { return slices.Delete(l, 1, 3) },
		func(l []string) []string { return slices.Insert(l, 0, "/*") },
		func(l []string) []string { return slices.Delete(l, 0, 1) },
		func(l []string) []string { return append(l, "tailing wrod") },
		func(l []string) []string { return l[:3] },
	}
	for lang, start := range docs {
		st := &docState{pending: map[int]bool{}}
		lines := slices.Clone(start)
		st.sweepLines(lines, lang, nil, checker.Revision(), checker)
		for k, edit := range edits {
			lines = edit(slices.Clone(lines))
			got := st.sweepLines(lines, lang, nil, checker.Revision(), checker)
			want := (&docState{}).sweepLines(lines, lang, nil, checker.Revision(), checker)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("%s edit %d: incremental sweep %+v\nfresh sweep %+v", lang, k, got, want)
			}
		}
	}
}

func TestSweepLeavesLinesOverTheLimitToTheDecorator(t *testing.T) {
	checker, err := corespell.New(corespell.EnUS)
	if err != nil {
		t.Fatal(err)
	}
	atLimit := strings.Repeat("word ", longLine/5) + "wrod"
	atLimit = atLimit[len(atLimit)-longLine:]
	over := atLimit + " wrod"
	lines := []string{atLimit, over}
	got := (&docState{}).sweepLines(lines, markdown.LanguageText, nil, checker.Revision(), checker)
	if got.kept[0] || len(got.issues[0]) != 1 || got.issues[0][0].Word != "wrod" {
		t.Fatalf("a line of exactly %d bytes was not checked whole: kept %v issues %+v", longLine, got.kept[0], got.issues[0])
	}
	if !got.kept[1] || got.issues[1] != nil {
		t.Fatalf("a line over the limit was swept: kept %v issues %d", got.kept[1], len(got.issues[1]))
	}
}
