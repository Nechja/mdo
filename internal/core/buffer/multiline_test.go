package buffer

import (
	"slices"
	"strings"
	"testing"
)

func TestFindAcrossLinesIsOptInByANewlineInThePattern(t *testing.T) {
	b := newBuf("alpha\nbeta\r\nalpha\nbeta gamma\n")
	r := func(sl, sc, el, ec int) Range { return Range{at(sl, sc), at(el, ec)} }
	for _, tt := range []struct {
		name    string
		pattern string
		o       FindOptions
		want    []Range
	}{
		{"literal newline", "alpha\nbeta", FindOptions{}, []Range{r(0, 0, 1, 4), r(2, 0, 3, 4)}},
		{"regex escape", `a\nb`, FindOptions{Regex: true}, []Range{r(0, 4, 1, 1), r(2, 4, 3, 1)}},
		{"escaped backslash is not a newline", `a\\nb`, FindOptions{Regex: true}, nil},
		{"anchors stay per line", `^beta\n^alpha$`, FindOptions{Regex: true}, []Range{r(1, 0, 2, 5)}},
		{"whole word", "a\nbeta", FindOptions{WholeWord: true}, nil},
		{"dot does not cross lines", `alpha.beta`, FindOptions{Regex: true}, nil},
	} {
		q, err := Compile(tt.pattern, tt.o)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got := b.FindAll(q); !slices.Equal(got, tt.want) {
			t.Errorf("%s: FindAll(%q) = %v, want %v", tt.name, tt.pattern, got, tt.want)
		}
	}
}

func TestMultiLineFindNextPrevAndTouchingLines(t *testing.T) {
	b := newBuf("x a\nb x a\nb\nend")
	q, _ := Compile("a\nb", FindOptions{})
	first := Range{at(0, 2), at(1, 1)}
	second := Range{at(1, 4), at(2, 1)}
	if r, ok := b.FindNext(q, at(0, 0), false); !ok || r != first {
		t.Fatalf("next = %v %v", r, ok)
	}
	if r, ok := b.FindNext(q, at(0, 3), false); !ok || r != second {
		t.Fatalf("next after first start = %v %v", r, ok)
	}
	if _, ok := b.FindNext(q, at(2, 0), false); ok {
		t.Fatal("no match after the last one without wrap")
	}
	if r, ok := b.FindNext(q, at(2, 0), true); !ok || r != first {
		t.Fatalf("wrapped next = %v", r)
	}
	if r, ok := b.FindPrev(q, at(1, 4), false); !ok || r != first {
		t.Fatalf("prev = %v", r)
	}
	if r, ok := b.FindPrev(q, at(0, 0), true); !ok || r != second {
		t.Fatalf("wrapped prev = %v", r)
	}
	if got := b.FindTouchingLine(q, 1); !slices.Equal(got, []Range{first, second}) {
		t.Fatalf("line 1 touches %v", got)
	}
	if got := b.FindTouchingLine(q, 3); got != nil {
		t.Fatalf("line 3 touches %v", got)
	}
}

func TestMultiLineReplaceIsOneUndoStepAndExpandsGroups(t *testing.T) {
	in := "key:\r\n  one\r\nkey:\r\n  two\r\n"
	b := newBuf(in)
	q, _ := Compile(`key:\n\s+(\w+)`, FindOptions{Regex: true})
	if n := b.ReplaceAll(q, "key: $1"); n != 2 {
		t.Fatalf("replaced %d", n)
	}
	wantText(t, b, "key: one\r\nkey: two\r\n")
	b.Undo()
	wantText(t, b, in)

	if !b.ReplaceMatch(q, Range{at(2, 0), at(3, 5)}, "[$1]\nnext") {
		t.Fatal("a real multi-line match must be replaceable")
	}
	wantText(t, b, "key:\r\n  one\r\n[two]\r\nnext\r\n")
	wantSel(t, b, 2, 0, 3, 4)
	if b.ReplaceMatch(q, Range{at(0, 1), at(1, 5)}, "x") {
		t.Fatal("a range that is not a match must not be replaced")
	}
	b.Undo()
	wantText(t, b, in)
}

func TestMultiLineFindSeesEditsAndScalesToLargeDocuments(t *testing.T) {
	b := newBuf(strings.Repeat("filler line\n", 50_000) + "tail\nend")
	q, _ := Compile("tail\nend", FindOptions{})
	if got := b.FindAll(q); len(got) != 1 || got[0].Start.Line != 50_000 {
		t.Fatalf("found %v", got)
	}
	caret(b, 0, 0)
	b.Type("tail\nend ")
	if got := b.FindAll(q); len(got) != 2 || got[0] != (Range{at(0, 0), at(1, 3)}) {
		t.Fatalf("after an edit found %v", got)
	}
}
