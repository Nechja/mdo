package proofing

import (
	"strings"
	"testing"

	"mdoffice/internal/core/buffer"
	"mdoffice/internal/ui/widget"
)

func at(line, start, end int) buffer.Range {
	return buffer.Range{Start: buffer.Pos{Line: line, Col: start}, End: buffer.Pos{Line: line, Col: end}}
}

func TestFollowingAndPrecedingWalkInDocumentOrderAndWrap(t *testing.T) {
	problems := []Problem{{Range: at(1, 2, 5)}, {Range: at(1, 9, 12)}, {Range: at(4, 0, 3)}}
	caret := func(line, col int) buffer.Range { return at(line, col, col) }
	cases := []struct {
		name      string
		selection buffer.Range
		next      int
		nextWrap  bool
		prev      int
		prevWrap  bool
	}{
		{"before everything", caret(0, 0), 0, false, 2, true},
		{"caret inside the first", caret(1, 3), 1, false, 0, false},
		{"first selected", at(1, 2, 5), 1, false, 2, true},
		{"caret at the start of the first", caret(1, 2), 0, false, 2, true},
		{"middle selected", at(1, 9, 12), 2, false, 0, false},
		{"last selected", at(4, 0, 3), 0, true, 1, false},
		{"after everything", caret(9, 0), 0, true, 2, false},
	}
	for _, c := range cases {
		if i, w := Following(problems, c.selection, Spelling); i != c.next || w != c.nextWrap {
			t.Errorf("%s: Following = %d,%v; want %d,%v", c.name, i, w, c.next, c.nextWrap)
		}
		if i, w := Preceding(problems, c.selection, Spelling); i != c.prev || w != c.prevWrap {
			t.Errorf("%s: Preceding = %d,%v; want %d,%v", c.name, i, w, c.prev, c.prevWrap)
		}
	}
	if i, _ := Following(nil, caret(0, 0), Spelling); i != -1 {
		t.Errorf("Following with no problems = %d", i)
	}
	if i, _ := Preceding(nil, caret(0, 0), Spelling); i != -1 {
		t.Errorf("Preceding with no problems = %d", i)
	}
}

func TestNavigationVisitsProblemsNestedInsideTheSelectedOne(t *testing.T) {
	problems := []Problem{{Kind: Grammar, Range: at(2, 0, 8)}, {Kind: Spelling, Range: at(2, 4, 8)}, {Kind: Spelling, Range: at(3, 2, 5)}, {Kind: Spelling, Range: at(4, 0, 2)}, {Kind: Grammar, Range: at(4, 0, 2)}}
	walk := func(pick func([]Problem, buffer.Range, Kind) (int, bool), from int, steps int) []int {
		var out []int
		at := from
		for range steps {
			at, _ = pick(problems, problems[at].Range, problems[at].Kind)
			out = append(out, at)
		}
		return out
	}
	if got, want := walk(Following, 0, 5), []int{1, 2, 3, 4, 0}; !equalInts(got, want) {
		t.Errorf("forward walk = %v, want %v", got, want)
	}
	if got, want := walk(Preceding, 0, 5), []int{4, 3, 2, 1, 0}; !equalInts(got, want) {
		t.Errorf("backward walk = %v, want %v", got, want)
	}
	if i, wrapped := Following(problems, problems[4].Range, Grammar); i != 0 || !wrapped {
		t.Errorf("after the last problem = %d,%v", i, wrapped)
	}
	if i, wrapped := Preceding(problems, problems[0].Range, Grammar); i != 4 || !wrapped {
		t.Errorf("before the first problem = %d,%v", i, wrapped)
	}
	only := problems[2:3]
	for _, pick := range []func([]Problem, buffer.Range, Kind) (int, bool){Following, Preceding} {
		for _, from := range []buffer.Range{only[0].Range, {}, {Start: buffer.Pos{Line: 99}, End: buffer.Pos{Line: 99}}} {
			if i, wrapped := pick(only, from, only[0].Kind); i != 0 || wrapped {
				t.Errorf("a single problem from %v = %d,%v: there is nothing to wrap past", from, i, wrapped)
			}
		}
	}
}

func equalInts(a, b []int) bool {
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

func TestSortProblemsOrdersByPositionThenKind(t *testing.T) {
	problems := []Problem{{Kind: Grammar, Range: at(2, 0, 4)}, {Kind: Grammar, Range: at(1, 3, 6)}, {Kind: Spelling, Range: at(2, 0, 2)}}
	sortProblems(problems)
	if problems[0].Range.Start.Line != 1 || problems[1].Kind != Spelling || problems[2].Kind != Grammar {
		t.Fatalf("unexpected order: %+v", problems)
	}
}

func TestPanelSelectionFollowsItsProblemWhenOthersComeAndGo(t *testing.T) {
	typo := Problem{Kind: Spelling, Range: at(5, 2, 5), Excerpt: "wrod", Message: "Not in the dictionary"}
	other := Problem{Kind: Spelling, Range: at(1, 0, 3), Excerpt: "teh", Message: "Not in the dictionary"}
	moved := typo
	moved.Range = at(6, 2, 5)
	twin := typo
	twin.Range = at(9, 0, 3)
	if got := successor([]Problem{other, moved, twin}, typo); got != 1 {
		t.Errorf("the selection jumped to %d instead of staying on the moved problem", got)
	}
	if got := successor([]Problem{moved}, typo); got != 0 {
		t.Errorf("an issue appearing or vanishing above moved the selection to %d", got)
	}
	later := Problem{Kind: Grammar, Range: at(7, 0, 2), Excerpt: "is is", Message: "Repeated word"}
	if got := successor([]Problem{other, later}, typo); got != 1 {
		t.Errorf("after a fix the selection went to %d, not the problem that followed it", got)
	}
	if got := successor([]Problem{other}, typo); got != 0 {
		t.Errorf("after fixing the last problem the selection went to %d", got)
	}
}

func TestCodeDiagnosticsAreTheirOwnKindAndFilter(t *testing.T) {
	if Code.Label() != "Code" || !filterCode.admits(Code) || filterGrammar.admits(Code) || !filterAll.admits(Code) {
		t.Fatal("code diagnostics are filed under another kind")
	}
	walk := func(p *panel) []string {
		var seen []string
		for range filterCount + 1 {
			p.stepFilter(1)
			seen = append(seen, p.filter.label())
		}
		return seen
	}
	prose := &panel{list: widget.NewList()}
	if got := strings.Join(walk(prose), ","); got != "Spelling,Grammar,All,Spelling,Grammar" {
		t.Fatalf("with no code problems Tab walks %s", got)
	}
	code := &panel{list: widget.NewList()}
	code.counts[filterCode] = 2
	if got := strings.Join(walk(code), ","); got != "Spelling,Grammar,Code,All,Spelling" {
		t.Fatalf("with code problems Tab walks %s", got)
	}
}
